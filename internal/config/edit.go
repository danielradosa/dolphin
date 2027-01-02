package config

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"dolphin/internal/addr"
)

var (
	valueSettings = []string{"homepage", "default_search", "save_history", "https_only", "adblock", "update_filters", "cookies", "letter_keys", "restore_tabs", "suggestions", "theme", "font", "font_size"}
	lineSettings  = []string{"search", "allow_ads", "allow_http", "blocklist", "bind", "zoom", "shortcut", "color"}
	needsAddress  = []string{"default_search", "search", "blocklist"}
)

func SaveSetting(path, name, value string) error {
	wanted, err := settingLines(name, value)
	if err != nil {
		return err
	}
	text, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, []byte(replaceSetting(string(text), name, wanted)), 0o600)
}

func settingLines(name, value string) ([]string, error) {
	var lines []string
	switch {
	case slices.Contains(valueSettings, name):
		lines = []string{strings.TrimSpace(name + " = " + strings.Join(strings.Fields(value), " "))}
	case slices.Contains(lineSettings, name):
		for line := range strings.Lines(value) {
			if fields := strings.Fields(line); len(fields) > 0 {
				lines = append(lines, name+" "+strings.Join(fields, " "))
			}
		}
	default:
		return nil, fmt.Errorf("unknown setting %q", name)
	}

	_, problems, err := readTide(strings.NewReader(strings.Join(lines, "\n")))
	if err != nil {
		return nil, err
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s", problems[0])
	}
	if slices.Contains(needsAddress, name) {
		for i, line := range lines {
			fields := strings.Fields(line)
			if last := fields[len(fields)-1]; last != "=" && !addr.IsWeb(last) {
				return nil, fmt.Errorf("line %d: %q is not an address like https://example.com", i+1, last)
			}
		}
	}
	return lines, nil
}

func replaceSetting(text, name string, wanted []string) string {
	newline := "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	wanted = slices.Clone(wanted)
	var lines []string
	place := -1
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if current, ok := settingIn(line, name); ok {
			place = len(lines)
			i := slices.Index(wanted, current)
			if i < 0 {
				continue
			}
			wanted = slices.Delete(wanted, i, i+1)
			place++
		}
		lines = append(lines, line)
	}
	if place < 0 {
		place = len(lines)
	}
	lines = slices.Insert(lines, place, wanted...)
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, newline) + newline
}

func settingIn(line, name string) (string, bool) {
	line = strings.TrimPrefix(line, "\ufeff")
	if slices.Contains(lineSettings, name) {
		fields := strings.Fields(line)
		return strings.Join(fields, " "), len(fields) > 0 && fields[0] == name
	}
	key, value, ok := strings.Cut(line, "=")
	return strings.TrimSpace(name + " = " + strings.TrimSpace(value)), ok && strings.ToLower(strings.TrimSpace(key)) == name
}
