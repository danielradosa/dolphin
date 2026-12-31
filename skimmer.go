package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	defaultList = "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/adblock/pro.plus.txt"
	maxListSize = 64 << 20
	maxListAge  = 7 * 24 * time.Hour
)

//go:embed youtube.js
var youtubeScript string

type Skimmer struct {
	tide    Tide
	blocked map[string]struct{}
}

func LoadSkimmer(dir string, tide Tide) *Skimmer {
	s := &Skimmer{tide: tide, blocked: make(map[string]struct{})}
	if !tide.Adblock {
		return s
	}
	for _, list := range tide.lists() {
		data, err := os.ReadFile(listFile(dir, list))
		if os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "dolphin: %s is not downloaded yet, type :filters in the address bar\n", list)
			continue
		}
		if err == nil {
			err = readHosts(data, s.blocked)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "dolphin: blocklist error:", err)
		}
	}
	return s
}

func (s *Skimmer) RequiresHTTPS(rawURL string) bool {
	return s.tide.HTTPSOnly && isWeb(rawURL) && !s.tide.AllowsHTTP(hostOf(rawURL))
}

func (s *Skimmer) ShouldBlock(rawURL, pageURL string) bool {
	host := siteOf(rawURL)
	return isWeb(rawURL) && covers(s.blocked, host) && !covers(s.tide.AllowAds, host) &&
		!covers(s.tide.AllowAds, siteOf(pageURL))
}

func (t Tide) lists() []string {
	if len(t.Blocklists) == 0 {
		return []string{defaultList}
	}
	return t.Blocklists
}

func (t Tide) adSites() []string {
	return slices.Sorted(maps.Keys(t.AllowAds))
}

func (t Tide) PageScript() string {
	if !t.Adblock || covers(t.AllowAds, "www.youtube.com") {
		return ""
	}
	return youtubeScript
}

func (s *Skimmer) BlockedDomains() []string {
	domains := make([]string, 0, len(s.blocked))
	for host := range s.blocked {
		_, parent, _ := strings.Cut(host, ".")
		if !covers(s.blocked, parent) && !covers(s.tide.AllowAds, host) {
			domains = append(domains, host)
		}
	}
	slices.Sort(domains)
	return domains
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

func siteOf(rawURL string) string {
	return strings.TrimSuffix(withoutPort(hostOf(rawURL)), ".")
}

func isWeb(rawURL string) bool {
	return strings.HasPrefix(strings.ToLower(rawURL), "http")
}

func withoutPort(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return strings.Trim(host, "[]")
}

func hostOf(rawURL string) string {
	_, rest, _ := strings.Cut(rawURL, "://")
	if end := strings.IndexAny(rest, `/\?#`); end >= 0 {
		rest = rest[:end]
	}
	return strings.ToLower(rest[strings.LastIndex(rest, "@")+1:])
}

func readHosts(data []byte, into map[string]struct{}) error {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(nil, maxListSize)
	for scanner.Scan() {
		for _, host := range hostsInLine(scanner.Text()) {
			host = strings.ToLower(host)
			if isDomain(host) {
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

func isDomain(host string) bool {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return false
		}
	}
	return true
}

func listFile(dir, list string) string {
	sum := sha256.Sum256([]byte(list))
	return filepath.Join(dir, fmt.Sprintf("%x.txt", sum[:8]))
}

func filtersAreOld(dir string, tide Tide) bool {
	return tide.Adblock && slices.ContainsFunc(tide.lists(), func(list string) bool {
		info, err := os.Stat(listFile(dir, list))
		return err != nil || time.Since(info.ModTime()) > maxListAge
	})
}

func UpdateFilters(dir string, tide Tide) error {
	var problems []string
	for _, list := range tide.lists() {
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

func checkListURL(u *url.URL, tide Tide) error {
	if u.Scheme == "https" || tide.AllowsHTTP(strings.ToLower(u.Host)) {
		return nil
	}
	return fmt.Errorf("%s is not https", u.Redacted())
}

func downloadList(dir, list string, tide Tide) (int, error) {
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
	if err := readHosts(data, hosts); err != nil {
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
