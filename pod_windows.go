package main

import (
	"fmt"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var (
	kernel32											= windows.NewLazySystemDLL("kernel32.dll")
	getModuleHandle								= kernel32.NewProc("GetModuleHandleW")
	user32												= windows.NewLazySystemDLL("user32.dll")	
	registerClassExW              = user32.NewProc("RegisterClassExW")
	createWindowExW               = user32.NewProc("CreateWindowExW")
	showWindow                    = user32.NewProc("ShowWindow")
	updateWindow                  = user32.NewProc("UpdateWindow")
	defWindowProcW                = user32.NewProc("DefWindowProcW")
	getMessageW                   = user32.NewProc("GetMessageW")
	translateMessage              = user32.NewProc("TranslateMessage")
	dispatchMessageW              = user32.NewProc("DispatchMessageW")
	postQuitMessage               = user32.NewProc("PostQuitMessage")
	setWindowTextW                = user32.NewProc("SetWindowTextW")
	loadCursorW                   = user32.NewProc("LoadCursorW")
	setProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

const (
	wsOverlappedWindow 			= 0x00CF0000
	cwUseDefault						= 0x80000000
	swShow									= 5
	colorWindow							= 5
	idcArrow								= 32512
	
	wmDestroy								= 0x0002
	wmMove									= 0x0003
	wmSize									= 0x0005
)

type wndClassExW struct {
	cbSize				uint32
	style 				uint32
	lpfnWndProc		uintptr
	cbClsExtr			int32
	cbWndExtra		int32
	hInstance			uintptr
	hIcon					uintptr
	hCursor				uintptr
	hbrBackground	uintptr
	lpszMenuName	*uint16
	lpszClassName *uint16
	hIconSm				uintptr
}

type winPoint struct {
	x, y int32
}

type winMsg struct {
	hwnd			uintptr
	message		uint32
	wParam		uintptr
	lParam		uintptr
	time 			uint32
	pt 				winPoint
	lPrivate	uint32
}

type winPod struct {
	hwnd			uintptr
	browser		*edge.Chromium
	whistles  Whistles
	ready			bool
	closed		bool
}

var activePod *winPod

func NewPod(w Whistles) (Pod, error) {
	if setProcessDpiAwarenessContext.Find() == nil {
		setProcessDpiAwarenessContext.Call(^uintptr(3))
	}

	hInstance, _, _ := getModuleHandle.Call(0)
	className, err := windows.UTF16PtrFromString("DolphinWindow")
	if err != nil {
		return nil, err
	}
	title, err := windows.UTF16PtrFromString("Dolphin")
	if err != nil {
		return nil, err
	}
	cursor, _, _ := loadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   windows.NewCallback(wndProc),
		hInstance:     hInstance,
		hCursor:       cursor,
		hbrBackground: colorWindow + 1,
		lpszClassName: className,
	}
	if atom, _, err := registerClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return nil, fmt.Errorf("register window class: %w", err)
	}

	hwnd, _, err := createWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsOverlappedWindow,
		cwUseDefault, cwUseDefault,
		1200, 800,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("create window: %w", err)
	}

	p := &winPod{
		hwnd:     hwnd,
		browser:  edge.NewChromium(),
		whistles: w,
	}
	p.browser.NavigationCompletedCallback = func(sender *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if p.whistles.OnURLChange != nil {
			if src, err := sender.GetSource(); err == nil {
				p.whistles.OnURLChange(src)
			}
		}
	}

	activePod = p
	return p, nil
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSize:
		if activePod != nil && activePod.ready {
			activePod.browser.Resize()
		}
		return 0
	case wmMove:
		if activePod != nil && activePod.ready {
			_ = activePod.browser.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmDestroy:
		if activePod != nil {
			activePod.closed = true
			if activePod.browser != nil {
				activePod.browser.ShuttingDown()
			}
		}
		postQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := defWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (p *winPod) LoadURL(url string) {
	if p.ready {
		p.browser.Navigate(url)
	}
}

func (p *winPod) Back() {
	if p.ready {
		p.browser.Eval("history.back()")
	}
}

func (p *winPod) Forward() {
	if p.ready {
		p.browser.Eval("history.forward()")
	}
}

func (p *winPod) Reload() {
	if p.ready {
		p.browser.Eval("location.reload()")
	}
}

func (p *winPod) SetURLBar(text string) {
	// will set up next
}

func (p *winPod) SetTitle(title string) {
	if ptr, err := windows.UTF16PtrFromString(title); err == nil {
		setWindowTextW.Call(p.hwnd, uintptr(unsafe.Pointer(ptr)))
	}
}

func (p *winPod) Run() {
	showWindow.Call(p.hwnd, swShow)
	updateWindow.Call(p.hwnd)

	p.browser.Embed(p.hwnd)
	if p.closed {
		return
	}
	p.ready = true
	p.browser.Resize()
	_ = p.browser.Show()

	if p.whistles.OnReady != nil {
		p.whistles.OnReady()
	}

	var msg winMsg
	for {
		r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
