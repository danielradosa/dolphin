package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

type Tab struct {
	id       int
	url      string
	title    string
	lastFind string
	findHost string
}

type Dolphin struct {
	cove       Cove
	tide       Tide
	buoys      map[string]string
	skimmer    *Skimmer
	blocked    int
	updating   bool
	pod        Pod
	startURL   string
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
	}

	opts := PodOptions{
		DataDir:        cove.EngineDataDir(),
		SaveHistory:    tide.SaveHistory,
		Cookies:        tide.Cookies,
		FiltersDir:     cove.FiltersDir(),
		BlockedDomains: domains,
		AllowAds:       tide.adSites(),
		RequiresHTTPS:  skimmer.RequiresHTTPS,
		ShouldBlock:    func(url, pageURL string) bool { return d.skimmer.ShouldBlock(url, pageURL) },
		KeyScript:      tide.KeyScript,
	}

	whistles := Whistles{
		OnReady:       d.handleReady,
		OnSubmitURL:   d.handleSubmitURL,
		OnURLChange:   d.handleURLChange,
		OnTitleChange: d.handleTitleChange,
		OnTabOpened:   d.handleTabOpened,
		OnTabPicked:   d.switchTo,
		OnTabClosed:   d.closeTab,
		OnAction:      d.handleAction,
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
	d.newTab()
	if d.startURL != "" {
		d.handleSubmitURL(d.startURL)
		return
	}
	if d.tide.Homepage != "" && d.tide.Homepage != "about:blank" {
		d.handleSubmitURL(d.tide.Homepage)
		return
	}
	d.pod.LoadURL("about:blank")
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

	target, err := Locate(trimmed, d.tide, d.buoys)
	if err != nil {
		fmt.Println("dolphin:", err)
		d.pod.SetTitle("Dolphin — " + err.Error())
		return
	}
	d.pod.LoadURL(target)
}

func (d *Dolphin) updateFilters() {
	d.showURL()
	if !d.tide.Adblock {
		d.pod.SetTitle("Dolphin — the ad blocker is turned off in your config")
		return
	}
	if d.updating {
		return
	}
	d.updating = true
	d.pod.SetTitle("Dolphin — downloading the block list")

	go func() {
		err := UpdateFilters(d.cove.FiltersDir(), d.tide)
		skimmer := LoadSkimmer(d.cove.FiltersDir(), d.tide)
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
			d.pod.SetTitle("Dolphin — " + problem.Error())
		case !ok:
			d.pod.SetTitle("Dolphin — the ad blocker could not use the new list")
		default:
			d.pod.SetTitle(fmt.Sprintf("Dolphin — blocking %d domains, reload to use it here", len(domains)))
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
		d.pod.SetTitle("Dolphin — nothing to bookmark")
		return
	}
	if err := AddBuoy(d.cove.BookmarksFile(), name, url); err != nil {
		d.pod.SetTitle("Dolphin — " + err.Error())
		return
	}
	d.buoys[name] = url
	d.pod.SetURLBar(url)
	d.pod.SetTitle("Dolphin — bookmarked as " + name)
}

func (d *Dolphin) handleURLChange(id int, u string) {
	i := d.indexOf(id)
	if i < 0 {
		return
	}
	d.tabs[i].url = u
	if i == d.activeTab {
		d.showURL()
	}
}

func (d *Dolphin) handleTitleChange(id int, title string) {
	i := d.indexOf(id)
	if i < 0 {
		return
	}
	d.tabs[i].title = title
	if i == d.activeTab {
		d.showTitle()
	}
	d.showTabs()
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
		d.pod.LoadURL("about:blank")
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
	}
}

func (d *Dolphin) newTab() {
	d.handleTabOpened(d.pod.NewTab(), false)
}

func (d *Dolphin) switchTo(index int) {
	d.activeTab = index
	d.pod.SwitchTab(d.tabs[index].id)
	d.showURL()
	d.showTitle()
	d.showTabs()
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
	d.pod.LoadURL(url)
}

func (d *Dolphin) indexOf(id int) int {
	return slices.IndexFunc(d.tabs, func(t *Tab) bool { return t.id == id })
}

func (d *Dolphin) showURL() {
	url := d.tabs[d.activeTab].url
	if isBlank(url) {
		url = ""
	}
	d.pod.SetURLBar(url)
}

func (d *Dolphin) showTitle() {
	title := d.tabs[d.activeTab].title
	if title == "" && d.tide.Adblock && d.blocked == 0 {
		d.pod.SetTitle("Dolphin — not blocking ads yet, type :filters to download the block list")
		return
	}
	if title == "" {
		d.pod.SetTitle("Dolphin")
		return
	}
	d.pod.SetTitle(title + " — Dolphin")
}

func (d *Dolphin) showTabs() {
	titles := make([]string, len(d.tabs))
	for i, tab := range d.tabs {
		switch {
		case tab.title != "":
			titles[i] = tab.title
		case !isBlank(tab.url):
			titles[i] = tab.url
		default:
			titles[i] = "New Tab"
		}
	}
	d.pod.UpdateTabs(titles, d.activeTab)
}

func isBlank(url string) bool {
	return url == "" || url == "about:blank"
}
