package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdbool.h>
#include <stdlib.h>

void podCreate(const char *cookies, bool saveHistory);
void podSetKeys(const char *script);
void podSetFilters(const char *dir, const char *id, const char *domains);
void podRun(void);
int podNewTab(void);
void podSwitchTab(int tab);
void podCloseTab(int tab);
void podUpdateTabs(const char *titles, int active);
bool podLoadURL(const char *url);
void podBack(void);
void podForward(void);
void podReload(void);
void podFind(const char *text);
void podFocusURLBar(const char *start);
void podSetURLBar(const char *text);
void podSetTitle(const char *title);
*/
import "C"

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"unsafe"
)

const sendToMac = "action => webkit.messageHandlers.dolphin.postMessage(action)"

type macPod struct {
	opts     PodOptions
	whistles Whistles
}

var activePod *macPod

func NewPod(opts PodOptions, w Whistles) (Pod, error) {
	activePod = &macPod{opts: opts, whistles: w}
	withCString(opts.Cookies, func(cookies *C.char) {
		C.podCreate(cookies, C.bool(opts.SaveHistory))
	})
	activePod.setFilters()
	if opts.KeyScript != nil {
		withCString(opts.KeyScript(sendToMac), func(script *C.char) { C.podSetKeys(script) })
	}
	return activePod, nil
}

func (p *macPod) setFilters() {
	if len(p.opts.BlockedDomains) == 0 {
		return
	}
	domains := strings.Join(p.opts.BlockedDomains, "\n")
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(domains)))
	withCString(p.opts.FiltersDir, func(dir *C.char) {
		withCString(id, func(id *C.char) {
			withCString(domains, func(domains *C.char) { C.podSetFilters(dir, id, domains) })
		})
	})
}

func withCString(s string, use func(*C.char)) {
	c := C.CString(s)
	defer C.free(unsafe.Pointer(c))
	use(c)
}

func (p *macPod) NewTab() int       { return int(C.podNewTab()) }
func (p *macPod) SwitchTab(tab int) { C.podSwitchTab(C.int(tab)) }
func (p *macPod) CloseTab(tab int)  { C.podCloseTab(C.int(tab)) }

func (p *macPod) UpdateTabs(titles []string, active int) {
	lines := make([]string, len(titles))
	for i, title := range titles {
		lines[i] = strings.Join(strings.Fields(title), " ")
	}
	withCString(strings.Join(lines, "\n"), func(c *C.char) { C.podUpdateTabs(c, C.int(active)) })
}

func (p *macPod) LoadURL(url string) {
	withCString(url, func(c *C.char) {
		if !C.podLoadURL(c) {
			p.SetTitle("Dolphin — invalid address: " + url)
		}
	})
}

func (p *macPod) Back()    { C.podBack() }
func (p *macPod) Forward() { C.podForward() }
func (p *macPod) Reload()  { C.podReload() }

func (p *macPod) Find(text string) {
	withCString(text, func(c *C.char) { C.podFind(c) })
}

func (p *macPod) FocusURLBar(start string) {
	withCString(start, func(c *C.char) { C.podFocusURLBar(c) })
}

func (p *macPod) SetURLBar(text string) {
	withCString(text, func(c *C.char) { C.podSetURLBar(c) })
}

func (p *macPod) SetTitle(title string) {
	withCString(title, func(c *C.char) { C.podSetTitle(c) })
}

func (p *macPod) Run() { C.podRun() }

//export podReady
func podReady() {
	if f := activePod.whistles.OnReady; f != nil {
		f()
	}
}

//export podRequiresHTTPS
func podRequiresHTTPS(url *C.char) C.bool {
	f := activePod.opts.RequiresHTTPS
	return C.bool(f != nil && f(C.GoString(url)))
}

//export podSubmitURL
func podSubmitURL(input *C.char) {
	if f := activePod.whistles.OnSubmitURL; f != nil {
		f(C.GoString(input))
	}
}

//export podURLChange
func podURLChange(tab C.int, url *C.char) {
	if f := activePod.whistles.OnURLChange; f != nil {
		f(int(tab), C.GoString(url))
	}
}

//export podTitleChange
func podTitleChange(tab C.int, title *C.char) {
	if f := activePod.whistles.OnTitleChange; f != nil {
		f(int(tab), C.GoString(title))
	}
}

//export podTabEvent
func podTabEvent(event *C.char, tab C.int) {
	w := activePod.whistles
	switch name := C.GoString(event); name {
	case "opened":
		w.OnTabOpened(int(tab), false)
	case "opened_in_background":
		w.OnTabOpened(int(tab), true)
	case "picked":
		w.OnTabPicked(int(tab))
	case "closed":
		w.OnTabClosed(int(tab))
	default:
		w.OnAction(name)
	}
}
