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
	visit    *visit
	opening  string
	zoom     int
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
	blocks     string
	updating   bool
	letterKeys bool
	pod        Pod
	startURL   string
	pages      string
	session    session
	tabs       []*Tab
	activeTab  int
	closedURLs []string

	downloads       []*download
	downloadsLoaded bool
	lastDownload    int

	failedAddress string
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

	skimmer, blocks := NewSkimmer(cove.FiltersDir(), tide), NewBlockList(cove.FiltersDir(), tide)
	if checksRequests {
		go skimmer.blocked()
	}
	d := &Dolphin{
		cove:     cove,
		tide:     tide,
		buoys:    buoys,
		skimmer:  skimmer,
		blocks:   blocks.ID,
		startURL: startURL,

		letterKeys: tide.LetterKeys,
		session:    loadSession(cove.SessionFile()),
		pages:      pagePrefix + strings.ToLower(rand.Text()) + "/",
	}

	opts := PodOptions{
		DataDir:       cove.EngineDataDir(),
		WindowState:   d.session.Window,
		SaveHistory:   tide.SaveHistory,
		Cookies:       tide.Cookies,
		FiltersDir:    cove.FiltersDir(),
		BlockList:     blocks,
		RequiresHTTPS: func(url string) bool { return d.skimmer.RequiresHTTPS(url) },
		ShouldBlock:   func(url, pageURL string) bool { return d.skimmer.ShouldBlock(url, pageURL) },
		KeyScript:     tide.KeyScript,
		PageScript:    tide.PageScript(),
		Pages:         d.pages,
		Page:          d.page,
	}

	whistles := Whistles{
		OnReady:       d.handleReady,
		OnSubmitURL:   d.handleSubmitURL,
		OnOpenURL:     d.handleOpenURL,
		OnURLChange:   d.handleURLChange,
		OnTitleChange: d.handleTitleChange,
		OnTabOpened:   d.handleTabOpened,
		OnTabPicked:   d.pickTab,
		OnTabClosed:   d.closeTab,
		OnAction:      d.handleAction,
		OnCommand:     d.handleCommand,
		OnProblem:     d.handleProblem,
		OnDownload:    d.handleDownload,
		OnDownloadEnd: d.handleDownloadEnd,
		OnQuit:        d.handleQuit,

		OnModeChange:    d.handleModeChange,
		OnLoadingChange: d.handleLoadingChange,
		OnZoomChange:    d.handleZoomChange,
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
	if !d.tide.SaveHistory {
		d.forgetVisits()
		d.forgetDownloads()
	} else if err := trimHistory(d.cove.HistoryFile()); err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: history error:", err)
	}
	if wantsDownload(d.cove.FiltersDir(), d.tide) {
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

func (d *Dolphin) handleOpenURL(address string) {
	if !isWeb(address) && !strings.HasPrefix(strings.ToLower(address), "file:") {
		return
	}
	if tab := d.tabs[d.activeTab]; !isBlank(tab.url) || !isBlank(tab.opening) {
		d.newTab()
	}
	d.load(address)
}

func (d *Dolphin) load(name string) {
	d.tabs[d.activeTab].opening = name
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
		skimmer, blocks := NewSkimmer(d.cove.FiltersDir(), tide), NewBlockList(d.cove.FiltersDir(), tide)
		if checksRequests {
			skimmer.blocked()
		}
		d.pod.Later(func() { d.useFilters(skimmer, blocks, err) })
	}()
}

func (d *Dolphin) useFilters(skimmer *Skimmer, blocks BlockList, problem error) {
	if problem != nil {
		fmt.Fprintln(os.Stderr, "dolphin:", problem)
	}
	d.skimmer = skimmer
	d.pod.SetBlockList(blocks, func(ok bool) {
		d.updating = false
		if ok {
			d.blocks = blocks.ID
		}
		switch {
		case problem != nil:
			d.pod.ShowMessage(problem.Error(), true)
		case !ok:
			d.pod.ShowMessage("The ad blocker could not use the new list", true)
		default:
			d.pod.ShowMessage("The block list is up to date. Reload to use it on this page", false)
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
	address := d.nameOf(u)
	d.startVisit(d.tabs[i], address)
	if d.tabs[i].url == downloadsName && address != downloadsName {
		d.tabs[i].title = ""
	}
	old := d.tabs[i].url
	d.tabs[i].url = address
	if old == "" || siteOf(old) != siteOf(address) {
		d.zoomTab(d.tabs[i])
	}
	if i == d.activeTab {
		d.showURL()
		d.showStatus()
	}
	d.rememberTabs()
}

func (d *Dolphin) handleTitleChange(id int, title string) {
	i := d.indexOf(id)
	if i < 0 || d.tabs[i].asleep {
		return
	}
	if title == "" && d.tabs[i].url == downloadsName {
		return
	}
	d.tabs[i].title = title
	d.nameVisit(d.tabs[i], title)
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
	d.tabs = append(d.tabs, &Tab{id: id, zoom: normalZoom})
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
	case "zoom_in":
		d.zoomTo(zoomAfter(d.tabs[d.activeTab].zoom))
	case "zoom_out":
		d.zoomTo(zoomBefore(d.tabs[d.activeTab].zoom))
	case "zoom_reset":
		d.zoomTo(normalZoom)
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
	d.saveVisit(d.tabs[i])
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
	case tab.loading && tab.url != downloadsName:
		side = "Loading"
	case len(d.tabs) > 1:
		side = fmt.Sprintf("%d of %d", d.activeTab+1, len(d.tabs))
	}
	mode := ""
	if d.letterKeys {
		mode = modeNames[tab.mode]
	}
	d.pod.SetStatus(mode, side, tab.zoom)
}

func (d *Dolphin) handleCommand(command string) {
	page, query, _ := strings.Cut(command, "?")
	switch page {
	case settingPath:
		d.handleSetting(query)
	case downloadsPath:
		d.handleDownloadCommand(query)
	case historyPath:
		if query == clearHistory {
			d.forgetVisits()
			d.pod.Reload()
		}
	}
}

func (d *Dolphin) handleQuit(windowState string) {
	d.saveVisits()
	d.stopDownloads()
	now := d.openPages()
	if windowState != "" {
		now.Window = windowState
	}
	d.saveSession(now)
}

func isBlank(url string) bool {
	return url == "" || url == blankPage || url == blankName
}
