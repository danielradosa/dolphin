package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Tide struct {
	Homepage			string
	DefaultSearch	string
	SaveHistory		bool
	Cookies				string // "persistent", "session", "none"
	HTTPSOnly			bool
	Adblock				bool
	AllowHTTP			map[string]bool
	Blocklists		[]string
	AllowAds			map[string]struct{}
	Binds					map[string]string
	Searches			map[string]string // prefix -> search URL
}

func DefaultTide() Tide {
	return Tide{
		Homepage: 			"about:blank",
		DefaultSearch: 	"",
		SaveHistory: 		false,
		Cookies:				"persistent",
		HTTPSOnly:			true,
		Adblock:				true,
		AllowHTTP:			make(map[string]bool),
		AllowAds:				make(map[string]struct{}),
		Binds:					DefaultBinds(),
		Searches:				make(map[string]string),
	}
}

func LoadTide(path string) (Tide, error) {
	t := DefaultTide()

	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNum := 0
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
				fmt.Fprintf(os.Stderr, "dolphin: config line %d: expected 'search <prefix> <url>'\n", lineNum)
			}
			continue
		}

		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == "bind" {
			if err := t.bind(fields[1], fields[2]); err != nil {
				fmt.Fprintf(os.Stderr, "dolphin: config line %d: %v\n", lineNum, err)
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
				if isDomain(host) {
					t.AllowAds[host] = struct{}{}
				} else {
					fmt.Fprintf(os.Stderr, "dolphin: config line %d: allow_ads needs a site like example.com, not %q\n", lineNum, fields[1])
				}
				continue
			}
		}

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			fmt.Fprintf(os.Stderr, "dolphin: config line %d: ignoring %q\n", lineNum, line)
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
		case "cookies":
			v := strings.ToLower(val)
			if v == "persistent" || v == "session" || v == "none" {
				t.Cookies = v
			} else if v != "" {
				fmt.Fprintf(os.Stderr, "dolphin: config line %d: cookies must be persistent, session, or none\n", lineNum)
			}
		default:
			fmt.Fprintf(os.Stderr, "dolphin: config line %d: unknown setting %q\n", lineNum, key)
		}
	}

	return t, scanner.Err()
}

func (t Tide) AllowsHTTP(host string) bool {
	return isLocalhost(host) || t.AllowHTTP[host] || t.AllowHTTP[withoutPort(host)]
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
