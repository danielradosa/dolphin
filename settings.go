package main

import (
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
)

var (
	valueSettings = []string{"homepage", "default_search", "save_history", "https_only", "adblock", "update_filters", "cookies", "letter_keys", "restore_tabs"}
	lineSettings  = []string{"search", "allow_ads", "allow_http", "blocklist", "bind", "zoom"}
	needsAddress  = []string{"default_search", "search", "blocklist"}
	needsRestart  = []string{"adblock", "update_filters", "cookies", "allow_ads", "blocklist", "letter_keys", "bind"}
)

type settingOption struct{ Value, Label string }

type setting struct {
	Name, Label, Hint string
	Value, Empty      string
	Options           []settingOption
	Lines             bool
}

func (s setting) Count() string {
	if s.Value == "" {
		return "None"
	}
	return fmt.Sprintf("%d set", strings.Count(s.Value, "\n")+1)
}

func (t Tide) settings() []setting {
	yesNo := []settingOption{{"yes", "Yes"}, {"no", "No"}}
	answer := map[bool]string{true: "yes", false: "no"}
	homepage := t.Homepage
	if homepage == blankName {
		homepage = ""
	}
	var searches []string
	for _, prefix := range slices.Sorted(maps.Keys(t.Searches)) {
		searches = append(searches, prefix+" "+t.Searches[prefix])
	}
	httpSites := slices.Sorted(maps.Keys(t.AllowHTTP))

	return []setting{
		{Name: "homepage", Label: "Start page", Hint: "Opens when Dolphin starts", Value: homepage, Empty: blankName},
		{Name: "restore_tabs", Label: "Open the last tabs again", Hint: "When Dolphin starts, instead of the start page",
			Value: answer[t.RestoreTabs], Options: yesNo},
		{Name: "default_search", Label: "Search with", Hint: "Your words are added at the end of this address",
			Value: t.DefaultSearch, Empty: "https://duckduckgo.com/?q="},
		{Name: "search", Label: "Search one site", Hint: "A short name and an address on each line, then type \"w dolphins\"",
			Value: strings.Join(searches, "\n"), Empty: "w https://en.wikipedia.org/w/index.php?search=", Lines: true},
		{Name: "adblock", Label: "Block ads", Hint: "And trackers, also in YouTube videos", Value: answer[t.Adblock], Options: yesNo},
		{Name: "update_filters", Label: "Update the block list by itself", Hint: "Once a week. Otherwise only when you type :filters in the address bar",
			Value: answer[t.UpdateFilters], Options: yesNo},
		{Name: "allow_ads", Label: "Sites that may show ads", Hint: "One site on each line",
			Value: strings.Join(t.adSites(), "\n"), Empty: "example.com", Lines: true},
		{Name: "blocklist", Label: "Block lists", Hint: "One address on each line, used instead of the built-in list",
			Value: strings.Join(t.Blocklists, "\n"), Empty: defaultList, Lines: true},
		{Name: "https_only", Label: "Only https", Hint: "Opens http pages as https", Value: answer[t.HTTPSOnly], Options: yesNo},
		{Name: "allow_http", Label: "Sites that may use http", Hint: "One site on each line",
			Value: strings.Join(httpSites, "\n"), Empty: "example.com", Lines: true},
		{Name: "save_history", Label: "Keep visited pages", Hint: "And finished downloads. Turning this off deletes both lists", Value: answer[t.SaveHistory], Options: yesNo},
		{Name: "cookies", Label: "Keep cookies", Hint: "They keep you signed in", Value: t.Cookies,
			Options: []settingOption{{"persistent", "Yes"}, {"session", "Until closed"}, {"none", "No"}}},
		{Name: "zoom", Label: "Zoom", Hint: "A site and a percentage on each line. The buttons at the bottom right fill this in",
			Value: strings.Join(t.zoomLines(), "\n"), Empty: "example.com 125", Lines: true},
		{Name: "letter_keys", Label: "Single-letter keys", Hint: "Control Dolphin with j, k, f and others. Turn this off for games and sites with their own shortcuts",
			Value: answer[t.LetterKeys], Options: yesNo},
		{Name: "bind", Label: "Change the letters", Hint: "A key and an action on each line: " + strings.Join(append(slices.Clone(bindable), "none"), ", "),
			Value: strings.Join(t.ownBinds(), "\n"), Empty: "J next_tab", Lines: true},
	}
}

func (d *Dolphin) settingsPage() map[string]any {
	tide, err := LoadTide(d.cove.ConfigFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: config error:", err)
	}
	return map[string]any{"Settings": tide.settings(), "File": d.cove.ConfigFile()}
}

func (d *Dolphin) handleSetting(query string) {
	form, err := url.ParseQuery(query)
	if err == nil {
		err = SaveSetting(d.cove.ConfigFile(), form.Get("name"), form.Get("value"))
	}
	var tide Tide
	if err == nil {
		tide, err = LoadTide(d.cove.ConfigFile())
	}
	if err != nil {
		d.pod.ShowMessage("Not saved: "+err.Error(), true)
		return
	}
	d.tide, d.skimmer.tide = tide, tide
	d.zoomTabs()
	d.rememberTabs()
	if !tide.SaveHistory {
		d.forgetVisits()
		d.forgetDownloads()
	}
	if slices.Contains(needsRestart, form.Get("name")) {
		d.pod.ShowMessage("Saved. Restart Dolphin to use it", false)
		return
	}
	d.pod.ShowMessage("Saved", false)
}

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
			if last := fields[len(fields)-1]; last != "=" && !isWeb(last) {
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
