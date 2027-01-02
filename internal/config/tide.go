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
	AllowHTTP     map[string]bool
	Blocklists    []string
	AllowAds      map[string]struct{}
	Binds         map[string]string
	Searches      map[string]string // prefix -> search URL
	Zoom          map[string]int
}

func DefaultTide() Tide {
	return Tide{
		Homepage:      addr.BlankName,
		DefaultSearch: "",
		SaveHistory:   false,
		Cookies:       "persistent",
		HTTPSOnly:     true,
		Adblock:       true,
		AllowHTTP:     make(map[string]bool),
		AllowAds:      make(map[string]struct{}),
		Binds:         DefaultBinds(),
		Searches:      make(map[string]string),
		Zoom:          make(map[string]int),
	}
}

func LoadTide(path string) (Tide, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return DefaultTide(), nil
	}
	if err != nil {
		return DefaultTide(), err
	}
	defer f.Close()

	t, problems, err := readTide(f)
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, "dolphin: config", problem)
	}
	return t, err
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

		if strings.HasPrefix(line, "search") || strings.HasPrefix(line, "search\t") {
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				t.Searches[strings.ToLower(fields[1])] = fields[2]
			} else {
				warn("expected 'search <prefix> <url>'")
			}
			continue
		}

		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "bind" {
			if err := t.bind(fields[1], fields[2]); err != nil {
				warn("%v", err)
			}
			continue
		}

		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "zoom" {
			percent, err := parseZoom(fields[2])
			if err != nil {
				warn("%v", err)
			} else if percent != NormalZoom {
				t.Zoom[strings.ToLower(fields[1])] = percent
			}
			continue
		}

		if fields := strings.Fields(line); len(fields) == 2 {
			switch fields[0] {
			case "allow_http":
				t.AllowHTTP[strings.ToLower(fields[1])] = true
				continue
			case "blocklist":
				t.Blocklists = append(t.Blocklists, fields[1])
				continue
			case "allow_ads":
				host := strings.ToLower(fields[1])
				if addr.IsDomain(host) {
					t.AllowAds[host] = struct{}{}
				} else {
					warn("allow_ads needs a site like example.com, not %q", fields[1])
				}
				continue
			}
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
		case "restore_tabs":
			t.RestoreTabs = parseBool(val, t.RestoreTabs)
		case "letter_keys":
			t.LetterKeys = parseBool(val, t.LetterKeys)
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
