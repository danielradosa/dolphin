//go:build darwin || linux

package main

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework Cocoa -framework WebKit
#cgo linux pkg-config: gtk4 webkitgtk-6.0
#include <stdbool.h>
#include <stdlib.h>

void podCreate(const char *dataDir, const char *cookies, bool saveHistory, const char *windowState);
void podSetKeys(const char *script);
void podSetPageScript(const char *script);
void podSetFilters(const char *dir, const char *id, const char *domains, const char *allowed);
void podApplyFilters(void);
void podWake(void);
void podRun(void);
int podNewTab(void);
void podSwitchTab(int tab);
void podCloseTab(int tab);
void podUpdateTabs(const char *labels, int active);
bool podLoadURL(const char *url);
void podBack(void);
void podForward(void);
void podReload(void);
void podFind(const char *text);
void podFocusURLBar(const char *start);
void podSetURLBar(const char *text);
void podSetStatus(const char *mode, const char *side);
void podShowMessage(const char *text, bool isError);
void podSetTitle(const char *title);
*/
import "C"

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"
	"unsafe"
)

const pagePrefix = "dolphin://"

const sendToWebKit = `action => webkit.messageHandlers.dolphin.postMessage(action),
  mode => webkit.messageHandlers.dolphin.postMessage("mode_" + mode),
  () => {}`

type webkitPod struct {
	opts        PodOptions
	whistles    Whistles
	filtersDone func(ok bool)
	queueLock   sync.Mutex
	queue       []func()
}

var activePod *webkitPod

func NewPod(opts PodOptions, w Whistles) (Pod, error) {
	activePod = &webkitPod{opts: opts, whistles: w}
	withCString(opts.DataDir, func(dir *C.char) {
		withCString(opts.Cookies, func(cookies *C.char) {
			withCString(opts.WindowState, func(state *C.char) { C.podCreate(dir, cookies, C.bool(opts.SaveHistory), state) })
		})
	})
	activePod.setFilters(opts.BlockedDomains)
	if opts.KeyScript != nil {
		withCString(opts.KeyScript(sendToWebKit), func(script *C.char) { C.podSetKeys(script) })
	}
	if opts.PageScript != "" {
		withCString(opts.PageScript, func(script *C.char) { C.podSetPageScript(script) })
	}
	return activePod, nil
}

func (p *webkitPod) setFilters(blocked []string) {
	domains := strings.Join(blocked, "\n")
	allowed := strings.Join(p.opts.AllowAds, "\n")
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(domains+"\n\n"+allowed)))
	withCString(p.opts.FiltersDir, func(dir *C.char) {
		withCString(id, func(id *C.char) {
			withCString(domains, func(domains *C.char) {
				withCString(allowed, func(allowed *C.char) { C.podSetFilters(dir, id, domains, allowed) })
			})
		})
	})
}

func (p *webkitPod) SetBlockedDomains(domains []string, done func(ok bool)) {
	p.filtersDone = done
	p.setFilters(domains)
	C.podApplyFilters()
}

func (p *webkitPod) Later(f func()) {
	p.queueLock.Lock()
	p.queue = append(p.queue, f)
	p.queueLock.Unlock()
	C.podWake()
}

func (p *webkitPod) runQueue() {
	p.queueLock.Lock()
	queue := p.queue
	p.queue = nil
	p.queueLock.Unlock()
	for _, f := range queue {
		f()
	}
}

func withCString(s string, use func(*C.char)) {
	c := C.CString(s)
	defer C.free(unsafe.Pointer(c))
	use(c)
}

func (p *webkitPod) NewTab() int       { return int(C.podNewTab()) }
func (p *webkitPod) SwitchTab(tab int) { C.podSwitchTab(C.int(tab)) }
func (p *webkitPod) CloseTab(tab int)  { C.podCloseTab(C.int(tab)) }

func (p *webkitPod) UpdateTabs(labels []TabLabel, active int) {
	lines := make([]string, len(labels))
	for i, label := range labels {
		lines[i] = fmt.Sprintf("%d %s", label.id, label.title)
	}
	withCString(strings.Join(lines, "\n"), func(c *C.char) { C.podUpdateTabs(c, C.int(active)) })
}

func (p *webkitPod) LoadURL(url string) {
	loaded := false
	withCString(url, func(c *C.char) { loaded = bool(C.podLoadURL(c)) })
	if !loaded {
		withCString(p.opts.Pages+badPath, func(c *C.char) { C.podLoadURL(c) })
	}
}

func (p *webkitPod) Back()    { C.podBack() }
func (p *webkitPod) Forward() { C.podForward() }
func (p *webkitPod) Reload()  { C.podReload() }

func (p *webkitPod) Find(text string) {
	withCString(text, func(c *C.char) { C.podFind(c) })
}

func (p *webkitPod) FocusURLBar(start string) {
	withCString(start, func(c *C.char) { C.podFocusURLBar(c) })
}

func (p *webkitPod) SetURLBar(text string) {
	if text == blankName {
		text = "" // this bar is the text field itself, a name in it would mix with what is typed
	}
	withCString(text, func(c *C.char) { C.podSetURLBar(c) })
}

func (p *webkitPod) SetStatus(mode, side string) {
	withCString(mode, func(mode *C.char) {
		withCString(side, func(side *C.char) { C.podSetStatus(mode, side) })
	})
}

func (p *webkitPod) ShowMessage(text string, isError bool) {
	withCString(text, func(c *C.char) { C.podShowMessage(c, C.bool(isError)) })
}

func (p *webkitPod) SetTitle(title string) {
	withCString(title, func(c *C.char) { C.podSetTitle(c) })
}

func (p *webkitPod) Run() { C.podRun() }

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

//export podPage
func podPage(url *C.char) *C.char {
	return C.CString(activePod.opts.Page(C.GoString(url)))
}

//export podIsBlank
func podIsBlank(url *C.char) C.bool {
	return C.bool(activePod.opts.isBlank(C.GoString(url)))
}

//export podProblemPage
func podProblemPage(kind, url, detail *C.char, status C.int, needsHTTP C.bool) *C.char {
	return C.CString(problemPage(trouble{
		kind:      C.GoString(kind),
		address:   C.GoString(url),
		detail:    C.GoString(detail),
		status:    int(status),
		needsHTTP: bool(needsHTTP),
	}))
}

//export podWindowState
func podWindowState(state *C.char) {
	activePod.whistles.OnWindowState(C.GoString(state))
}

//export podTakeSetting
func podTakeSetting(url *C.char) C.bool {
	query, ok := strings.CutPrefix(C.GoString(url), activePod.opts.Pages+"set?")
	if ok {
		activePod.whistles.OnSetting(query)
	}
	return C.bool(ok)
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
	case "loading", "loaded":
		w.OnLoadingChange(int(tab), name == "loading")
	case "mode_keys", "mode_typing", "mode_hints":
		w.OnModeChange(int(tab), strings.TrimPrefix(name, "mode_"))
	case "wake":
		activePod.runQueue()
	case "filters_ready", "filters_failed":
		if done := activePod.filtersDone; done != nil {
			activePod.filtersDone = nil
			done(name == "filters_ready")
		}
	default:
		w.OnAction(name)
	}
}
