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
	"zoom_in", "zoom_out", "zoom_reset",
	"history", "downloads", "settings",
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

func (t Tide) readBind(fields []string) error {
	if len(fields) != 2 {
		return fmt.Errorf("expected 'bind <key> <action>'")
	}
	key, action := fields[0], fields[1]
	if utf8.RuneCountInString(key) != 1 {
		return fmt.Errorf("can only bind a single key, not %q", key)
	}
	if action == noAction {
		delete(t.Binds, key)
		return nil
	}
	if !slices.Contains(Actions, action) {
		return fmt.Errorf("unknown action %q, use one of: %s, %s", action, noAction, strings.Join(Actions, ", "))
	}
	t.Binds[key] = action
	return nil
}

func (t Tide) OwnBinds() []string {
	return ownLines(DefaultBinds(), t.Binds)
}
