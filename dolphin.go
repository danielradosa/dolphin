package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

type Tab struct {
	id       int
	url      string
	title    string
	lastFind string
	findHost string
	mode     string
	loading  bool
	asleep   bool
}

const lastTabNumber = 9

var modeNames = map[string]string{
	"":       "Keys",
	"keys":   "Keys",
	"typing": "Typing",
	"hints":  "Hints",
}

type Dolphin struct {
	cove       Cove
	tide       Tide
	buoys      map[string]string
	skimmer    *Skimmer
	blocked    int
	updating   bool
	letterKeys bool
	pod        Pod
	startURL   string
	pages      string
	session    session
	tabs       []*Tab
	activeTab  int
	closedURLs []string
}

func openConfig() (Cove, Tide, error) {
	cove, err := OpenCove()
	if err != nil {
		return Cove{}, Tide{}, err
	}
	if err := cove.EnsureDirs(); err != nil {
		return Cove{}, Tide{}, err
	}

	tide, err := LoadTide(cove.ConfigFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: config error:", err)
	}
	return cove, tide, nil
}

func NewDolphin(startURL string) (*Dolphin, error) {
	cove, tide, err := openConfig()
	if err != nil {
		return nil, err
	}

	buoys, err := LoadBuoys(cove.BookmarksFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: bookmarks error:", err)
		buoys = make(map[string]string)
	}

	skimmer := LoadSkimmer(cove.FiltersDir(), tide)
	domains := skimmer.BlockedDomains()
	d := &Dolphin{
		cove:     cove,
		tide:     tide,
		buoys:    buoys,
		skimmer:  skimmer,
		blocked:  len(domains),
		startURL: startURL,

		letterKeys: tide.LetterKeys,
		session:    loadSession(cove.SessionFile()),
		pages:      pagePrefix + strings.ToLower(rand.Text()) + "/",
	}

	opts := PodOptions{
		DataDir:        cove.EngineDataDir(),
		WindowState:    d.session.Window,
		SaveHistory:    tide.SaveHistory,
		Cookies:        tide.Cookies,
		FiltersDir:     cove.FiltersDir(),
		BlockedDomains: domains,
		AllowAds:       tide.adSites(),
		RequiresHTTPS:  func(url string) bool { return d.skimmer.RequiresHTTPS(url) },
		ShouldBlock:    func(url, pageURL string) bool { return d.skimmer.ShouldBlock(url, pageURL) },
		KeyScript:      tide.KeyScript,
		PageScript:     tide.PageScript(),
		Pages:          d.pages,
		Page:           d.page,
	}

	whistles := Whistles{
		OnReady:       d.handleReady,
		OnSubmitURL:   d.handleSubmitURL,
		OnURLChange:   d.handleURLChange,
		OnTitleChange: d.handleTitleChange,
		OnTabOpened:   d.handleTabOpened,
		OnTabPicked:   d.pickTab,
		OnTabClosed:   d.closeTab,
		OnAction:      d.handleAction,
		OnSetting:     d.handleSetting,
		OnWindowState: d.handleWindowState,

		OnModeChange:    d.handleModeChange,
		OnLoadingChange: d.handleLoadingChange,
	}

	pod, err := NewPod(opts, whistles)
	if err != nil {
		return nil, err
	}
	d.pod = pod
	return d, nil
}

func (d *Dolphin) Run() {
	d.pod.Run()
}

func (d *Dolphin) handleReady() {
	restored := d.restoreTabs()
	if !restored || d.startURL != "" {
		d.newTab()
	}
	if filtersAreOld(d.cove.FiltersDir(), d.tide) {
		d.updateFilters()
	}
	if d.startURL != "" {
		d.handleSubmitURL(d.startURL)
	} else if !restored {
		d.handleSubmitURL(d.tide.Homepage)
	}
}

func (d *Dolphin) handleSubmitURL(input string) {
	trimmed := strings.TrimSpace(input)

	if name, ok := strings.CutPrefix(trimmed, ":b "); ok {
		d.saveBookmark(name)
		return
	}

	if trimmed == ":filters" {
		d.updateFilters()
		return
	}

	if text, ok := strings.CutPrefix(trimmed, "/"); ok {
		d.find(text)
		return
	}

	d.load(Locate(trimmed, d.tide, d.buoys))
}

func (d *Dolphin) load(name string) {
	d.pod.LoadURL(d.addressOf(name))
}

func (d *Dolphin) updateFilters() {
	d.showURL()
	if !d.tide.Adblock {
		d.pod.ShowMessage("The ad blocker is off in your config", true)
		return
	}
	if d.updating {
		return
	}
	d.updating = true
	d.pod.ShowMessage("Downloading the block list", false)

	tide := d.tide
	go func() {
		err := UpdateFilters(d.cove.FiltersDir(), tide)
		skimmer := LoadSkimmer(d.cove.FiltersDir(), tide)
		domains := skimmer.BlockedDomains()
		d.pod.Later(func() { d.useFilters(skimmer, domains, err) })
	}()
}

func (d *Dolphin) useFilters(skimmer *Skimmer, domains []string, problem error) {
	if problem != nil {
		fmt.Fprintln(os.Stderr, "dolphin:", problem)
	}
	d.skimmer = skimmer
	d.pod.SetBlockedDomains(domains, func(ok bool) {
		d.updating = false
		if ok {
			d.blocked = len(domains)
		}
		switch {
		case problem != nil:
			d.pod.ShowMessage(problem.Error(), true)
		case !ok:
			d.pod.ShowMessage("The ad blocker could not use the new list", true)
		default:
			d.pod.ShowMessage(fmt.Sprintf("Blocking %d domains. Reload to use it on this page", len(domains)), false)
		}
	})
}

func (d *Dolphin) find(text string) {
	tab := d.tabs[d.activeTab]
	host := hostOf(tab.url)
	if text != "" {
		tab.lastFind, tab.findHost = text, host
	}
	d.showURL()
	if tab.lastFind != "" && tab.findHost == host {
		d.pod.Find(tab.lastFind)
	}
}

func (d *Dolphin) saveBookmark(name string) {
	name = strings.ToLower(strings.TrimSpace(name))
	url := d.tabs[d.activeTab].url
	if isBlank(url) {
		d.showURL()
		d.pod.ShowMessage("There is no page to bookmark", true)
		return
	}
	if err := AddBuoy(d.cove.BookmarksFile(), name, url); err != nil {
		d.showURL()
		d.pod.ShowMessage(err.Error(), true)
		return
	}
	d.buoys[name] = url
	d.showURL()
	d.pod.ShowMessage("Bookmarked as "+name, false)
}

func (d *Dolphin) handleURLChange(id int, u string) {
	i := d.indexOf(id)
	if i < 0 || d.tabs[i].asleep {
		return
	}
	d.tabs[i].url = d.nameOf(u)
	if i == d.activeTab {
		d.showURL()
	}
	d.rememberTabs()
}

func (d *Dolphin) handleTitleChange(id int, title string) {
	i := d.indexOf(id)
	if i < 0 || d.tabs[i].asleep {
		return
	}
	d.tabs[i].title = title
	if i == d.activeTab {
		d.showTitle()
	}
	d.showTabs()
}

func (d *Dolphin) handleModeChange(id int, mode string) {
	if i := d.indexOf(id); i >= 0 {
		d.tabs[i].mode = mode
		d.showStatus()
	}
}

func (d *Dolphin) handleLoadingChange(id int, loading bool) {
	if i := d.indexOf(id); i >= 0 {
		d.tabs[i].loading = loading
		d.showStatus()
	}
}

func (d *Dolphin) handleTabOpened(id int, inBackground bool) {
	d.tabs = append(d.tabs, &Tab{id: id})
	if inBackground {
		d.showTabs()
		return
	}
	d.switchTo(len(d.tabs) - 1)
}

func (d *Dolphin) handleAction(name string) {
	switch name {
	case "new_tab":
		d.newTab()
		d.load(blankName)
	case "close_tab":
		d.closeTab(d.tabs[d.activeTab].id)
	case "reopen_tab":
		d.reopenTab()
	case "next_tab":
		d.switchTo((d.activeTab + 1) % len(d.tabs))
	case "previous_tab":
		d.switchTo((d.activeTab + len(d.tabs) - 1) % len(d.tabs))
	case "focus_url":
		d.pod.FocusURLBar("")
	case "find":
		d.pod.FocusURLBar("/")
	case "find_next":
		d.find("")
	case "back":
		d.pod.Back()
	case "forward":
		d.pod.Forward()
	case "reload":
		d.pod.Reload()
	default:
		if number, ok := strings.CutPrefix(name, "tab_"); ok {
			d.switchToNumber(number)
		}
	}
}

func (d *Dolphin) switchToNumber(digit string) {
	number, err := strconv.Atoi(digit)
	if err != nil || number < 1 {
		return
	}
	if number == lastTabNumber {
		number = len(d.tabs)
	}
	if number <= len(d.tabs) {
		d.switchTo(number - 1)
	}
}

func (d *Dolphin) newTab() {
	d.handleTabOpened(d.pod.NewTab(), false)
}

func (d *Dolphin) pickTab(id int) {
	if i := d.indexOf(id); i >= 0 {
		d.switchTo(i)
	}
}

func (d *Dolphin) switchTo(index int) {
	d.activeTab = index
	tab := d.tabs[index]
	d.pod.SwitchTab(tab.id)
	if tab.asleep {
		tab.asleep = false
		d.load(tab.url)
	}
	d.showURL()
	d.showTitle()
	d.showTabs()
	d.rememberTabs()
}

func (d *Dolphin) closeTab(id int) {
	i := d.indexOf(id)
	if i < 0 {
		return
	}
	if u := d.tabs[i].url; !isBlank(u) {
		d.closedURLs = append(d.closedURLs, u)
	}
	wasActive := i == d.activeTab
	d.tabs = slices.Delete(d.tabs, i, i+1)
	if i < d.activeTab {
		d.activeTab--
	}
	if len(d.tabs) > 0 {
		if wasActive {
			d.switchTo(min(i, len(d.tabs)-1))
		} else {
			d.showTabs()
		}
	}
	d.rememberTabs()
	d.pod.CloseTab(id)
}

func (d *Dolphin) reopenTab() {
	last := len(d.closedURLs) - 1
	if last < 0 {
		return
	}
	url := d.closedURLs[last]
	d.closedURLs = d.closedURLs[:last]
	d.newTab()
	d.load(url)
}

func (d *Dolphin) indexOf(id int) int {
	return slices.IndexFunc(d.tabs, func(t *Tab) bool { return t.id == id })
}

func (d *Dolphin) showURL() {
	url := d.tabs[d.activeTab].url
	if url == blankPage {
		url = blankName
	}
	d.pod.SetURLBar(url)
}

func (d *Dolphin) showTitle() {
	title := d.tabs[d.activeTab].title
	if title == "" {
		d.pod.SetTitle("Dolphin")
		return
	}
	d.pod.SetTitle(title + " — Dolphin")
}

func (d *Dolphin) showTabs() {
	labels := make([]TabLabel, len(d.tabs))
	for i, tab := range d.tabs {
		title := tab.title
		if title == "" && !isBlank(tab.url) {
			title = tab.url
		}
		if title == "" {
			title = "New tab"
		}
		labels[i] = TabLabel{id: tab.id, title: strings.Join(strings.Fields(title), " ")}
	}
	d.pod.UpdateTabs(labels, d.activeTab)
	d.showStatus()
}

func (d *Dolphin) showStatus() {
	tab := d.tabs[d.activeTab]
	side := ""
	switch {
	case tab.loading:
		side = "Loading"
	case len(d.tabs) > 1:
		side = fmt.Sprintf("%d of %d", d.activeTab+1, len(d.tabs))
	}
	mode := ""
	if d.letterKeys {
		mode = modeNames[tab.mode]
	}
	d.pod.SetStatus(mode, side)
}

func isBlank(url string) bool {
	return url == "" || url == blankPage || url == blankName
}
