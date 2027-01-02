package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const (
	normalZoom = 100
	minZoom    = 25
	maxZoom    = 500
)

var zoomLevels = []int{25, 33, 50, 67, 75, 80, 90, 100, 110, 125, 150, 175, 200, 250, 300, 400, 500}

func parseZoom(text string) (int, error) {
	percent, err := strconv.Atoi(strings.TrimSuffix(text, "%"))
	if err != nil || percent < minZoom || percent > maxZoom {
		return 0, fmt.Errorf("zoom needs a number from %d to %d, not %q", minZoom, maxZoom, text)
	}
	return percent, nil
}

func (t Tide) zoomFor(address string) int {
	if percent, ok := t.Zoom[siteOf(address)]; ok {
		return percent
	}
	return normalZoom
}

func (t Tide) zoomLines() []string {
	var lines []string
	for _, site := range slices.Sorted(maps.Keys(t.Zoom)) {
		if site != "" {
			lines = append(lines, fmt.Sprintf("%s %d", site, t.Zoom[site]))
		}
	}
	return lines
}

func zoomAfter(percent int) int {
	for _, level := range zoomLevels {
		if level > percent {
			return level
		}
	}
	return maxZoom
}

func zoomBefore(percent int) int {
	for _, level := range slices.Backward(zoomLevels) {
		if level < percent {
			return level
		}
	}
	return minZoom
}

func (d *Dolphin) zoomTo(percent int) {
	site := siteOf(d.tabs[d.activeTab].url)
	if percent == normalZoom {
		delete(d.tide.Zoom, site)
	} else {
		d.tide.Zoom[site] = percent
	}
	d.zoomTabs()
	if site == "" {
		return
	}
	if err := SaveSetting(d.cove.ConfigFile(), "zoom", strings.Join(d.tide.zoomLines(), "\n")); err != nil {
		d.pod.ShowMessage("The zoom is not saved: "+err.Error(), true)
	}
}

func (d *Dolphin) zoomTabs() {
	for _, tab := range d.tabs {
		d.zoomTab(tab)
	}
	d.showStatus()
}

func (d *Dolphin) zoomTab(tab *Tab) {
	if percent := d.tide.zoomFor(tab.url); percent != tab.zoom {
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
