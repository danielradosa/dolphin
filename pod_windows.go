package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

var (
	kernel32        							= windows.NewLazySystemDLL("kernel32.dll")
	getModuleHandle 							= kernel32.NewProc("GetModuleHandleW")

	gdi32        									= windows.NewLazySystemDLL("gdi32.dll")
	createFontW  									= gdi32.NewProc("CreateFontW")
	deleteObject 									= gdi32.NewProc("DeleteObject")

	user32                        = windows.NewLazySystemDLL("user32.dll")
	registerClassExW              = user32.NewProc("RegisterClassExW")
	createWindowExW               = user32.NewProc("CreateWindowExW")
	showWindow                    = user32.NewProc("ShowWindow")
	updateWindow                  = user32.NewProc("UpdateWindow")
	moveWindow                    = user32.NewProc("MoveWindow")
	getClientRect                 = user32.NewProc("GetClientRect")
	defWindowProcW                = user32.NewProc("DefWindowProcW")
	getMessageW                   = user32.NewProc("GetMessageW")
	translateMessage              = user32.NewProc("TranslateMessage")
	dispatchMessageW              = user32.NewProc("DispatchMessageW")
	postQuitMessage               = user32.NewProc("PostQuitMessage")
	setWindowTextW                = user32.NewProc("SetWindowTextW")
	getWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	getWindowTextW                = user32.NewProc("GetWindowTextW")
	sendMessageW                  = user32.NewProc("SendMessageW")
	getKeyState                   = user32.NewProc("GetKeyState")
	loadCursorW                   = user32.NewProc("LoadCursorW")
	getDpiForWindow               = user32.NewProc("GetDpiForWindow")
	setProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

const (
	wsOverlappedWindow 	= 0x00CF0000
	wsClipChildren     	= 0x02000000
	wsChild            	= 0x40000000
	wsVisible          	= 0x10000000
	wsExClientEdge     	= 0x00000200
	esAutoHScroll     	= 0x0080

	cwUseDefault 				= 0x80000000
	swShow       				= 5
	colorWindow  				= 5
	idcArrow     				= 32512

	wmDestroy 					= 0x0002
	wmMove    					= 0x0003
	wmSize    					= 0x0005
	wmSetFont 					= 0x0030
	wmKeyDown 					= 0x0100
	wmCommand 					= 0x0111
	emSetSel  					= 0x00B1

	vkReturn  					= 0x0D
	vkControl 					= 0x11

	idBtnBack   				= 101
	idBtnFwd    				= 102
	idBtnReload 				= 103
	idURLEdit  					= 104

	barHeight 					= 32

	onlyTab 						= 1
)

const titleSyncScript = `
(function() {
  if (window !== window.top) return;
  const send = () => window.chrome.webview.postMessage("title:" + document.title);
  window.addEventListener("DOMContentLoaded", () => {
    send();
    const t = document.querySelector("title");
    if (t) new MutationObserver(send).observe(t, { childList: true });
  });
  window.addEventListener("load", send);
})();
`

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winRect struct {
	left, top, right, bottom int32
}

type winPoint struct {
	x, y int32
}

type winMsg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       winPoint
	lPrivate uint32
}

type winPod struct {
	hwnd      uintptr
	btnBack   uintptr
	btnFwd    uintptr
	btnReload uintptr
	urlEdit   uintptr
	font      uintptr
	browser   *edge.Chromium
	opts      PodOptions
	whistles  Whistles
	ready     bool
	closed    bool
}

var activePod *winPod

func NewPod(opts PodOptions, w Whistles) (Pod, error) {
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
		wsOverlappedWindow|wsClipChildren,
		cwUseDefault, cwUseDefault,
		1200, 800,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("create window: %w", err)
	}

	browser := edge.NewChromium()
	browser.DataPath = opts.DataDir
	browser.AdditionalBrowserArgs = []string{
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-domain-reliability",
		"--disable-client-side-phishing-detection",
		"--disable-features=AutofillServerCommunication,OptimizationHints,MediaRouter,msSmartScreenProtection",
		"--no-first-run",
		"--no-default-browser-check",
	}

	p := &winPod{
		hwnd:     hwnd,
		browser:  browser,
		opts:     opts,
		whistles: w,
	}
	p.createToolbar(hInstance)

	p.browser.NavigationCompletedCallback = func(sender *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if p.opts.Cookies == "none" {
			p.clearCookies()
		}
		if p.whistles.OnURLChange != nil {
			if src, err := sender.GetSource(); err == nil {
				p.whistles.OnURLChange(onlyTab, src)
			}
		}
	}
	p.browser.MessageCallback = func(msg string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		if pageTitle, ok := strings.CutPrefix(msg, "title:"); ok && p.whistles.OnTitleChange != nil {
			p.whistles.OnTitleChange(onlyTab, pageTitle)
		}
	}

	activePod = p
	return p, nil
}

func (p *winPod) createToolbar(hInstance uintptr) {
	btnClass, _ := windows.UTF16PtrFromString("BUTTON")
	editClass, _ := windows.UTF16PtrFromString("EDIT")
	fontName, _ := windows.UTF16PtrFromString("Segoe UI")

	p.font, _, _ = createFontW.Call(
		uintptr(-p.dpiScale(15)), 0, 0, 0,
		400, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(fontName)),
	)

	makeBtn := func(label string, id uintptr) uintptr {
		text, _ := windows.UTF16PtrFromString(label)
		h, _, _ := createWindowExW.Call(
			0, uintptr(unsafe.Pointer(btnClass)), uintptr(unsafe.Pointer(text)),
			wsChild|wsVisible,
			0, 0, 0, 0,
			p.hwnd, id, hInstance, 0,
		)
		sendMessageW.Call(h, wmSetFont, p.font, 1)
		return h
	}

	p.btnBack = makeBtn("<", idBtnBack)
	p.btnFwd = makeBtn(">", idBtnFwd)
	p.btnReload = makeBtn("↻", idBtnReload)

	empty, _ := windows.UTF16PtrFromString("")
	p.urlEdit, _, _ = createWindowExW.Call(
		wsExClientEdge, uintptr(unsafe.Pointer(editClass)), uintptr(unsafe.Pointer(empty)),
		wsChild|wsVisible|esAutoHScroll,
		0, 0, 0, 0,
		p.hwnd, idURLEdit, hInstance, 0,
	)
	sendMessageW.Call(p.urlEdit, wmSetFont, p.font, 1)
}

func (p *winPod) dpiScale(px int32) int32 {
	if getDpiForWindow.Find() != nil {
		return px
	}
	dpi, _, _ := getDpiForWindow.Call(p.hwnd)
	if dpi == 0 {
		return px
	}
	return px * int32(dpi) / 96
}

func (p *winPod) layout() {
	var rc winRect
	getClientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&rc)))
	width := rc.right - rc.left

	pad := p.dpiScale(4)
	btnW := p.dpiScale(32)
	btnH := p.dpiScale(28)

	x := pad
	moveWindow.Call(p.btnBack, uintptr(x), uintptr(pad), uintptr(btnW), uintptr(btnH), 1)
	x += btnW + pad
	moveWindow.Call(p.btnFwd, uintptr(x), uintptr(pad), uintptr(btnW), uintptr(btnH), 1)
	x += btnW + pad
	moveWindow.Call(p.btnReload, uintptr(x), uintptr(pad), uintptr(btnW), uintptr(btnH), 1)
	x += btnW + pad

	urlW := width - x - pad
	if urlW < 50 {
		urlW = 50
	}
	moveWindow.Call(p.urlEdit, uintptr(x), uintptr(pad), uintptr(urlW), uintptr(btnH), 1)

	if p.ready {
		p.browser.Resize()
	}
}

func (p *winPod) readURLBar() string {
	n, _, _ := getWindowTextLengthW.Call(p.urlEdit)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	getWindowTextW.Call(p.urlEdit, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}

func (p *winPod) clearCookies() {
	if !p.ready || p.browser == nil {
		return
	}
	cm, err := p.browser.GetCookieManager()
	if err != nil {
		return
	}
	defer cm.Release()
	_ = cm.DeleteAllCookies()
}

func wipeEngineHistory(dataDir string) bool {
	if dataDir == "" {
		return true
	}
	profileDir := filepath.Join(dataDir, "EBWebView", "Default")
	historyFiles := []string{
		"History",
		"History-journal",
		"History-wal",
		"History-shm",
		"Visited Links",
		"Top Sites",
		"Top Sites-journal",
		"Top Sites-wal",
		"Top Sites-shm",
		"Shortcuts",
		"Shortcuts-journal",
		"Shortcuts-wal",
		"Shortcuts-shm",
	}
	allGone := true
	for _, name := range historyFiles {
		err := os.Remove(filepath.Join(profileDir, name))
		if err != nil && !os.IsNotExist(err) {
			allGone = false
		}
	}
	return allGone
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSize:
		if activePod != nil {
			activePod.layout()
		}
		return 0
	case wmMove:
		if activePod != nil && activePod.ready {
			_ = activePod.browser.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmCommand:
		if activePod != nil {
			switch wParam & 0xFFFF {
			case idBtnBack:
				activePod.Back()
			case idBtnFwd:
				activePod.Forward()
			case idBtnReload:
				activePod.Reload()
			}
		}
		return 0
	case wmDestroy:
		if activePod != nil {
			activePod.closed = true
			if activePod.opts.Cookies == "session" || activePod.opts.Cookies == "none" {
				activePod.clearCookies()
			}
			if activePod.browser != nil {
				activePod.browser.ShuttingDown()
			}
			if activePod.font != 0 {
				deleteObject.Call(activePod.font)
			}
		}
		postQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := defWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (p *winPod) NewTab() int              { return onlyTab }
func (p *winPod) SwitchTab(int)            {}
func (p *winPod) CloseTab(int)             {}
func (p *winPod) UpdateTabs([]string, int) {}

func (p *winPod) LoadURL(url string) {
	if !p.ready {
		return
	}
	view, err := p.browser.GetController().GetCoreWebView2()
	if err == nil {
		defer view.Release()
		err = view.Navigate(url)
	}
	if err != nil {
		p.SetTitle("Dolphin — invalid address: " + url)
	}
}

func (p *winPod) Back() {
	if p.ready {
		p.browser.Eval("history.back()")
		p.browser.Focus()
	}
}

func (p *winPod) Forward() {
	if p.ready {
		p.browser.Eval("history.forward()")
		p.browser.Focus()
	}
}

func (p *winPod) Reload() {
	if p.ready {
		p.browser.Eval("location.reload()")
		p.browser.Focus()
	}
}

func (p *winPod) SetURLBar(text string) {
	if p.urlEdit == 0 {
		return
	}
	if ptr, err := windows.UTF16PtrFromString(text); err == nil {
		setWindowTextW.Call(p.urlEdit, uintptr(unsafe.Pointer(ptr)))
	}
}

func (p *winPod) SetTitle(title string) {
	if ptr, err := windows.UTF16PtrFromString(title); err == nil {
		setWindowTextW.Call(p.hwnd, uintptr(unsafe.Pointer(ptr)))
	}
}

func (p *winPod) Run() {
	showWindow.Call(p.hwnd, swShow)
	updateWindow.Call(p.hwnd)
	p.layout()

	if !p.opts.SaveHistory {
		wipeEngineHistory(p.opts.DataDir)
	}

	p.browser.Embed(p.hwnd)
	if p.closed {
		return
	}
	p.ready = true

	_ = p.browser.PutIsGeneralAutofillEnabled(false)
	_ = p.browser.PutIsPasswordAutosaveEnabled(false)
	if p.opts.Cookies == "session" || p.opts.Cookies == "none" {
		p.clearCookies()
	}

	p.browser.Init(titleSyncScript)
	p.browser.SetPadding(edge.Rect{Top: p.dpiScale(barHeight)})
	p.layout()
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

		if msg.hwnd == p.urlEdit && msg.message == wmKeyDown {
			if msg.wParam == vkReturn {
				if p.whistles.OnSubmitURL != nil {
					p.whistles.OnSubmitURL(p.readURLBar())
				}
				p.browser.Focus()
				continue
			}
			if msg.wParam == 'A' {
				ctrl, _, _ := getKeyState.Call(vkControl)
				if int16(ctrl) < 0 {
					sendMessageW.Call(p.urlEdit, emSetSel, 0, ^uintptr(0))
					continue
				}
			}
		}

		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	if !p.opts.SaveHistory {
		deadline := time.Now().Add(time.Second)
		for !wipeEngineHistory(p.opts.DataDir) && time.Now().Before(deadline) {
			time.Sleep(25 * time.Millisecond)
		}
	}
}
