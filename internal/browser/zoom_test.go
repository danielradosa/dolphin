package browser

import (
	"os"
	"slices"
	"strings"
	"testing"

	"dolphin/internal/config"
)

func TestZoomSteps(t *testing.T) {
	for _, c := range []struct{ from, in, out int }{{100, 110, 90}, {120, 125, 110}, {500, 500, 400}, {25, 33, 25}, {480, 500, 400}} {
		if in, out := zoomAfter(c.from), zoomBefore(c.from); in != c.in || out != c.out {
			t.Errorf("from %d: in %d, out %d", c.from, in, out)
		}
	}
}

func TestZoomIsRememberedForEachSite(t *testing.T) {
	folder := t.TempDir()
	d, pod := startDolphin(t, folder, "# mine\nzoom old.com 80\n")
	d.handleURLChange(1, "https://a.com/x")
	d.newTab()
	d.handleURLChange(2, "https://a.com/y")
	d.newTab()
	d.handleURLChange(3, "https://old.com/")
	if pod.shownZoom != 80 {
		t.Errorf("shows %d%% on a site from the config", pod.shownZoom)
	}
	d.pickTab(1)
	d.handleAction("zoom_in")
	d.handleAction("zoom_in")
	if want := []string{"3: 80", "1: 110", "2: 110", "1: 125", "2: 125"}; !slices.Equal(pod.zooms, want) || pod.shownZoom != 125 {
		t.Errorf("zooms %v, shows %d%%", pod.zooms, pod.shownZoom)
	}
	d.handleURLChange(1, "https://b.com/")
	if pod.shownZoom != config.NormalZoom {
		t.Errorf("the next site opens at %d%%", pod.shownZoom)
	}
	saved, err := os.ReadFile(d.cove.ConfigFile())
	if err != nil || !strings.Contains(string(saved), "# mine\n") || !strings.Contains(string(saved), "zoom a.com 125\n") ||
		!strings.Contains(string(saved), "zoom old.com 80\n") {
		t.Errorf("config %q, error %v", saved, err)
	}

	d.handleSetting("name=zoom&value=b.com+50")
	if pod.shownZoom != 50 || d.tabs[1].zoom != config.NormalZoom {
		t.Errorf("after changing the settings it shows %d%%", pod.shownZoom)
	}
	d.handleAction("zoom_reset")
	if saved, _ := os.ReadFile(d.cove.ConfigFile()); strings.Contains(string(saved), "zoom") || pod.shownZoom != config.NormalZoom {
		t.Errorf("after the reset the config is %q", saved)
	}
}

func TestZoomOnOwnPagesIsNotSaved(t *testing.T) {
	d, pod := startDolphin(t, t.TempDir(), "")
	before, _ := os.ReadFile(d.cove.ConfigFile())
	d.handleURLChange(1, d.pages+"settings")
	d.handleAction("zoom_out")
	after, _ := os.ReadFile(d.cove.ConfigFile())
	if pod.shownZoom != 90 || string(before) != string(after) {
		t.Errorf("shows %d%%, config %q", pod.shownZoom, after)
	}
}
