//go:build darwin || linux

package engine

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework Cocoa -framework WebKit
#cgo linux pkg-config: gtk4 webkitgtk-6.0
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>

void podSetLook(const char *theme, const char *font, int size, const char *colors);
void podSetShortcuts(const char *shortcuts);
void podCreate(const char *dataDir, const char *cookies, bool saveHistory, const char *windowState);
void podSetScripts(const char *keys, const char *page);
void podRunInPages(const char *script, const char *start);
void podRestyle(void);
void podUseShortcuts(void);
void podSetCookies(const char *cookies);
void podSetSaveHistory(bool saveHistory);
void podSetFilters(const char *dir, const char *id);
void podApplyFilters(void);
void podCompileFilters(int parts);
void podDownloadSize(int id, int64_t *received, int64_t *total);
void podStopDownload(int id);
void podOpenFile(const char *path);
void podShowFile(const char *path);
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
void podShowSuggestions(const char *lines);
void podSetStatus(const char *mode, const char *side, int zoom);
void podSetZoom(int tab, int percent);
void podShowMessage(const char *text, bool isError);
void podSetTitle(const char *title);
*/
import "C"

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"dolphin/internal/addr"
	"dolphin/internal/blocker"
	"dolphin/internal/config"
)

const (
	PagePrefix     = "dolphin://"
	ChecksRequests = false
	ownShortcut    = 16
)

const sendToWebKit = `action => webkit.messageHandlers.dolphin.postMessage(action),
  mode => webkit.messageHandlers.dolphin.postMessage("mode_" + mode),
  () => {},
  change => { window[Symbol.for("dolphin.keys")] = change; }`

const changeInWebKit = `window[Symbol.for("dolphin.keys")]`

type webkitPod struct {
	opts        PodOptions
	whistles    Whistles
	blocks      blocker.BlockList
	rules       []string
	filtersDone func(ok bool)
	keyScript   string
	queueLock   sync.Mutex
	queue       []func()
}

var activePod *webkitPod

func NewPod(opts PodOptions, w Whistles) (Pod, error) {
	activePod = &webkitPod{opts: opts, whistles: w}
	setLook(opts.Look)
	withCString(shortcutLines(opts.Shortcuts), func(shortcuts *C.char) { C.podSetShortcuts(shortcuts) })
	withCString(opts.DataDir, func(dir *C.char) {
		withCString(opts.Cookies, func(cookies *C.char) {
			withCString(opts.WindowState, func(state *C.char) { C.podCreate(dir, cookies, C.bool(opts.SaveHistory), state) })
		})
	})
	activePod.setFilters(opts.BlockList)
	activePod.setScripts()
	return activePod, nil
}

func (p *webkitPod) Apply(opts PodOptions) {
	old, oldKeys := p.opts, p.keyScript
	p.opts = opts
	if !opts.Look.Equal(old.Look) {
		setLook(opts.Look)
		C.podRestyle()
		runInPages(opts.LookChange, opts.Pages)
	}
	if lines := shortcutLines(opts.Shortcuts); lines != shortcutLines(old.Shortcuts) {
		withCString(lines, func(shortcuts *C.char) { C.podSetShortcuts(shortcuts) })
		C.podUseShortcuts()
	}
	if p.setScripts(); p.keyScript != oldKeys {
		runInPages(opts.KeyChange(changeInWebKit, sendToWebKit), "")
	}
	if opts.SaveHistory != old.SaveHistory {
		C.podSetSaveHistory(C.bool(opts.SaveHistory))
	}
	if opts.Cookies != old.Cookies {
		withCString(opts.Cookies, func(cookies *C.char) { C.podSetCookies(cookies) })
	}
}

func (p *webkitPod) setScripts() {
	p.keyScript = p.opts.KeyScript(sendToWebKit)
	withCString(p.keyScript, func(keys *C.char) {
		withCString(p.opts.PageScript, func(page *C.char) { C.podSetScripts(keys, page) })
	})
}

func runInPages(script, start string) {
	withCString(script, func(script *C.char) {
		withCString(start, func(start *C.char) { C.podRunInPages(script, start) })
	})
}

func setLook(look config.Look) {
	var colors []string
	for _, name := range config.ColorNames {
		shade := look.Colors[name]
		colors = append(colors, shade.Light[1:], shade.Dark[1:])
	}
	withCString(look.Theme, func(theme *C.char) {
		withCString(look.Font, func(font *C.char) {
			withCString(strings.Join(colors, " "), func(colors *C.char) { C.podSetLook(theme, font, C.int(look.Size), colors) })
		})
	})
}

func shortcutLines(shortcuts []config.Shortcut) string {
	bits := map[string]int{"cmd": 1, "ctrl": 2, "alt": 4, "shift": 8}
	var lines []string
	for _, shortcut := range shortcuts {
		held := 0
		for _, name := range shortcut.Modifiers {
			held |= bits[name]
		}
		if shortcut.IsOwn {
			held |= ownShortcut
		}
		lines = append(lines, fmt.Sprintf("%d %s %s", held, shortcut.Key, shortcut.Action))
	}
	return strings.Join(lines, "\n")
}

func (p *webkitPod) setFilters(list blocker.BlockList) {
	p.blocks = list
	withCString(p.opts.FiltersDir, func(dir *C.char) {
		withCString(list.ID, func(id *C.char) { C.podSetFilters(dir, id) })
	})
}

func (p *webkitPod) SetBlockList(list blocker.BlockList, done func(ok bool)) {
	p.filtersDone = done
	p.setFilters(list)
	C.podApplyFilters()
}

func (p *webkitPod) DownloadProgress(id int) (int64, int64) {
	var received, total C.int64_t
	C.podDownloadSize(C.int(id), &received, &total)
	return int64(received), int64(total)
}

func (p *webkitPod) StopDownload(id int) { C.podStopDownload(C.int(id)) }

func (p *webkitPod) OpenFile(path string) {
	withCString(path, func(c *C.char) { C.podOpenFile(c) })
}

func (p *webkitPod) ShowFile(path string) {
	withCString(path, func(c *C.char) { C.podShowFile(c) })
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
		lines[i] = fmt.Sprintf("%d %s", label.ID, label.Title)
	}
	withCString(strings.Join(lines, "\n"), func(c *C.char) { C.podUpdateTabs(c, C.int(active)) })
}

func (p *webkitPod) LoadURL(url string) {
	loaded := false
	withCString(url, func(c *C.char) { loaded = bool(C.podLoadURL(c)) })
	if !loaded {
		withCString(p.opts.Pages+addr.BadPath, func(c *C.char) { C.podLoadURL(c) })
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
	if text == addr.BlankName {
		text = "" // this bar is the text field itself, a name in it would mix with what is typed
	}
	withCString(text, func(c *C.char) { C.podSetURLBar(c) })
}

func (p *webkitPod) SetZoom(tab, percent int) { C.podSetZoom(C.int(tab), C.int(percent)) }

func (p *webkitPod) SetStatus(mode, side string, zoom int) {
	withCString(mode, func(mode *C.char) {
		withCString(side, func(side *C.char) { C.podSetStatus(mode, side, C.int(zoom)) })
	})
}

func (p *webkitPod) ShowMessage(text string, isError bool) {
	withCString(text, func(c *C.char) { C.podShowMessage(c, C.bool(isError)) })
}

func (p *webkitPod) ShowSuggestions(suggestions []Suggestion) {
	lines := make([]string, len(suggestions))
	for i, s := range suggestions {
		lines[i] = s.Title + "\t" + s.Address
	}
	withCString(strings.Join(lines, "\n"), func(lines *C.char) { C.podShowSuggestions(lines) })
}

func (p *webkitPod) SetTitle(title string) {
	withCString(title, func(c *C.char) { C.podSetTitle(c) })
}

func (p *webkitPod) Run() { C.podRun() }

//export podFocused
func podFocused() {
	activePod.whistles.OnFocus()
}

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
	return C.CString(activePod.whistles.OnProblem(Problem{
		Kind:      C.GoString(kind),
		Address:   C.GoString(url),
		Detail:    C.GoString(detail),
		Status:    int(status),
		NeedsHTTP: bool(needsHTTP),
	}))
}

//export podQuit
func podQuit(windowState *C.char) {
	activePod.whistles.OnQuit(C.GoString(windowState))
}

//export podTakeCommand
func podTakeCommand(url *C.char) C.bool {
	command, ok := addr.CommandIn(C.GoString(url), activePod.opts.Pages)
	if ok {
		activePod.Later(func() { activePod.whistles.OnCommand(command) })
	}
	return C.bool(ok)
}

//export podPrepareRules
func podPrepareRules() {
	makeRules := activePod.blocks.Rules
	go func() {
		rules := makeRules()
		activePod.Later(func() {
			activePod.rules = rules
			C.podCompileFilters(C.int(len(rules)))
			activePod.rules = nil
		})
	}()
}

//export podRules
func podRules(part C.int) *C.char {
	return C.CString(activePod.rules[part])
}

//export podStartDownload
func podStartDownload(url, name, folder *C.char, path **C.char) C.int {
	id, place := activePod.whistles.OnDownload(C.GoString(url), C.GoString(name), C.GoString(folder))
	*path = C.CString(place)
	return C.int(id)
}

//export podDownloadEnded
func podDownloadEnded(id C.int, size C.int64_t, problem *C.char) {
	activePod.whistles.OnDownloadEnd(int(id), int64(size), C.GoString(problem))
}

//export podSubmitURL
func podSubmitURL(input *C.char) {
	if f := activePod.whistles.OnSubmitURL; f != nil {
		f(C.GoString(input))
	}
}

//export podTyping
func podTyping(text *C.char) {
	activePod.whistles.OnTyping(C.GoString(text))
}

//export podOpenURL
func podOpenURL(url *C.char) {
	activePod.whistles.OnOpenURL(C.GoString(url))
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
