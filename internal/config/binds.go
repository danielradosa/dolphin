package config

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

var Actions = []string{
	"scroll_down", "scroll_up", "hints", "hints_new_tab",
	"focus_url", "find", "find_next",
	"new_tab", "close_tab", "reopen_tab", "next_tab", "previous_tab",
	"back", "forward", "reload",
}

func DefaultBinds() map[string]string {
	return map[string]string{
		"j": "scroll_down",
		"k": "scroll_up",
		"f": "hints",
		"F": "hints_new_tab",
		"o": "focus_url",
		"/": "find",
		"n": "find_next",
		"t": "new_tab",
		"x": "close_tab",
		"H": "back",
		"L": "forward",
	}
}

func (t Tide) bind(key, action string) error {
	if utf8.RuneCountInString(key) != 1 {
		return fmt.Errorf("can only bind a single key, not %q", key)
	}
	if action == "none" {
		delete(t.Binds, key)
		return nil
	}
	if !slices.Contains(Actions, action) {
		return fmt.Errorf("unknown action %q, use one of: none, %s", action, strings.Join(Actions, ", "))
	}
	t.Binds[key] = action
	return nil
}

func (t Tide) OwnBinds() []string {
	defaults := DefaultBinds()
	var lines []string
	for key, action := range t.Binds {
		if defaults[key] != action {
			lines = append(lines, key+" "+action)
		}
	}
	for key := range defaults {
		if _, ok := t.Binds[key]; !ok {
			lines = append(lines, key+" none")
		}
	}
	slices.Sort(lines)
	return lines
}
