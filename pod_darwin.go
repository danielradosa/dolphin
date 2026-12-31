package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#include <stdbool.h>
#include <stdlib.h>

void podCreate(const char *cookies, bool saveHistory);
void podRun(void);
bool podLoadURL(const char *url);
void podBack(void);
void podForward(void);
void podReload(void);
void podSetURLBar(const char *text);
void podSetTitle(const char *title);
*/
import "C"

import "unsafe"

type macPod struct {
	whistles Whistles
}

var activePod *macPod

func NewPod(opts PodOptions, w Whistles) (Pod, error) {
	activePod = &macPod{whistles: w}
	withCString(opts.Cookies, func(cookies *C.char) {
		C.podCreate(cookies, C.bool(opts.SaveHistory))
	})
	return activePod, nil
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
