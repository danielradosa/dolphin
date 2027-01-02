package browser

import (
	"slices"
	"strings"

	"dolphin/internal/addr"
	"dolphin/internal/config"
)

var zoomLevels = []int{25, 33, 50, 67, 75, 80, 90, 100, 110, 125, 150, 175, 200, 250, 300, 400, 500}

func zoomAfter(percent int) int {
	for _, level := range zoomLevels {
		if level > percent {
			return level
		}
	}
	return config.MaxZoom
}

func zoomBefore(percent int) int {
	for _, level := range slices.Backward(zoomLevels) {
		if level < percent {
			return level
		}
	}
	return config.MinZoom
}

func (d *Dolphin) zoomTo(percent int) {
	site := addr.SiteOf(d.tabs[d.activeTab].url)
	if percent == config.NormalZoom {
		delete(d.tide.Zoom, site)
	} else {
		d.tide.Zoom[site] = percent
	}
	d.zoomTabs()
	if site == "" {
		return
	}
	if err := config.SaveSetting(d.cove.ConfigFile(), "zoom", strings.Join(d.tide.ZoomLines(), "\n")); err != nil {
		d.pod.ShowMessage("The zoom is not saved: "+err.Error(), true)
	}
	d.configSeen = config.StampOf(d.cove.ConfigFile())
}

func (d *Dolphin) zoomTabs() {
	for _, tab := range d.tabs {
		d.zoomTab(tab)
	}
	d.showStatus()
}

func (d *Dolphin) zoomTab(tab *Tab) {
	if percent := d.tide.ZoomFor(tab.url); percent != tab.zoom {
		tab.zoom = percent
		d.pod.SetZoom(tab.id, percent)
	}
}

func (d *Dolphin) handleZoomChange(id, percent int) {
	if i := d.indexOf(id); i >= 0 && d.tabs[i].zoom != percent {
		d.tabs[i].zoom = percent
		d.showStatus()
	}
}
