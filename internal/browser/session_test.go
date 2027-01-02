package browser

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"dolphin/internal/blocker"
	"dolphin/internal/config"
	"dolphin/internal/engine"
)

type fakePod struct {
	engine.Pod
	lastTab int
	active  int
	loaded  []string
	labels  []string

	messages []string
	stopped  []int
	opened   []string
	reloads  int

	zooms     []string
	shownZoom int
}

func (p *fakePod) NewTab() int       { p.lastTab++; return p.lastTab }
func (p *fakePod) SwitchTab(tab int) { p.active = tab }
func (p *fakePod) CloseTab(int)      {}
func (p *fakePod) LoadURL(url string) {
	p.loaded = append(p.loaded, fmt.Sprintf("%d %s", p.active, url))
}
func (p *fakePod) SetURLBar(string)                {}
func (p *fakePod) SetStatus(_, _ string, zoom int) { p.shownZoom = zoom }
func (p *fakePod) SetZoom(tab, percent int) {
	p.zooms = append(p.zooms, fmt.Sprintf("%d: %d", tab, percent))
}
func (p *fakePod) ShowMessage(text string, _ bool) {
	p.messages = append(p.messages, text)
}
func (p *fakePod) Reload()                             { p.reloads++ }
func (p *fakePod) StopDownload(id int)                 { p.stopped = append(p.stopped, id) }
func (p *fakePod) DownloadProgress(int) (int64, int64) { return 12_000_000, 80_000_000 }
func (p *fakePod) OpenFile(path string)                { p.opened = append(p.opened, path) }
func (p *fakePod) SetTitle(string)                     {}
func (p *fakePod) UpdateTabs(l []engine.TabLabel, _ int) {
	p.labels = nil
	for _, label := range l {
		p.labels = append(p.labels, label.Title)
	}
}

func startDolphin(t *testing.T, folder, settings string) (*Dolphin, *fakePod) {
	t.Helper()
	cove := config.Cove{Config: folder, Cache: folder, Data: folder}
	if err := os.WriteFile(cove.ConfigFile(), []byte("adblock = no\n"+settings), 0o600); err != nil {
		t.Fatal(err)
	}
	tide, err := config.LoadTide(cove.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	pod := &fakePod{}
	d := &Dolphin{look: tide.Look, cove: cove, tide: tide, skimmer: blocker.NewSkimmer(folder, tide), buoys: map[string]string{},
		pages: engine.PagePrefix + "secret/", pod: pod, session: loadSession(cove.SessionFile())}
	d.handleReady()
	return d, pod
}

func TestLastTabsOpenAgain(t *testing.T) {
	folder := t.TempDir()
	d, _ := startDolphin(t, folder, "restore_tabs = yes\n")
	d.handleURLChange(1, d.pages+"blank")
	for id, url := range []string{"https://a.com/", "https://b.com/", "", "https://c.com/"} {
		d.newTab()
		d.handleURLChange(id+2, url)
		d.handleTitleChange(id+2, strings.TrimPrefix(url, "https://"))
	}
	d.pickTab(3)
	d.handleQuit("the window")

	d, pod := startDolphin(t, folder, "restore_tabs = yes\n")
	if want := []string{"2 https://b.com/"}; !slices.Equal(pod.loaded, want) {
		t.Errorf("loaded %q, want only %q", pod.loaded, want)
	}
	if want := []string{"a.com/", "b.com/", "c.com/"}; !slices.Equal(pod.labels, want) {
		t.Errorf("tabs %q, want %q", pod.labels, want)
	}
	if d.session.Window != "the window" {
		t.Errorf("window %q", d.session.Window)
	}
	d.handleURLChange(3, "about:blank")
	d.handleTitleChange(3, "")
	d.pickTab(3)
	if last := pod.loaded[len(pod.loaded)-1]; last != "3 https://c.com/" || len(pod.loaded) != 2 {
		t.Errorf("picking a sleeping tab loaded %q", pod.loaded)
	}
	d.pickTab(2)
	d.pickTab(3)
	if len(pod.loaded) != 2 {
		t.Errorf("a tab was loaded twice: %q", pod.loaded)
	}
}

func TestTabsAreOnlyKeptWhenAskedFor(t *testing.T) {
	folder := t.TempDir()
	d, _ := startDolphin(t, folder, "")
	d.handleURLChange(1, "https://a.com/")
	d.handleQuit("size")
	saved, err := os.ReadFile(d.cove.SessionFile())
	if err != nil || strings.Contains(string(saved), "a.com") || !strings.Contains(string(saved), "size") {
		t.Errorf("saved %s, error %v", saved, err)
	}

	d.handleSetting("name=restore_tabs&value=yes")
	if len(loadSession(d.cove.SessionFile()).Tabs) != 1 {
		t.Error("turning it on does not save the open tabs")
	}
	d.handleSetting("name=restore_tabs&value=no")
	if last := loadSession(d.cove.SessionFile()); len(last.Tabs) != 0 || last.Window != "size" {
		t.Errorf("turning it off left %+v", last)
	}
}

func TestClosingTheLastTabForgetsIt(t *testing.T) {
	folder := t.TempDir()
	d, _ := startDolphin(t, folder, "restore_tabs = yes\n")
	d.handleURLChange(1, "https://a.com/")
	d.closeTab(1)
	_, pod := startDolphin(t, folder, "restore_tabs = yes\nhomepage = https://home.com\n")
	if want := []string{"1 https://home.com"}; !slices.Equal(pod.loaded, want) {
		t.Errorf("loaded %q, want %q", pod.loaded, want)
	}
}

func TestABrokenSessionFileIsIgnored(t *testing.T) {
	folder := t.TempDir()
	for _, text := range []string{"", "{", `{"tabs":[{"url":""},{"url":"about:blank"}],"active":9}`, `{"tabs":[{"url":"https://a.com"}],"active":-4}`} {
		if err := os.WriteFile((config.Cove{Data: folder}).SessionFile(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if d, _ := startDolphin(t, folder, "restore_tabs = yes\n"); len(d.tabs) != 1 || d.activeTab != 0 {
			t.Errorf("%q: %d tabs, active %d", text, len(d.tabs), d.activeTab)
		}
	}
}

func TestOwnPagesOpenWithAShortcut(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	d.handleAction("history")
	d.handleURLChange(1, d.pages+"history")
	d.handleAction("downloads")
	if want := []string{"1 " + d.pages + "blank", "1 " + d.pages + "history", "2 " + d.pages + "downloads"}; !slices.Equal(pod.loaded, want) {
		t.Errorf("loaded %q, want %q", pod.loaded, want)
	}
}

func TestLinksFromOtherApps(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	d.handleOpenURL("https://a.com/")
	d.handleOpenURL("https://b.com/")
	d.handleURLChange(1, "https://a.com/")
	d.handleURLChange(2, "https://b.com/")
	d.handleOpenURL("file:///page.html")
	d.handleOpenURL("dolphin:settings")
	d.handleOpenURL("javascript:alert(1)")
	want := []string{"1 dolphin:blank", "1 https://a.com/", "2 https://b.com/", "3 file:///page.html"}
	pod.loaded[0] = strings.Replace(pod.loaded[0], d.pages, "dolphin:", 1)
	if !slices.Equal(pod.loaded, want) || len(d.tabs) != 3 {
		t.Errorf("loaded %q in %d tabs, want %q", pod.loaded, len(d.tabs), want)
	}
}
