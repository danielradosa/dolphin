package blocker

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"dolphin/internal/addr"
	"dolphin/internal/config"
)

const (
	DefaultList     = "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/adblock/pro.plus.txt"
	maxListSize     = 64 << 20
	maxListAge      = 7 * 24 * time.Hour
	maxRulesPerPart = 100000
	rulesVersion    = 1
	listDateFormat  = "02 Jan 2006 15:04 MST"
)

//go:embed youtube.js
var youtubeScript string

//go:embed filters/pro.plus.txt.gz
var builtInList []byte

type Skimmer struct {
	Tide    config.Tide
	Blocked func() map[string]struct{}
}

type BlockList struct {
	ID       string
	AllowAds []string
	Rules    func() []string
}

type listSource struct {
	address string
	path    string
	date    time.Time
	size    int64
}

func NewSkimmer(dir string, tide config.Tide) *Skimmer {
	return &Skimmer{Tide: tide, Blocked: sync.OnceValue(func() map[string]struct{} { return readLists(dir, tide) })}
}

func NewBlockList(dir string, tide config.Tide) BlockList {
	return BlockList{
		ID:       blockListID(dir, tide),
		AllowAds: tide.AdSites(),
		Rules:    func() []string { return rulesFor(tide, withoutRepeats(tide, readLists(dir, tide))) },
	}
}

func blockListID(dir string, tide config.Tide) string {
	sources := sourcesOf(tide, dir)
	if len(sources) == 0 {
		return ""
	}
	sum := sha256.New()
	fmt.Fprintln(sum, rulesVersion, tide.AdSites())
	for _, source := range sources {
		fmt.Fprintln(sum, source.address, source.path == "", source.size, source.date.UnixNano())
	}
	return fmt.Sprintf("%x", sum.Sum(nil))
}

func sourcesOf(t config.Tide, dir string) []listSource {
	if !t.Adblock {
		return nil
	}
	var sources []listSource
	for _, list := range listsOf(t) {
		if source, ok := findList(dir, list); ok {
			sources = append(sources, source)
		}
	}
	return sources
}

func findList(dir, list string) (listSource, bool) {
	path := listFile(dir, list)
	info, err := os.Stat(path)
	if list == DefaultList {
		if date := builtInDate(); err != nil || info.ModTime().Before(date) {
			return listSource{address: list, date: date, size: int64(len(builtInList))}, true
		}
	}
	if err != nil {
		return listSource{}, false
	}
	return listSource{address: list, path: path, date: info.ModTime(), size: info.Size()}, true
}

var builtInDate = sync.OnceValue(func() time.Time {
	list, err := listSource{}.open()
	if err != nil {
		return time.Time{}
	}
	defer list.Close()
	scanner := bufio.NewScanner(list)
	for scanner.Scan() && !strings.HasPrefix(scanner.Text(), "||") {
		if text, ok := strings.CutPrefix(scanner.Text(), "! Last modified: "); ok {
			date, _ := time.Parse(listDateFormat, text)
			return date
		}
	}
	return time.Time{}
})

func (s listSource) open() (io.ReadCloser, error) {
	if s.path == "" {
		return gzip.NewReader(bytes.NewReader(builtInList))
	}
	return os.Open(s.path)
}

func readLists(dir string, tide config.Tide) map[string]struct{} {
	blocked := make(map[string]struct{})
	for _, source := range sourcesOf(tide, dir) {
		list, err := source.open()
		if err == nil {
			err = readHosts(list, blocked)
			list.Close()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "dolphin: blocklist error:", err)
		}
	}
	return blocked
}

func (s *Skimmer) RequiresHTTPS(rawURL string) bool {
	return s.Tide.HTTPSOnly && addr.IsWeb(rawURL) && !s.Tide.AllowsHTTP(addr.HostOf(rawURL))
}

func (s *Skimmer) ShouldBlock(rawURL, pageURL string) bool {
	host := addr.SiteOf(rawURL)
	return addr.IsWeb(rawURL) && covers(s.Blocked(), host) && !covers(s.Tide.AllowAds, host) &&
		!covers(s.Tide.AllowAds, addr.SiteOf(pageURL))
}

func listsOf(t config.Tide) []string {
	if len(t.Blocklists) == 0 {
		return []string{DefaultList}
	}
	return t.Blocklists
}

func PageScript(t config.Tide) string {
	if !t.Adblock || covers(t.AllowAds, "www.youtube.com") {
		return ""
	}
	return youtubeScript
}

func withoutRepeats(t config.Tide, blocked map[string]struct{}) []string {
	domains := make([]string, 0, len(blocked))
	for host := range blocked {
		_, parent, _ := strings.Cut(host, ".")
		if !covers(blocked, parent) && !covers(t.AllowAds, host) {
			domains = append(domains, host)
		}
	}
	slices.Sort(domains)
	return domains
}

func rulesFor(t config.Tide, domains []string) []string {
	exception := ""
	if sites := t.AdSites(); len(sites) > 0 {
		exception = `,{"trigger":{"url-filter":".*","if-domain":["*` + strings.Join(sites, `","*`) +
			`"]},"action":{"type":"ignore-previous-rules"}}`
	}
	var parts []string
	for part := range slices.Chunk(domains, maxRulesPerPart) {
		var rules strings.Builder
		for i, domain := range part {
			start := ","
			if i == 0 {
				start = "["
			}
			rules.WriteString(start + `{"trigger":{"url-filter":"^[^:]+://+([^:/]+\\.)?` +
				strings.ReplaceAll(domain, ".", `\\.`) + `[:/]"},"action":{"type":"block"}}`)
		}
		rules.WriteString(exception + "]")
		parts = append(parts, rules.String())
	}
	return parts
}

func covers(domains map[string]struct{}, host string) bool {
	for host != "" {
		if _, ok := domains[host]; ok {
			return true
		}
		_, host, _ = strings.Cut(host, ".")
	}
	return false
}

func readHosts(list io.Reader, into map[string]struct{}) error {
	scanner := bufio.NewScanner(list)
	scanner.Buffer(nil, maxListSize)
	for scanner.Scan() {
		for _, host := range hostsInLine(scanner.Text()) {
			host = strings.ToLower(host)
			if addr.IsDomain(host) {
				into[host] = struct{}{}
			}
		}
	}
	return scanner.Err()
}

func hostsInLine(line string) []string {
	line, _, _ = strings.Cut(line, "#")
	line = strings.TrimSpace(line)

	if rule, ok := strings.CutPrefix(line, "||"); ok {
		if host, ok := strings.CutSuffix(rule, "^"); ok {
			return []string{host}
		}
		return nil
	}

	fields := strings.Fields(line)
	if len(fields) < 2 {
		return nil
	}
	ip := net.ParseIP(fields[0])
	if ip == nil || !(ip.IsUnspecified() || ip.IsLoopback()) {
		return nil
	}
	return fields[1:]
}

func listFile(dir, list string) string {
	sum := sha256.Sum256([]byte(list))
	return filepath.Join(dir, fmt.Sprintf("%x.txt", sum[:8]))
}

func WantsDownload(dir string, tide config.Tide) bool {
	return tide.Adblock && slices.ContainsFunc(listsOf(tide), func(list string) bool {
		source, ok := findList(dir, list)
		return !ok || tide.UpdateFilters && time.Since(source.date) > maxListAge
	})
}

func Update(dir string, tide config.Tide) error {
	var problems []string
	for _, list := range listsOf(tide) {
		count, err := downloadList(dir, list, tide)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", list, err))
			continue
		}
		fmt.Printf("%s: %d domains\n", list, count)
	}
	if len(problems) > 0 {
		return errors.New("Block list not updated. " + strings.Join(problems, "; "))
	}
	return nil
}

func checkListURL(u *url.URL, tide config.Tide) error {
	if u.Scheme == "https" || tide.AllowsHTTP(strings.ToLower(u.Host)) {
		return nil
	}
	return fmt.Errorf("%s is not https", u.Redacted())
}

func downloadList(dir, list string, tide config.Tide) (int, error) {
	address, err := url.Parse(list)
	if err != nil {
		return 0, err
	}
	if err := checkListURL(address, tide); err != nil {
		return 0, err
	}

	client := http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return checkListURL(req.URL, tide)
		},
	}
	resp, err := client.Get(list)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, errors.New(resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxListSize+1))
	if err != nil {
		return 0, err
	}
	if len(data) > maxListSize {
		return 0, fmt.Errorf("larger than %d MB", maxListSize>>20)
	}

	hosts := make(map[string]struct{})
	if err := readHosts(bytes.NewReader(data), hosts); err != nil {
		return 0, err
	}
	if len(hosts) == 0 {
		return 0, errors.New("no domains found in it")
	}

	path := listFile(dir, list)
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return 0, err
	}
	return len(hosts), os.Rename(path+".tmp", path)
}
