package browser

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"dolphin/internal/addr"
	"dolphin/internal/config"
	"dolphin/internal/engine"
)

const lastTabNumber = 9

var modeNames = map[string]string{
	"":       "Keys",
	"keys":   "Keys",
	"typing": "Typing",
	"hints":  "Hints",
}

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

func (d *Dolphin) handleTabOpened(id int, inBackground bool) {
	d.tabs = append(d.tabs, &Tab{id: id, zoom: config.NormalZoom})
	if inBackground {
		d.showTabs()
		return
	}
	d.switchTo(len(d.tabs) - 1)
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
	if u := d.tabs[i].url; !addr.IsBlank(u) {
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
	if url == addr.EmptyPage {
		url = addr.BlankName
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
	labels := make([]engine.TabLabel, len(d.tabs))
	for i, tab := range d.tabs {
		title := tab.title
		if title == "" && !addr.IsBlank(tab.url) {
			title = tab.url
		}
		if title == "" {
			title = "New tab"
		}
		labels[i] = engine.TabLabel{ID: tab.id, Title: strings.Join(strings.Fields(title), " ")}
	}
	d.pod.UpdateTabs(labels, d.activeTab)
	d.showStatus()
}

func (d *Dolphin) showStatus() {
	tab := d.tabs[d.activeTab]
	side := ""
	switch {
	case tab.loading && tab.url != addr.DownloadsName:
		side = "Loading"
	case len(d.tabs) > 1:
		side = fmt.Sprintf("%d of %d", d.activeTab+1, len(d.tabs))
	}
	mode := ""
	if d.tide.LetterKeys {
		mode = modeNames[tab.mode]
	}
	d.pod.SetStatus(mode, side, tab.zoom)
}

func (d *Dolphin) handleURLChange(id int, u string) {
	i := d.indexOf(id)
	if i < 0 || d.tabs[i].asleep {
		return
	}
	address := d.nameOf(u)
	d.startVisit(d.tabs[i], address)
	if d.tabs[i].url == addr.DownloadsName && address != addr.DownloadsName {
		d.tabs[i].title = ""
	}
	old := d.tabs[i].url
	d.tabs[i].url = address
	if old == "" || addr.SiteOf(old) != addr.SiteOf(address) {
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
	if title == "" && d.tabs[i].url == addr.DownloadsName {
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
