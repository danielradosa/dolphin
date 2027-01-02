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

	applied []engine.PodOptions
	blocks  []string

	suggestions []engine.Suggestion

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
func (p *fakePod) Apply(opts engine.PodOptions) { p.applied = append(p.applied, opts) }
func (p *fakePod) SetBlockList(list blocker.BlockList, done func(bool)) {
	p.blocks = append(p.blocks, list.ID)
	done(true)
}
func (p *fakePod) ShowSuggestions(list []engine.Suggestion) { p.suggestions = list }
func (p *fakePod) Reload()                                  { p.reloads++ }
func (p *fakePod) StopDownload(id int)                      { p.stopped = append(p.stopped, id) }
func (p *fakePod) DownloadProgress(int) (int64, int64)      { return 12_000_000, 80_000_000 }
func (p *fakePod) OpenFile(path string)                     { p.opened = append(p.opened, path) }
func (p *fakePod) SetTitle(string)                          {}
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
	d := &Dolphin{configSeen: config.StampOf(cove.ConfigFile()), cove: cove, tide: tide, skimmer: blocker.NewSkimmer(folder, tide), buoys: map[string]string{},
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

func TestSettingsApplyAtOnce(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	d.handleSetting("name=theme&value=dark")
	d.handleSetting("name=letter_keys&value=yes")
	d.handleSetting("name=cookies&value=none")
	d.handleSetting("name=shortcut&value=ctrl%2Bj+zoom_in")
	last := pod.applied[len(pod.applied)-1]
	if last.Look.Theme != "dark" || last.Cookies != "none" || last.Shortcuts[0].Action != "zoom_in" ||
		!strings.Contains(last.KeyScript(""), "keydown") || !strings.Contains(last.LookChange, "color-scheme: dark") {
		t.Errorf("applied %+v", last)
	}
	d.handleSetting("name=letter_keys&value=no")
	if last := pod.applied[len(pod.applied)-1]; strings.Contains(last.KeyScript(""), "keydown") || !strings.Contains(last.KeyChange("here", ""), "change = here; if (change) { change(null)") || strings.Contains(last.KeyChange("here", ""), "keydown") {
		t.Errorf("the letters stay on: %s", last.KeyChange("here", ""))
	}
	for _, message := range pod.messages {
		if strings.Contains(message, "estart") {
			t.Errorf("message %q", message)
		}
	}
}

func TestWebsitesCannotReachTheKeys(t *testing.T) {
	tide := config.DefaultTide()
	tide.LetterKeys = true
	if script := keyScript(tide, "SENDS"); strings.Contains(script, "Symbol.for") || strings.Contains(script, "window[") {
		t.Error("the script of every page leaves something on the window by itself")
	}
}

func TestTheAdBlockerFollowsTheSettings(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	d.handleSetting("name=adblock&value=yes")
	d.handleSetting("name=allow_ads&value=a.com")
	d.handleSetting("name=homepage&value=https://a.com")
	d.handleSetting("name=adblock&value=no")
	if len(pod.blocks) != 3 || pod.blocks[0] == "" || pod.blocks[0] == pod.blocks[1] || pod.blocks[2] != "" {
		t.Errorf("block lists %q", pod.blocks)
	}
	if d.skimmer.ShouldBlock("https://www.googletagmanager.com/gtm.js", "") {
		t.Error("ads are blocked while the ad blocker is off")
	}
}

func TestAnEditedConfigFileIsLoaded(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	d.handleFocus()
	d.handleSetting("name=theme&value=light")
	d.handleURLChange(1, "https://a.com/")
	d.handleAction("zoom_in")
	applied := len(pod.applied)
	d.handleFocus()
	if len(pod.applied) != applied {
		t.Error("the file is loaded again after Dolphin wrote it itself")
	}
	writeFile(t, d.cove.ConfigFile(), "adblock = no\ntheme = dark\n")
	writeFile(t, d.cove.BookmarksFile(), "new https://new.com\n")
	d.handleFocus()
	if d.tide.Look.Theme != "dark" || d.tabs[0].zoom != config.NormalZoom || d.buoys["new"] != "https://new.com" {
		t.Errorf("theme %s, zoom %d, bookmarks %v", d.tide.Look.Theme, d.tabs[0].zoom, d.buoys)
	}
	writeFile(t, d.cove.ConfigFile(), "adblock = no\ntheme = pink\n")
	d.handleFocus()
	if last := pod.messages[len(pod.messages)-1]; !strings.Contains(last, "line 2: theme must be") || d.tide.Look.Theme != "system" {
		t.Errorf("message %q, theme %s", last, d.tide.Look.Theme)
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
