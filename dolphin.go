package main

import (
	"fmt"
	"os"
	"strings"
)

type Dolphin struct {
	cove       Cove
	tide       Tide
	buoys      map[string]string
	pod        Pod
	startURL   string
	currentURL string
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

	d := &Dolphin{
		cove:     cove,
		tide:     tide,
		buoys:    buoys,
		startURL: startURL,
	}

	skimmer := LoadSkimmer(cove.FiltersDir(), tide)
	opts := PodOptions{
		DataDir:        cove.EngineDataDir(),
		SaveHistory:    tide.SaveHistory,
		Cookies:        tide.Cookies,
		FiltersDir:     cove.FiltersDir(),
		BlockedDomains: skimmer.BlockedDomains(),
		RequiresHTTPS:  skimmer.RequiresHTTPS,
	}

	whistles := Whistles{
		OnReady:       d.handleReady,
		OnSubmitURL:   d.handleSubmitURL,
		OnURLChange:   d.handleURLChange,
		OnTitleChange: d.handleTitleChange,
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
	d.pod.SetTitle("Dolphin")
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

	target, err := Locate(trimmed, d.tide, d.buoys)
	if err != nil {
		fmt.Println("dolphin:", err)
		d.pod.SetTitle("Dolphin — " + err.Error())
		return
	}
	d.pod.LoadURL(target)
}

func (d *Dolphin) saveBookmark(name string) {
	name = strings.ToLower(strings.TrimSpace(name))
	if d.currentURL == "" || d.currentURL == "about:blank" {
		d.pod.SetTitle("Dolphin — nothing to bookmark")
		return
	}
	if err := AddBuoy(d.cove.BookmarksFile(), name, d.currentURL); err != nil {
		d.pod.SetTitle("Dolphin — " + err.Error())
		return
	}
	d.buoys[name] = d.currentURL
	d.pod.SetURLBar(d.currentURL)
	d.pod.SetTitle("Dolphin — bookmarked as " + name)
}

func (d *Dolphin) handleURLChange(u string) {
	d.currentURL = u
	if u == "about:blank" {
		d.pod.SetURLBar("")
		return
	}
	d.pod.SetURLBar(u)
}

func (d *Dolphin) handleTitleChange(title string) {
	if title == "" {
		d.pod.SetTitle("Dolphin")
		return
	}
	d.pod.SetTitle(title + " — Dolphin")
}
