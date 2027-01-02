package browser

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"dolphin/internal/addr"
	"dolphin/internal/config"
)

type savedTab struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

type session struct {
	Window string     `json:"window,omitempty"`
	Tabs   []savedTab `json:"tabs,omitempty"`
	Active int        `json:"active,omitempty"`
}

func loadSession(path string) session {
	data, err := os.ReadFile(path)
	if err != nil {
		return session{}
	}
	var s session
	if err := json.Unmarshal(data, &s); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: last session error:", err)
		return session{}
	}
	s.Tabs = slices.DeleteFunc(s.Tabs, func(tab savedTab) bool { return addr.IsBlank(tab.URL) })
	return s
}

func (s session) save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (s session) hasSamePages(other session) bool {
	return s.Active == other.Active && slices.EqualFunc(s.Tabs, other.Tabs, func(a, b savedTab) bool { return a.URL == b.URL })
}

func (d *Dolphin) openPages() session {
	now := session{Window: d.session.Window}
	if !d.tide.RestoreTabs {
		return now
	}
	for i, tab := range d.tabs {
		if addr.IsBlank(tab.url) {
			continue
		}
		if i <= d.activeTab {
			now.Active = len(now.Tabs)
		}
		now.Tabs = append(now.Tabs, savedTab{URL: tab.url, Title: tab.title})
	}
	return now
}

func (d *Dolphin) rememberTabs() {
	if now := d.openPages(); !now.hasSamePages(d.session) {
		d.saveSession(now)
	}
}

func (d *Dolphin) saveSession(now session) {
	d.session = now
	if err := now.save(d.cove.SessionFile()); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: last session error:", err)
	}
}

func (d *Dolphin) restoreTabs() bool {
	last := d.session
	if !d.tide.RestoreTabs || len(last.Tabs) == 0 {
		return false
	}
	for _, saved := range last.Tabs {
		d.tabs = append(d.tabs, &Tab{id: d.pod.NewTab(), url: saved.URL, title: saved.Title, asleep: true, zoom: config.NormalZoom})
	}
	d.switchTo(min(max(last.Active, 0), len(d.tabs)-1))
	return true
}
