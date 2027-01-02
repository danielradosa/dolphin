package config

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
)

const noAction = "none"

var (
	shortcutActions = []string{
		"focus_url", "find", "find_next",
		"new_tab", "close_tab", "reopen_tab", "next_tab", "previous_tab",
		"back", "forward", "reload",
		"zoom_in", "zoom_out", "zoom_reset",
		"history", "downloads", "settings",
	}
	modifiers = []string{"cmd", "ctrl", "alt", "shift"}
	namedKeys = []string{
		"tab", "enter", "space", "left", "right", "up", "down", "home", "end", "pageup", "pagedown", "plus", "minus",
		"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
	}
	otherNames = map[string]string{"command": "cmd", "control": "ctrl", "option": "alt", "+": "plus", "-": "minus", "return": "enter"}
)

func ShortcutActions() []string { return append(slices.Clone(shortcutActions), noAction) }

func ShortcutExample() string { return mainModifier(runtime.GOOS) + "+k focus_url" }

type Shortcut struct {
	Modifiers []string
	Key       string
	Action    string
	IsOwn     bool
}

func DefaultShortcuts() map[string]string { return shortcutsOn(runtime.GOOS) }

func shortcutsOn(system string) map[string]string {
	if system == "darwin" {
		return map[string]string{
			"cmd+l": "focus_url", "cmd+f": "find", "cmd+g": "find_next",
			"cmd+t": "new_tab", "cmd+w": "close_tab", "cmd+shift+t": "reopen_tab",
			"ctrl+tab": "next_tab", "ctrl+shift+tab": "previous_tab",
			"cmd+[": "back", "cmd+]": "forward", "cmd+r": "reload",
		}
	}
	shortcuts := map[string]string{
		"ctrl+l": "focus_url", "ctrl+f": "find", "f3": "find_next",
		"ctrl+t": "new_tab", "ctrl+w": "close_tab", "ctrl+shift+t": "reopen_tab",
		"ctrl+tab": "next_tab", "ctrl+shift+tab": "previous_tab",
		"alt+left": "back", "alt+right": "forward", "ctrl+r": "reload", "f5": "reload",
	}
	if system == "windows" {
		maps.Copy(shortcuts, map[string]string{"ctrl+plus": "zoom_in", "ctrl+minus": "zoom_out", "ctrl+0": "zoom_reset"})
	} else {
		shortcuts["ctrl+g"] = "find_next"
	}
	return shortcuts
}

func (t Tide) readShortcut(fields []string) error {
	if len(fields) != 2 {
		return fmt.Errorf("expected 'shortcut <keys> <action>'")
	}
	keys, err := parseKeys(fields[0], runtime.GOOS)
	if err != nil {
		return err
	}
	action := strings.ToLower(fields[1])
	if action == noAction {
		delete(t.Shortcuts, keys)
		return nil
	}
	if !slices.Contains(shortcutActions, action) {
		return fmt.Errorf("unknown action %q, use one of: %s, %s", fields[1], noAction, strings.Join(shortcutActions, ", "))
	}
	t.Shortcuts[keys] = action
	return nil
}

func parseKeys(text, system string) (string, error) {
	rest := strings.ToLower(text)
	held := map[string]bool{}
	for {
		name, after, ok := strings.Cut(rest, "+")
		if other, known := otherNames[name]; known {
			name = other
		}
		if !ok || after == "" || !slices.Contains(modifiers, name) {
			break
		}
		held[name], rest = true, after
	}
	key := rest
	if other, known := otherNames[key]; known {
		key = other
	}
	isNamed := slices.Contains(namedKeys, key)
	if !isNamed && utf8.RuneCountInString(key) != 1 {
		return "", fmt.Errorf("%q is not a key combination like %s+k", text, mainModifier(system))
	}
	if held["cmd"] && system != "darwin" {
		return "", fmt.Errorf("%q: cmd only exists on a Mac, use ctrl", text)
	}

	isFunction := isNamed && key[0] == 'f'
	hasMain := held["cmd"] || held["ctrl"]
	if !hasMain && !isFunction && !(held["alt"] && isNamed) {
		return "", fmt.Errorf("%q would get in the way of typing, add %s", text, mainModifier(system))
	}
	if system == "windows" && held["alt"] && !(key == "left" || key == "right") {
		return "", fmt.Errorf("%q: shortcuts with alt do not work on Windows, use ctrl", text)
	}

	var parts []string
	for _, name := range modifiers {
		if held[name] {
			parts = append(parts, name)
		}
	}
	keys := strings.Join(append(parts, key), "+")
	if use := takenFor(keys, mainModifier(system)); use != "" {
		return "", fmt.Errorf("%s is already used for %s", keys, use)
	}
	return keys, nil
}

func mainModifier(system string) string {
	if system == "darwin" {
		return "cmd"
	}
	return "ctrl"
}

func takenFor(keys, main string) string {
	key, ok := strings.CutPrefix(keys, main+"+")
	switch {
	case !ok:
		return ""
	case len(key) == 1 && key >= "1" && key <= "9":
		return "the tabs"
	case slices.Contains([]string{"a", "c", "v", "x", "z", "shift+z"}, key):
		return "editing text"
	case main == "cmd" && key == "q":
		return "quitting"
	}
	return ""
}

func (t Tide) OwnShortcuts() []string {
	return ownLines(DefaultShortcuts(), t.Shortcuts)
}

func (t Tide) ShortcutList() []Shortcut {
	defaults := DefaultShortcuts()
	var own, others []Shortcut
	for _, keys := range slices.Sorted(maps.Keys(t.Shortcuts)) {
		parts := strings.Split(keys, "+")
		last := len(parts) - 1
		shortcut := Shortcut{Modifiers: parts[:last], Key: parts[last], Action: t.Shortcuts[keys]}
		if defaults[keys] == shortcut.Action {
			others = append(others, shortcut)
		} else {
			shortcut.IsOwn = true
			own = append(own, shortcut)
		}
	}
	return append(own, others...)
}

func ownLines(defaults, now map[string]string) []string {
	var lines []string
	for key, action := range now {
		if defaults[key] != action {
			lines = append(lines, key+" "+action)
		}
	}
	for key := range defaults {
		if _, ok := now[key]; !ok {
			lines = append(lines, key+" "+noAction)
		}
	}
	slices.Sort(lines)
	return lines
}
