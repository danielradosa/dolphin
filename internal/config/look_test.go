package config

import (
	"slices"
	"strings"
	"testing"
)

func TestLookIsRead(t *testing.T) {
	tide, warnings := loadConfig(t, "theme = Dark\nfont = Helvetica Neue\nfont_size = 15\ncolor bar #FFF 102030\ncolor text #abcdef\n")
	look := tide.Look
	if warnings != "" || look.Theme != "dark" || look.Font != "Helvetica Neue" || look.Size != 15 {
		t.Errorf("warnings %q, look %+v", warnings, look)
	}
	if want := []string{"bar #ffffff #102030", "text #abcdef #abcdef"}; !slices.Equal(look.OwnColors(), want) {
		t.Errorf("colors %q, want %q", look.OwnColors(), want)
	}
}

func TestBadLooksKeepTheDefault(t *testing.T) {
	for _, line := range []string{
		"theme = pink", "font = a; } body { x", "font = \"Arial\"", "font_size = 200", "font_size = big",
		"color bar", "color sky #fff #000", "color bar red blue", "color bar #ffff", "color bar #fff #000 #111",
	} {
		tide, warnings := loadConfig(t, line+"\n")
		if warnings == "" || len(tide.Look.OwnColors()) != 0 || tide.Look.Theme != "system" || tide.Look.Font != "" || tide.Look.Size != NormalSize {
			t.Errorf("%q: warnings %q, look %+v", line, warnings, tide.Look)
		}
	}
}

func TestShortcutsAreParsed(t *testing.T) {
	for _, c := range []struct{ text, system, want string }{
		{"cmd+k", "darwin", "cmd+k"}, {"Shift+Cmd+K", "darwin", "cmd+shift+k"}, {"command+option+left", "darwin", "cmd+alt+left"},
		{"cmd++", "darwin", "cmd+plus"}, {"ctrl+-", "linux", "ctrl+minus"}, {"f6", "linux", "f6"}, {"alt+up", "linux", "alt+up"}, {"ctrl+shift+č", "linux", "ctrl+shift+č"},
		{"k", "darwin", ""}, {"shift+k", "linux", ""}, {"alt+k", "darwin", ""}, {"cmd+k", "linux", ""}, {"cmd+c", "darwin", ""}, {"ctrl+3", "linux", ""},
		{"cmd+q", "darwin", ""}, {"cmd+", "darwin", ""}, {"cmd", "darwin", ""}, {"cmd+kk", "darwin", ""}, {"alt+up", "windows", ""}, {"", "linux", ""},
	} {
		if got, err := parseKeys(c.text, c.system); got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%q on %s became %q, want %q, error %v", c.text, c.system, got, c.want, err)
		}
	}
}

func TestDefaultShortcutsAreValid(t *testing.T) {
	for _, system := range []string{"darwin", "linux", "windows"} {
		for keys, action := range shortcutsOn(system) {
			if got, err := parseKeys(keys, system); got != keys || err != nil || !slices.Contains(shortcutActions, action) {
				t.Errorf("%s on %s: %q, %v", keys, system, got, err)
			}
		}
	}
}

func TestOwnShortcutsComeFirst(t *testing.T) {
	tide, warnings := loadConfig(t, "shortcut ctrl+k focus_url\nshortcut ctrl+tab none\nshortcut ctrl+j zoom_in\n")
	if want := []string{"ctrl+j zoom_in", "ctrl+k focus_url", "ctrl+tab none"}; warnings != "" || !slices.Equal(tide.OwnShortcuts(), want) {
		t.Errorf("warnings %q, own %q", warnings, tide.OwnShortcuts())
	}
	list := tide.ShortcutList()
	if list[0].Key != "j" || list[1].Action != "focus_url" || !slices.Equal(list[1].Modifiers, []string{"ctrl"}) || len(list) != len(DefaultShortcuts())+1 {
		t.Errorf("list %+v", list)
	}
	if _, warnings := loadConfig(t, "shortcut ctrl+k fly\n"); !strings.Contains(warnings, "unknown action") {
		t.Errorf("warnings %q", warnings)
	}
}
