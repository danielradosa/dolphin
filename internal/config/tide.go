package config

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"dolphin/internal/addr"
)

type Tide struct {
	Homepage      string
	DefaultSearch string
	SaveHistory   bool
	Cookies       string // "persistent", "session", "none"
	HTTPSOnly     bool
	Adblock       bool
	LetterKeys    bool
	RestoreTabs   bool
	UpdateFilters bool
	Suggestions   bool
	AllowHTTP     map[string]bool
	Blocklists    []string
	AllowAds      map[string]struct{}
	Binds         map[string]string
	Searches      map[string]string // prefix -> search URL
	Zoom          map[string]int
	Shortcuts     map[string]string
	Look          Look
}

func DefaultTide() Tide {
	return Tide{
		Homepage:      addr.BlankName,
		DefaultSearch: "",
		SaveHistory:   false,
		Cookies:       "persistent",
		HTTPSOnly:     true,
		Adblock:       true,
		Suggestions:   true,
		AllowHTTP:     make(map[string]bool),
		AllowAds:      make(map[string]struct{}),
		Binds:         DefaultBinds(),
		Searches:      make(map[string]string),
		Zoom:          make(map[string]int),
		Shortcuts:     DefaultShortcuts(),
		Look:          DefaultLook(),
	}
}

func LoadTide(path string) (Tide, error) {
	t, problems, err := CheckTide(path)
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, "dolphin: config", problem)
	}
	return t, err
}

func CheckTide(path string) (Tide, []string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return DefaultTide(), nil, nil
	}
	if err != nil {
		return DefaultTide(), nil, err
	}
	defer f.Close()
	return readTide(f)
}

func readTide(from io.Reader) (Tide, []string, error) {
	t := DefaultTide()
	var problems []string
	lineNum := 0
	warn := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf("line %d: ", lineNum)+fmt.Sprintf(format, args...))
	}

	scanner := bufio.NewScanner(from)
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Fields(line)
		if slices.Contains(lineSettings, fields[0]) {
			if err := t.readLine(fields[0], fields[1:]); err != nil {
				warn("%v", err)
			}
			continue
		}

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			warn("ignoring %q", line)
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)

		switch key {
		case "homepage":
			if val != "" {
				t.Homepage = val
			}
		case "default_search":
			t.DefaultSearch = val
		case "save_history":
			t.SaveHistory = parseBool(val, t.SaveHistory)
		case "https_only":
			t.HTTPSOnly = parseBool(val, t.HTTPSOnly)
		case "adblock":
			t.Adblock = parseBool(val, t.Adblock)
		case "update_filters":
			t.UpdateFilters = parseBool(val, t.UpdateFilters)
		case "suggestions":
			t.Suggestions = parseBool(val, t.Suggestions)
		case "restore_tabs":
			t.RestoreTabs = parseBool(val, t.RestoreTabs)
		case "letter_keys":
			t.LetterKeys = parseBool(val, t.LetterKeys)
		case "theme", "font", "font_size":
			if err := t.Look.read(key, val); err != nil {
				warn("%v", err)
			}
		case "cookies":
			v := strings.ToLower(val)
			if v == "persistent" || v == "session" || v == "none" {
				t.Cookies = v
			} else if v != "" {
				warn("cookies must be persistent, session, or none")
			}
		default:
			warn("unknown setting %q", key)
		}
	}

	return t, problems, scanner.Err()
}

func (t *Tide) readLine(name string, fields []string) error {
	switch name {
	case "bind":
		return t.readBind(fields)
	case "shortcut":
		return t.readShortcut(fields)
	case "color":
		return t.Look.readColor(fields)
	case "zoom":
		return t.readZoom(fields)
	case "search":
		if len(fields) < 2 {
			return fmt.Errorf("expected 'search <prefix> <url>'")
		}
		t.Searches[strings.ToLower(fields[0])] = fields[1]
		return nil
	}

	if len(fields) != 1 {
		return fmt.Errorf("expected one value after %s", name)
	}
	switch value := fields[0]; name {
	case "allow_http":
		t.AllowHTTP[strings.ToLower(value)] = true
	case "blocklist":
		t.Blocklists = append(t.Blocklists, value)
	case "allow_ads":
		host := strings.ToLower(value)
		if !addr.IsDomain(host) {
			return fmt.Errorf("allow_ads needs a site like example.com, not %q", value)
		}
		t.AllowAds[host] = struct{}{}
	}
	return nil
}

func (t Tide) AllowsHTTP(host string) bool {
	return addr.IsLocalhost(host) || t.AllowHTTP[host] || t.AllowHTTP[addr.WithoutPort(host)]
}

func parseBool(s string, fallback bool) bool {
	switch strings.ToLower(s) {
	case "true", "yes", "on", "1":
		return true
	case "false", "no", "off", "0":
		return false
	default:
		return fallback
	}
}

func (t Tide) AdSites() []string {
	return slices.Sorted(maps.Keys(t.AllowAds))
}
