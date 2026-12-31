package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdbool.h>
#include <stdlib.h>

void podCreate(const char *cookies, bool saveHistory);
void podSetFilters(const char *dir, const char *id, const char *domains);
void podRun(void);
bool podLoadURL(const char *url);
void podBack(void);
void podForward(void);
void podReload(void);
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
func podURLChange(url *C.char) {
	if f := activePod.whistles.OnURLChange; f != nil {
		f(C.GoString(url))
	}
}

//export podTitleChange
func podTitleChange(title *C.char) {
	if f := activePod.whistles.OnTitleChange; f != nil {
		f(C.GoString(title))
	}
}
