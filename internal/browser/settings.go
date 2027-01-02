package browser

import (
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"dolphin/internal/addr"
	"dolphin/internal/blocker"
	"dolphin/internal/config"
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

func settingsOf(t config.Tide) []setting {
	yesNo := []settingOption{{"yes", "Yes"}, {"no", "No"}}
	answer := map[bool]string{true: "yes", false: "no"}
	homepage := t.Homepage
	if homepage == addr.BlankName {
		homepage = ""
	}
	var searches []string
	for _, prefix := range slices.Sorted(maps.Keys(t.Searches)) {
		searches = append(searches, prefix+" "+t.Searches[prefix])
	}
	httpSites := slices.Sorted(maps.Keys(t.AllowHTTP))

	return []setting{
		{Name: "homepage", Label: "Start page", Hint: "Opens when Dolphin starts", Value: homepage, Empty: addr.BlankName},
		{Name: "restore_tabs", Label: "Open the last tabs again", Hint: "When Dolphin starts, instead of the start page",
			Value: answer[t.RestoreTabs], Options: yesNo},
		{Name: "default_search", Label: "Search with", Hint: "Your words are added at the end of this address",
			Value: t.DefaultSearch, Empty: "https://duckduckgo.com/?q="},
		{Name: "search", Label: "Search one site", Hint: "A short name and an address on each line, then type \"w dolphins\"",
			Value: strings.Join(searches, "\n"), Empty: "w https://en.wikipedia.org/w/index.php?search=", Lines: true},
		{Name: "suggestions", Label: "Suggestions while typing", Hint: "From your bookmarks and the pages you visited. They stay on this computer",
			Value: answer[t.Suggestions], Options: yesNo},
		{Name: "adblock", Label: "Block ads", Hint: "And trackers, also in YouTube videos", Value: answer[t.Adblock], Options: yesNo},
		{Name: "update_filters", Label: "Update the block list by itself", Hint: "Once a week. Otherwise only when you type :filters in the address bar",
			Value: answer[t.UpdateFilters], Options: yesNo},
		{Name: "allow_ads", Label: "Sites that may show ads", Hint: "One site on each line",
			Value: strings.Join(t.AdSites(), "\n"), Empty: "example.com", Lines: true},
		{Name: "blocklist", Label: "Block lists", Hint: "One address on each line, used instead of the built-in list",
			Value: strings.Join(t.Blocklists, "\n"), Empty: blocker.DefaultList, Lines: true},
		{Name: "https_only", Label: "Only https", Hint: "Opens http pages as https", Value: answer[t.HTTPSOnly], Options: yesNo},
		{Name: "allow_http", Label: "Sites that may use http", Hint: "One site on each line",
			Value: strings.Join(httpSites, "\n"), Empty: "example.com", Lines: true},
		{Name: "save_history", Label: "Keep visited pages", Hint: "And finished downloads. Turning this off deletes both lists", Value: answer[t.SaveHistory], Options: yesNo},
		{Name: "cookies", Label: "Keep cookies", Hint: "They keep you signed in", Value: t.Cookies,
			Options: []settingOption{{"persistent", "Yes"}, {"session", "Until closed"}, {"none", "No"}}},
		{Name: "theme", Label: "Look", Value: t.Look.Theme,
			Options: []settingOption{{"system", "Like the system"}, {"light", "Light"}, {"dark", "Dark"}}},
		{Name: "font", Label: "Font", Hint: "The name of a font on this computer", Value: t.Look.Font, Empty: "The system font"},
		{Name: "font_size", Label: "Font size", Hint: "For Dolphin itself, from 9 to 24. Websites keep theirs",
			Value: strconv.Itoa(t.Look.Size), Empty: strconv.Itoa(config.NormalSize)},
		{Name: "color", Label: "Colors", Hint: "A part, its color in light and in dark on each line: " + strings.Join(config.ColorNames, ", "),
			Value: strings.Join(t.Look.OwnColors(), "\n"), Empty: "bar #ececec #262626", Lines: true},
		{Name: "shortcut", Label: "Shortcuts", Hint: "Keys and an action on each line: " + strings.Join(config.ShortcutActions(), ", "),
			Value: strings.Join(t.OwnShortcuts(), "\n"), Empty: config.ShortcutExample(), Lines: true},
		{Name: "zoom", Label: "Zoom", Hint: "A site and a percentage on each line. The buttons at the bottom right fill this in",
			Value: strings.Join(t.ZoomLines(), "\n"), Empty: "example.com 125", Lines: true},
		{Name: "letter_keys", Label: "Single-letter keys", Hint: "Control Dolphin with j, k, f and others. Turn this off for games and sites with their own shortcuts",
			Value: answer[t.LetterKeys], Options: yesNo},
		{Name: "bind", Label: "Change the letters", Hint: "A key and an action on each line: " + strings.Join(append(slices.Clone(config.Actions), "none"), ", "),
			Value: strings.Join(t.OwnBinds(), "\n"), Empty: "J next_tab", Lines: true},
	}
}

func (d *Dolphin) settingsPage() map[string]any {
	tide, err := config.LoadTide(d.cove.ConfigFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: config error:", err)
	}
	return map[string]any{"Settings": settingsOf(tide), "File": d.cove.ConfigFile()}
}

func (d *Dolphin) handleSetting(query string) {
	form, err := url.ParseQuery(query)
	if err == nil {
		err = config.SaveSetting(d.cove.ConfigFile(), form.Get("name"), form.Get("value"))
	}
	if err != nil {
		d.pod.ShowMessage("Not saved: "+err.Error(), true)
		return
	}
	d.loadConfig("Saved")
}

func (d *Dolphin) handleFocus() {
	if config.StampOf(d.cove.ConfigFile()) != d.configSeen {
		d.loadConfig("Your config file is loaded again")
	}
	if seen := config.StampOf(d.cove.BookmarksFile()); seen != d.buoysSeen {
		d.buoysSeen = seen
		if buoys, err := config.LoadBuoys(d.cove.BookmarksFile()); err == nil {
			d.buoys, d.places = buoys, nil
		}
	}
}

func (d *Dolphin) loadConfig(news string) {
	d.configSeen = config.StampOf(d.cove.ConfigFile())
	tide, problems, err := config.CheckTide(d.cove.ConfigFile())
	if err != nil {
		d.pod.ShowMessage("The config file cannot be read: "+err.Error(), true)
		return
	}
	d.useTide(tide)
	if len(problems) > 0 {
		d.pod.ShowMessage("Config file, "+problems[0], true)
	} else {
		d.pod.ShowMessage(news, false)
	}
	d.followFilters()
}

func (d *Dolphin) useTide(tide config.Tide) {
	d.tide, d.skimmer.Tide, d.places = tide, tide, nil
	d.pod.Apply(d.options())
	d.zoomTabs()
	d.showTabs()
	d.showURL()
	d.rememberTabs()
	if !tide.SaveHistory {
		d.forgetVisits()
		d.forgetDownloads()
	}
}
