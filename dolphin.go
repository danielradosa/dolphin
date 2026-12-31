package main

import "fmt"

type Dolphin struct {
	pod 				Pod
	searchURL		string
	startURL		string
}

func NewDolphin(startURL string) (*Dolphin, error) {
	d := &Dolphin{
		startURL: startURL,
	}

	whistles := Whistles{
		OnReady: 				d.handleReady,
		OnSubmitURL: 		d.handleSubmitURL,
		OnURLChange: 		d.handleURLChange,
		OnTitleChange:	d.handleTitleChange,
	}

	pod, err := NewPod(whistles)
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
	if d.startURL == "" {
		d.pod.LoadURL("about:blank")
		return
	}
	d.handleSubmitURL(d.startURL)
}

func (d *Dolphin) handleSubmitURL(input string) {
	target, err := Locate(input, d.searchURL)
	if err != nil {
		fmt.Println("dolphin:", err)
		d.pod.SetTitle("Dolphin - " + err.Error())
		return
	}
	d.pod.LoadURL(target)
}

func (d *Dolphin) handleURLChange(u string) {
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
	d.pod.SetTitle(title + " - Dolphin")
}
