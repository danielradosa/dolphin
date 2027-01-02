package browser

import (
	"crypto/rand"
	"fmt"
	"os"
	"strings"

	"dolphin/internal/addr"
	"dolphin/internal/blocker"
	"dolphin/internal/config"
	"dolphin/internal/engine"
)

type Dolphin struct {
	cove       config.Cove
	tide       config.Tide
	buoys      map[string]string
	skimmer    *blocker.Skimmer
	blocks     blocker.BlockList
	updating   bool
	pod        engine.Pod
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
	places        []place

	configSeen, buoysSeen config.Stamp
}

func New(startURL string) (*Dolphin, error) {
	cove, tide, err := config.Open()
	if err != nil {
		return nil, err
	}

	buoys, err := config.LoadBuoys(cove.BookmarksFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: bookmarks error:", err)
		buoys = make(map[string]string)
	}

	skimmer, blocks := blocker.NewSkimmer(cove.FiltersDir(), tide), blocker.NewBlockList(cove.FiltersDir(), tide)
	if engine.ChecksRequests {
		go skimmer.Blocked()
	}
	d := &Dolphin{
		configSeen: config.StampOf(cove.ConfigFile()),
		buoysSeen:  config.StampOf(cove.BookmarksFile()),

		cove:     cove,
		tide:     tide,
		buoys:    buoys,
		skimmer:  skimmer,
		blocks:   blocks,
		startURL: startURL,

		session: loadSession(cove.SessionFile()),
		pages:   engine.PagePrefix + strings.ToLower(rand.Text()) + "/",
	}

	whistles := engine.Whistles{
		OnReady:       d.handleReady,
		OnSubmitURL:   d.handleSubmitURL,
		OnTyping:      d.handleTyping,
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
		OnFocus:       d.handleFocus,

		OnModeChange:    d.handleModeChange,
		OnLoadingChange: d.handleLoadingChange,
		OnZoomChange:    d.handleZoomChange,
	}

	pod, err := engine.NewPod(d.options(), whistles)
	if err != nil {
		return nil, err
	}
	d.pod = pod
	return d, nil
}

func (d *Dolphin) options() engine.PodOptions {
	tide := d.tide
	return engine.PodOptions{
		DataDir:       d.cove.EngineDataDir(),
		WindowState:   d.session.Window,
		Look:          tide.Look,
		Shortcuts:     tide.ShortcutList(),
		SaveHistory:   tide.SaveHistory,
		Cookies:       tide.Cookies,
		FiltersDir:    d.cove.FiltersDir(),
		BlockList:     d.blocks,
		RequiresHTTPS: func(url string) bool { return d.skimmer.RequiresHTTPS(url) },
		ShouldBlock:   func(url, pageURL string) bool { return d.skimmer.ShouldBlock(url, pageURL) },
		KeyScript:     func(send string) string { return keyScript(tide, send) },
		KeyChange:     func(change, send string) string { return keyChange(tide, change, send) },
		PageScript:    blocker.PageScript(tide),
		LookChange:    lookChange(tide.Look),
		Pages:         d.pages,
		Page:          d.page,
	}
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
	d.followFilters()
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
	if !addr.IsWeb(address) && !strings.HasPrefix(strings.ToLower(address), "file:") {
		return
	}
	d.open(address)
}

func (d *Dolphin) open(name string) {
	if tab := d.tabs[d.activeTab]; !addr.IsBlank(tab.url) || !addr.IsBlank(tab.opening) {
		d.newTab()
	}
	d.load(name)
}

func (d *Dolphin) load(name string) {
	d.tabs[d.activeTab].opening = name
	d.pod.LoadURL(d.addressOf(name))
}

func (d *Dolphin) find(text string) {
	tab := d.tabs[d.activeTab]
	host := addr.HostOf(tab.url)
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
	if addr.IsBlank(url) {
		d.showURL()
		d.pod.ShowMessage("There is no page to bookmark", true)
		return
	}
	if err := config.AddBuoy(d.cove.BookmarksFile(), name, url); err != nil {
		d.showURL()
		d.pod.ShowMessage(err.Error(), true)
		return
	}
	d.buoys[name], d.places = url, nil
	d.buoysSeen = config.StampOf(d.cove.BookmarksFile())
	d.showURL()
	d.pod.ShowMessage("Bookmarked as "+name, false)
}

func (d *Dolphin) handleAction(name string) {
	switch name {
	case "new_tab":
		d.newTab()
		d.load(addr.BlankName)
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
	case "history", "downloads", "settings":
		d.open(addr.OwnPrefix + name)
	case "zoom_in":
		d.zoomTo(zoomAfter(d.tabs[d.activeTab].zoom))
	case "zoom_out":
		d.zoomTo(zoomBefore(d.tabs[d.activeTab].zoom))
	case "zoom_reset":
		d.zoomTo(config.NormalZoom)
	default:
		if number, ok := strings.CutPrefix(name, "tab_"); ok {
			d.switchToNumber(number)
		}
	}
}

func (d *Dolphin) handleCommand(command string) {
	page, query, _ := strings.Cut(command, "?")
	switch page {
	case addr.SettingPath:
		d.handleSetting(query)
	case addr.DownloadsPath:
		d.handleDownloadCommand(query)
	case addr.HistoryPath:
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
