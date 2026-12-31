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
		line := strings.TrimSpace(scanner.Text())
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
			} else {
				fmt.Fprintf(os.Stderr, "dolphin: config line %d: cookies must be persistent, session, or none\n", lineNum)
			}
		default:
			fmt.Fprintf(os.Stderr, "dolphin: config line %d: unknown setting %q\n", lineNum, key)
		}
	}

	return t, scanner.Err()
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
