package engine

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"dolphin/internal/addr"
	"dolphin/internal/blocker"
	"dolphin/internal/config"
)

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	getModuleHandle = kernel32.NewProc("GetModuleHandleW")

	gdi32        = windows.NewLazySystemDLL("gdi32.dll")
	createFontW  = gdi32.NewProc("CreateFontW")
	deleteObject = gdi32.NewProc("DeleteObject")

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
	getAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	getForegroundWindow           = user32.NewProc("GetForegroundWindow")
	getLastInputInfo              = user32.NewProc("GetLastInputInfo")
	setTimer                      = user32.NewProc("SetTimer")
	setFocus                      = user32.NewProc("SetFocus")
	postMessageW                  = user32.NewProc("PostMessageW")
	destroyWindow                 = user32.NewProc("DestroyWindow")
	loadCursorW                   = user32.NewProc("LoadCursorW")
	loadImageW                    = user32.NewProc("LoadImageW")
	getSystemMetrics              = user32.NewProc("GetSystemMetrics")
	getWindowPlacement            = user32.NewProc("GetWindowPlacement")
	setWindowPlacement            = user32.NewProc("SetWindowPlacement")
	getDpiForWindow               = user32.NewProc("GetDpiForWindow")
	setProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsClipChildren     = 0x02000000
	wsChild            = 0x40000000
	esAutoHScroll      = 0x0080

	cwUseDefault       = 0x80000000
	swHide             = 0
	swShow             = 5
	swMaximize         = 3
	restoreToMaximized = 2
	idcArrow           = 32512
	iconResource       = 1
	imageIcon          = 1
	sharedImage        = 0x8000
	iconWidth          = 11
	smallIconWidth     = 49

	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmSetFocus      = 0x0007
	wmPaint         = 0x000F
	wmEraseBkgnd    = 0x0014
	wmSettingChange = 0x001A
	wmSetFont       = 0x0030
	wmTimer         = 0x0113
	wmCtlColorEdit  = 0x0133
	wmLButtonUp     = 0x0202
	wmKeyDown       = 0x0100
	wmCommand       = 0x0111
	wmRunQueue      = 0x8000
	emSetSel        = 0x00B1
	allText         = ^uintptr(0)
	enKillFocus     = 0x0200
	enChange        = 0x0300

	vkEscape  = 0x1B
	vkNumpad1 = 0x61
	vkNumpad9 = 0x69
	vkTab     = 0x09
	vkUp      = 0x26
	vkDown    = 0x28
	vkShift   = 0x10
	vkMenu    = 0x12
	keyRepeat = 1 << 30

	vkReturn  = 0x0D
	vkControl = 0x11

	idURLEdit = 104

	statusTimer    = 1
	statusInterval = 200
	modeChecks     = 3
	messageTime    = 8 * time.Second
	crashLoopTime  = 10 * time.Second
	maxUpgrades    = 5
	normalDPI      = 96
)

const (
	PagePrefix     = "https://dolphin.invalid/"
	ChecksRequests = true
)

var downloadProblems = map[int32]string{
	1:  "The file could not be saved.",
	2:  "Windows does not let Dolphin save there.",
	3:  "The disk is full.",
	4:  "The file name is too long.",
	5:  "The file is too large for this disk.",
	6:  "Windows found something harmful in it.",
	8:  "A setting of this computer blocked it.",
	9:  "The security check failed.",
	10: "The file was cut short.",
	11: "The file arrived damaged.",
}

const lostDownload = "The connection was lost or the site refused it."

var browserArgs = []string{
	"--disable-background-networking",
	"--disable-component-update",
	"--disable-sync",
	"--disable-domain-reliability",
	"--disable-client-side-phishing-detection",
	"--disable-features=AutofillServerCommunication,OptimizationHints,MediaRouter,msSmartScreenProtection",
	"--no-first-run",
	"--no-default-browser-check",
}

type lastInput struct {
	size uint32
	time uint32
}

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

type windowPlacement struct {
	length, flags, showCmd uint32
	minPosition            [2]int32
	maxPosition            [2]int32
	normal                 winRect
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
	firstShow   uintptr
	hwnd        uintptr
	urlEdit     uintptr
	smallFont   uintptr
	modeFont    uintptr
	addressFont uintptr
	pageBrush   uintptr
	colors      palette
	opts        PodOptions
	shortcuts   map[keyPress]string
	whistles    Whistles
	environment *edge.ICoreWebView2Environment
	tabs        map[int]*winTab
	closedTabs  []*winTab
	downloads   map[int]*winDownload
	active      *winTab
	first       *winTab
	lastTab     int
	labels      []TabLabel
	picked      int
	stripShown  bool
	mode        string
	side        string
	zoom        int
	address     string
	editing     bool
	settingText bool
	suggestions []Suggestion
	suggested   int

	message        string
	messageIsError bool
	messageAt      time.Time

	inputTime  uint32
	checksLeft int

	queueLock   sync.Mutex
	queue       []func()
	ready       bool
	oldHandlers []*comHandler
	closed      bool
}

type winDownload struct {
	operation *comObject
	changed   *comHandler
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
		hIcon:         loadIcon(hInstance, iconWidth),
		hIconSm:       loadIcon(hInstance, smallIconWidth),
		hCursor:       cursor,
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

	p := &winPod{
		firstShow: swShow,
		hwnd:      hwnd,
		opts:      opts,
		shortcuts: shortcutKeys(opts.Shortcuts),
		whistles:  w,
		tabs:      make(map[int]*winTab),
		downloads: make(map[int]*winDownload),
	}
	p.createURLEdit(hInstance)
	p.restoreWindow()
	activePod = p
	p.applyTheme()
	return p, nil
}

func (p *winPod) windowState() string {
	place := windowPlacement{}
	place.length = uint32(unsafe.Sizeof(place))
	if ok, _, _ := getWindowPlacement.Call(p.hwnd, uintptr(unsafe.Pointer(&place))); ok == 0 {
		return p.opts.WindowState
	}
	maximized := 0
	if place.showCmd == swMaximize || place.flags&restoreToMaximized != 0 {
		maximized = 1
	}
	area := place.normal
	return fmt.Sprintf("%d %d %d %d %d", area.left, area.top, area.right, area.bottom, maximized)
}

func (p *winPod) restoreWindow() {
	place := windowPlacement{showCmd: swHide}
	place.length = uint32(unsafe.Sizeof(place))
	area, maximized := &place.normal, 0
	count, _ := fmt.Sscanf(p.opts.WindowState, "%d %d %d %d %d", &area.left, &area.top, &area.right, &area.bottom, &maximized)
	if count != 5 || area.right <= area.left || area.bottom <= area.top {
		return
	}
	setWindowPlacement.Call(p.hwnd, uintptr(unsafe.Pointer(&place)))
	if maximized != 0 {
		p.firstShow = swMaximize
	}
}

func loadIcon(hInstance, metric uintptr) uintptr {
	size, _, _ := getSystemMetrics.Call(metric)
	icon, _, _ := loadImageW.Call(hInstance, iconResource, imageIcon, size, size, sharedImage)
	return icon
}

func (p *winPod) createURLEdit(hInstance uintptr) {
	class, _ := windows.UTF16PtrFromString("EDIT")
	p.urlEdit, _, _ = createWindowExW.Call(
		0, uintptr(unsafe.Pointer(class)), 0,
		wsChild|esAutoHScroll,
		0, 0, 0, 0,
		p.hwnd, idURLEdit, hInstance, 0,
	)
	p.makeFonts()
}

func (p *winPod) makeFonts() {
	old := []uintptr{p.smallFont, p.modeFont, p.addressFont}
	p.smallFont = p.createFont(12, regularWeight)
	p.modeFont = p.createFont(12, mediumWeight)
	p.addressFont = p.createFont(13, regularWeight)
	sendMessageW.Call(p.urlEdit, wmSetFont, p.addressFont, 1)
	for _, font := range old {
		if font != 0 {
			deleteObject.Call(font)
		}
	}
}

func (p *winPod) Apply(opts PodOptions) {
	old := p.opts
	p.opts = opts
	p.shortcuts = shortcutKeys(opts.Shortcuts)
	restyled := !opts.Look.Equal(old.Look)
	if restyled {
		p.makeFonts()
		p.applyTheme()
		p.layout()
	}
	for _, t := range p.tabs {
		if !t.ready {
			continue
		}
		if restyled && strings.HasPrefix(t.url, opts.Pages) {
			t.run(opts.LookChange, nil)
		}
		if script := p.scriptFor(t); script != t.script {
			t.removeScript()
			t.addScript(script, func() {})
		}
	}
}

func (p *winPod) sendFrom(t *winTab) string {
	return fmt.Sprintf("(open => action => { open(%q + action); })(window.open.bind(window)), () => {}, %s, () => {}", t.keyPrefix, exposeMode)
}

func (p *winPod) scriptFor(t *winTab) string {
	return p.opts.KeyScript(p.sendFrom(t)) + p.opts.PageScript
}

func (p *winPod) dpiScale(px int32) int32 {
	dpi := uintptr(normalDPI)
	if getDpiForWindow.Find() == nil {
		if found, _, _ := getDpiForWindow.Call(p.hwnd); found != 0 {
			dpi = found
		}
	}
	return px * int32(dpi) * int32(p.opts.Look.Size) / (normalDPI * config.NormalSize)
}

func (p *winPod) layout() {
	_, page, line := p.areas()
	if page.right == 0 {
		return
	}
	_, address, _ := p.lineParts(line)
	inset := p.addressInset()
	height := p.dpiScale(18)
	top := line.top + (line.bottom-line.top-height)/2
	width := max(1, address.right-address.left-2*inset)
	moveWindow.Call(p.urlEdit, uintptr(address.left+inset), uintptr(top), uintptr(width), uintptr(height), 1)

	if p.active != nil && p.active.ready {
		_ = p.active.browser.GetController().PutBounds(edge.Rect{Top: page.top, Right: page.right, Bottom: page.bottom})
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
			activePod.repaint()
		}
		return 0
	case wmActivate:
		if activePod != nil && activePod.ready && wParam&0xFFFF != 0 {
			activePod.later(activePod.whistles.OnFocus)
		}
	case wmMove:
		if activePod != nil && activePod.active != nil && activePod.active.ready {
			_ = activePod.active.browser.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmPaint:
		if activePod != nil {
			activePod.paint()
			return 0
		}
	case wmEraseBkgnd:
		return 1
	case wmSettingChange:
		if activePod != nil {
			activePod.applyTheme()
		}
		return 0
	case wmCtlColorEdit:
		if activePod != nil {
			setTextColor.Call(wParam, uintptr(activePod.colors.ink))
			setBkColor.Call(wParam, uintptr(activePod.colors.page))
			return activePod.pageBrush
		}
	case wmSetFocus:
		if activePod != nil && activePod.ready {
			activePod.takeFocus()
		}
		return 0
	case wmLButtonUp:
		if activePod != nil {
			activePod.click(int32(int16(lParam&0xFFFF)), int32(int16(lParam>>16&0xFFFF)))
		}
		return 0
	case wmTimer:
		if activePod != nil {
			activePod.tick()
		}
		return 0
	case wmRunQueue:
		if activePod != nil {
			activePod.runQueue()
		}
		return 0
	case wmCommand:
		if activePod != nil && wParam&0xFFFF == idURLEdit {
			switch wParam >> 16 & 0xFFFF {
			case enKillFocus:
				activePod.leftURLEdit()
			case enChange:
				activePod.typed()
			}
		}
		return 0
	case wmDestroy:
		if activePod != nil {
			activePod.whistles.OnQuit(activePod.windowState())
			activePod.closed = true
			if activePod.active != nil && activePod.opts.Cookies != "persistent" {
				activePod.active.clearCookies()
			}
			for _, tab := range activePod.tabs {
				tab.browser.ShuttingDown()
			}
			for _, object := range []uintptr{
				activePod.smallFont, activePod.modeFont, activePod.addressFont, activePod.pageBrush,
			} {
				deleteObject.Call(object)
			}
		}
		postQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := defWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func (p *winPod) later(f func()) {
	p.queueLock.Lock()
	p.queue = append(p.queue, f)
	p.queueLock.Unlock()
	postMessageW.Call(p.hwnd, wmRunQueue, 0, 0)
}

func (p *winPod) Later(f func()) { p.later(f) }

func (p *winPod) SetBlockList(list blocker.BlockList, done func(ok bool)) {
	p.opts.BlockList = list
	for _, t := range p.tabs {
		if t.ready {
			p.startBlocking(t)
		}
	}
	done(true)
}

func (p *winPod) startBlocking(t *winTab) {
	if p.opts.BlockList.ID != "" && p.opts.ShouldBlock != nil && !t.blocking {
		t.blockRequests(p.environment, p.opts.ShouldBlock)
	}
}

func (p *winPod) runQueue() {
	p.queueLock.Lock()
	queue := p.queue
	p.queue = nil
	p.queueLock.Unlock()
	for _, f := range queue {
		if p.closed {
			return
		}
		f()
	}
}

func (p *winPod) addTab() *winTab {
	p.lastTab++
	t := &winTab{id: p.lastTab, zoom: config.NormalZoom}
	t.keyPrefix = PagePrefix + strings.ToLower(rand.Text()) + "/"
	p.newBrowser(t)
	p.tabs[t.id] = t
	return t
}

func (p *winPod) newBrowser(t *winTab) {
	t.browser = edge.NewChromium()
	t.browser.DataPath = p.opts.DataDir
	t.browser.AdditionalBrowserArgs = browserArgs
	t.browser.AcceleratorKeyCallback = func(key uint) bool { return p.shortcut(uintptr(key), true) }
	t.browser.NavigationCompletedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if p.opts.Cookies == "none" {
			t.clearCookies()
		}
		p.whistles.OnLoadingChange(t.id, false)
		p.reportURL(t)
	}
	t.browser.ProcessFailedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
		if kind, err := args.GetProcessFailedKind(); err == nil && kind == edge.COREWEBVIEW2_PROCESS_FAILED_KIND_BROWSER_PROCESS_EXITED {
			p.engineDied(t)
		}
	}
}

func (p *winPod) engineDied(t *winTab) {
	t.ready, t.blocking, t.popup = false, false, nil
	t.waiting, t.url = t.url, ""
	if time.Since(t.diedAt) < crashLoopTime {
		t.waiting = ""
	}
	t.diedAt = time.Now()
	p.whistles.OnLoadingChange(t.id, false)
	p.later(func() {
		if p.tabs[t.id] != t {
			return
		}
		t.view = nil
		p.newBrowser(t)
		p.createController(t)
		if t == p.active {
			p.ShowMessage("The web engine stopped, so your tabs were reopened", true)
		}
	})
}

func (p *winPod) createTab(from *popup) *winTab {
	t := p.addTab()
	t.popup = from
	p.createController(t)
	return t
}

func (p *winPod) createController(t *winTab) {
	from := t.popup
	created := t.newHandler(func(result uintptr, controller *comObject) {
		if int32(result) < 0 || p.closed || p.tabs[t.id] != t {
			if controller != nil {
				closeController(controller)
			}
			if from != nil {
				from.finish()
			}
			p.later(func() { p.whistles.OnTabClosed(t.id) })
			return
		}
		t.browser.CreateCoreWebView2ControllerCompleted(result, (*edge.ICoreWebView2Controller)(unsafe.Pointer(controller)))
		p.setUp(t)
	})
	environment := (*comObject)(unsafe.Pointer(p.environment))
	result, _, _ := environment.vtbl[envCreateController].Call(
		uintptr(unsafe.Pointer(environment)),
		p.hwnd,
		uintptr(unsafe.Pointer(created)),
	)
	if int32(result) < 0 {
		p.later(func() { created.invoke(result, nil) })
	}
}

func (p *winPod) setUp(t *winTab) {
	view, err := t.browser.GetController().GetCoreWebView2()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dolphin: tab error:", err)
		return
	}
	t.view = view

	if settings, err := t.browser.GetSettings(); err == nil {
		_ = settings.PutIsWebMessageEnabled(false)
		if autofill := settings.GetICoreWebView2Settings4(); autofill != nil {
			_ = autofill.PutIsGeneralAutofillEnabled(false)
			_ = autofill.PutIsPasswordAutosaveEnabled(false)
		}
	}

	t.on(viewAddNavigationStarting, func(args *comObject) { p.keepHTTPS(t, args) })
	t.on(viewAddContentLoading, func(*comObject) {
		p.setMode(t, "keys")
		p.checksLeft = modeChecks
		if addr.IsWeb(t.url) {
			t.upgrades = 0
		}
	})
	t.on(viewAddSourceChanged, func(*comObject) { p.reportURL(t) })
	t.onDownload(p.startDownload)
	t.on(viewAddNewWindowRequested, func(args *comObject) { p.openPopup(t, args) })
	t.on(viewAddDocumentTitleChanged, func(*comObject) {
		if p.whistles.OnTitleChange != nil {
			p.whistles.OnTitleChange(t.id, t.title())
		}
	})
	t.on(viewAddWindowCloseRequested, func(*comObject) {
		p.later(func() { p.whistles.OnTabClosed(t.id) })
	})

	t.addScript(p.scriptFor(t), func() {
		if t.view == view {
			p.finishSetUp(t)
		}
	})
}

func (p *winPod) finishSetUp(t *winTab) {
	if p.closed || p.tabs[t.id] != t {
		if t.popup != nil {
			t.popup.finish()
		}
		return
	}
	t.ready = true

	if t.popup != nil {
		t.popup.setView(t.view)
	}
	t.servePages(p.environment, p.opts.Pages, p.opts.Page)
	p.startBlocking(t)
	t.applyZoom()
	t.onZoom(func(percent int) {
		p.later(func() {
			t.zoom = percent
			p.whistles.OnZoomChange(t.id, percent)
		})
	})
	if t.popup != nil {
		t.popup.finish()
	}
	if t.waiting != "" {
		p.navigate(t, t.waiting)
	}
	if t == p.active {
		p.show(t)
	} else {
		_ = t.browser.Hide()
	}
}

func (p *winPod) openPopup(from *winTab, args *comObject) {
	self := uintptr(unsafe.Pointer(args))
	args.vtbl[newWindowPutHandled].Call(self, 1)

	var userInitiated int32
	args.vtbl[newWindowIsUserInitiated].Call(self, uintptr(unsafe.Pointer(&userInitiated)))
	if userInitiated == 0 {
		return
	}
	url := args.text(newWindowGetURL)
	if p.takeCommand(url) {
		return
	}
	if action, ok := strings.CutPrefix(url, from.keyPrefix); ok {
		p.later(func() {
			if from == p.active && slices.Contains(config.Actions, action) {
				p.whistles.OnAction(action)
			}
		})
		return
	}

	var deferral *comObject
	args.vtbl[newWindowGetDeferral].Call(self, uintptr(unsafe.Pointer(&deferral)))
	if deferral == nil {
		return
	}
	args.addRef()

	control, _, _ := getAsyncKeyState.Call(vkControl)
	inBackground := int16(control) < 0
	t := p.createTab(&popup{args: args, deferral: deferral})
	p.later(func() { p.whistles.OnTabOpened(t.id, inBackground) })
}

func (p *winPod) keepHTTPS(t *winTab, args *comObject) {
	url := args.text(navigationGetURL)
	if p.takeCommand(url) {
		args.vtbl[navigationPutCancel].Call(uintptr(unsafe.Pointer(args)), 1)
		return
	}
	t.opening = addr.WithoutFragment(url)
	if !p.needsUpgrade(url) {
		p.whistles.OnLoadingChange(t.id, true)
		return
	}
	args.vtbl[navigationPutCancel].Call(uintptr(unsafe.Pointer(args)), 1)

	t.upgrades++
	if t.upgrades > maxUpgrades {
		t.upgrades = 0
		if t != p.active {
			return
		}
		p.ShowMessage("This site only works over http. To allow it, add this to your config: allow_http "+addr.WithoutPort(addr.HostOf(url)), true)
		return
	}
	target, err := json.Marshal(toHTTPS(url))
	if err != nil {
		return
	}
	p.later(func() {
		if t.ready {
			_ = t.view.NavigateToString("<script>location.replace(" + string(target) + ")</script>")
		}
	})
}

func (p *winPod) takeCommand(url string) bool {
	command, ok := addr.CommandIn(url, p.opts.Pages)
	if ok {
		p.later(func() { p.whistles.OnCommand(command) })
	}
	return ok
}

func (p *winPod) startDownload(args *comObject) {
	operation := args.object(startingGetDownload)
	if operation == nil {
		return
	}
	self := uintptr(unsafe.Pointer(args))
	args.vtbl[startingPutHandled].Call(self, 1)
	url := operation.text(downloadGetURL)
	if p.needsUpgrade(url) {
		args.vtbl[startingPutCancel].Call(self, 1)
		operation.release()
		p.ShowMessage("Not downloaded, because the site only offers this file over http", true)
		return
	}
	given := args.text(startingGetPath)
	id, path := p.whistles.OnDownload(url, filepath.Base(given), filepath.Dir(given))
	if path != given {
		if wanted, err := windows.UTF16PtrFromString(path); err == nil {
			args.vtbl[startingPutPath].Call(self, uintptr(unsafe.Pointer(wanted)))
		}
	}

	download := &winDownload{operation: operation}
	download.changed = &comHandler{vtbl: &comHandlerVtbl, invoke: func(uintptr, *comObject) { p.checkDownload(id) }}
	p.downloads[id] = download
	operation.on(downloadAddStateChanged, download.changed)
}

func (p *winPod) checkDownload(id int) {
	download := p.downloads[id]
	if download == nil || p.closed {
		return
	}
	size := download.operation.number(downloadGetBytes)
	problem := ""
	switch int32(download.operation.number(downloadGetState)) {
	case downloadCompleted:
	case downloadInterrupted:
		problem = downloadProblems[int32(download.operation.number(downloadGetProblem))]
		if problem == "" {
			problem = lostDownload
		}
	default:
		return
	}
	p.later(func() {
		p.forgetDownload(id)
		p.whistles.OnDownloadEnd(id, size, problem)
	})
}

func (p *winPod) forgetDownload(id int) {
	if download := p.downloads[id]; download != nil {
		delete(p.downloads, id)
		p.oldHandlers = append(p.oldHandlers, download.changed)
		download.operation.release()
	}
}

func (p *winPod) DownloadProgress(id int) (int64, int64) {
	download := p.downloads[id]
	if download == nil {
		return 0, 0
	}
	return download.operation.number(downloadGetBytes), download.operation.number(downloadGetTotalBytes)
}

func (p *winPod) StopDownload(id int) {
	if download := p.downloads[id]; download != nil {
		download.operation.vtbl[downloadCancel].Call(uintptr(unsafe.Pointer(download.operation)))
		p.forgetDownload(id)
	}
}

func (p *winPod) OpenFile(path string) {
	p.launch(path, "")
}

func (p *winPod) ShowFile(path string) {
	folder, err := windows.GetWindowsDirectory()
	if err != nil {
		p.ShowMessage("Windows could not open it", true)
		return
	}
	p.launch(filepath.Join(folder, "explorer.exe"), `/select,"`+path+`"`)
}

func (p *winPod) launch(program, arguments string) {
	file, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return
	}
	var words *uint16
	if arguments != "" {
		if words, err = windows.UTF16PtrFromString(arguments); err != nil {
			return
		}
	}
	if err := windows.ShellExecute(windows.Handle(p.hwnd), nil, file, words, nil, windows.SW_SHOWNORMAL); err != nil {
		p.ShowMessage("Windows could not open it", true)
	}
}

func (p *winPod) needsUpgrade(url string) bool {
	return strings.HasPrefix(strings.ToLower(url), "http://") && p.opts.RequiresHTTPS != nil && p.opts.RequiresHTTPS(url)
}

func toHTTPS(url string) string {
	host, rest := url[len("http://"):], ""
	if end := strings.IndexAny(host, "/?#"); end >= 0 {
		host, rest = host[:end], host[end:]
	}
	return "https://" + strings.TrimSuffix(host, ":80") + rest
}

func (p *winPod) reportURL(t *winTab) {
	if !t.ready {
		return
	}
	url, err := t.view.GetSource()
	if err != nil {
		return
	}
	t.url = url
	if p.whistles.OnURLChange != nil {
		p.whistles.OnURLChange(t.id, url)
	}
}

func (p *winPod) shortcut(key uintptr, inPage bool) bool {
	if !p.ready || keyDown(vkMenu) {
		return false
	}
	pressed := keyPress{key: key, control: keyDown(vkControl), shift: keyDown(vkShift)}
	name := p.shortcuts[pressed]
	if name == "" && pressed.control && !pressed.shift {
		switch {
		case key >= '1' && key <= '9':
			name = fmt.Sprintf("tab_%d", key-'0')
		case key >= vkNumpad1 && key <= vkNumpad9:
			name = fmt.Sprintf("tab_%d", key-vkNumpad1+1)
		}
	}
	if name == "" || inPage && name == doneByEdge[pressed] {
		return false
	}
	p.later(func() { p.whistles.OnAction(name) })
	return true
}

func keyDown(key uintptr) bool {
	state, _, _ := getKeyState.Call(key)
	return int16(state) < 0
}

func (p *winPod) NewTab() int {
	if t := p.first; t != nil {
		p.first = nil
		return t.id
	}
	return p.createTab(nil).id
}

func (p *winPod) SwitchTab(tab int) {
	next := p.tabs[tab]
	if next == nil || next == p.active {
		return
	}
	previous := p.active
	p.active = next
	p.stopEditing()
	p.clearMessage()
	p.show(next)
	if previous != nil && previous.ready {
		_ = previous.browser.Hide()
	}
}

func (p *winPod) show(t *winTab) {
	if t.ready {
		p.layout()
		_ = t.browser.Show()
	}
	if p.editing {
		return
	}
	if p.opts.isBlank(t.url) && p.opts.isBlank(t.waiting) && t.popup == nil {
		p.edit("", true)
		return
	}
	p.focusPage()
}

func (p *winPod) focusPage() {
	if p.active != nil && p.active.ready {
		_ = p.active.browser.GetController().MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
	}
}

func (p *winPod) CloseTab(tab int) {
	t := p.tabs[tab]
	if t == nil {
		return
	}
	if len(p.tabs) == 1 {
		destroyWindow.Call(p.hwnd)
		return
	}
	delete(p.tabs, tab)
	p.closedTabs = append(p.closedTabs, t)
	t.close()
}

func (p *winPod) UpdateTabs(labels []TabLabel, active int) {
	p.labels = labels
	p.picked = active
	if shown := len(labels) > 1; shown != p.stripShown {
		p.stripShown = shown
		p.layout()
	}
	p.repaint()
}

func (p *winPod) SetZoom(tab, percent int) {
	t := p.tabs[tab]
	if t == nil {
		return
	}
	t.zoom = percent
	if t.ready {
		t.applyZoom()
	}
}

func (p *winPod) SetStatus(mode, side string, zoom int) {
	if mode != p.mode || side != p.side || zoom != p.zoom {
		moved := (mode == "") != (p.mode == "")
		p.mode, p.side, p.zoom = mode, side, zoom
		if moved {
			p.layout()
		}
		p.repaintLine()
	}
}

func (p *winPod) ShowMessage(text string, isError bool) {
	p.message, p.messageIsError, p.messageAt = text, isError, time.Now()
	p.repaintLine()
}

func (p *winPod) clearMessage() {
	if p.message != "" {
		p.message = ""
		p.repaintLine()
	}
}

func (p *winPod) setMode(t *winTab, mode string) {
	if mode == t.mode || !slices.Contains([]string{"keys", "typing", "hints"}, mode) {
		return
	}
	t.mode = mode
	p.whistles.OnModeChange(t.id, mode)
}

func (p *winPod) tick() {
	if p.message != "" && time.Since(p.messageAt) > messageTime {
		p.clearMessage()
	}
	foreground, _, _ := getForegroundWindow.Call()
	if foreground != p.hwnd || p.active == nil || !p.active.ready {
		return
	}
	input := lastInput{}
	input.size = uint32(unsafe.Sizeof(input))
	getLastInputInfo.Call(uintptr(unsafe.Pointer(&input)))
	if input.time != p.inputTime {
		p.inputTime = input.time
		p.checksLeft = modeChecks
	}
	if p.checksLeft > 0 {
		p.checksLeft--
		t := p.active
		t.readMode(func(mode string) { p.setMode(t, mode) })
	}
}

func (p *winPod) click(x, y int32) {
	if !p.ready {
		return
	}
	p.clearMessage()
	strip, _, line := p.areas()
	for i, suggestion := range p.suggestions {
		if p.suggestionArea(line, i).contains(x, y) {
			p.submit(suggestion.Address)
			return
		}
	}
	if strip.contains(x, y) {
		p.clickTabs(x, strip)
		return
	}
	for i, part := range p.zoomParts(line) {
		if part.contains(x, y) {
			p.later(func() { p.whistles.OnAction(zoomActions[i]) })
			return
		}
	}
	if _, address, _ := p.lineParts(line); address.contains(x, y) && !p.editing {
		p.FocusURLBar("")
	}
}

func (p *winPod) clickTabs(x int32, strip winRect) {
	width := p.tabWidth(strip)
	index := int(x / width)
	if index >= len(p.labels) {
		if x < int32(len(p.labels))*width+p.dpiScale(plusWidth) {
			p.later(func() { p.whistles.OnAction("new_tab") })
		}
		return
	}
	id := p.labels[index].ID
	if x >= int32(index+1)*width-p.dpiScale(closeWidth) {
		p.later(func() { p.whistles.OnTabClosed(id) })
		return
	}
	p.later(func() { p.whistles.OnTabPicked(id) })
}

func (p *winPod) LoadURL(url string) {
	t := p.active
	if t == nil {
		return
	}
	t.upgrades = 0
	if p.needsUpgrade(url) {
		url = toHTTPS(url)
	}
	if !p.opts.isBlank(url) {
		p.stopEditing()
		p.focusPage()
	}
	if !t.ready {
		t.waiting = url
		return
	}
	p.navigate(t, url)
}

func (p *winPod) navigate(t *winTab, url string) {
	if t.view.Navigate(url) != nil {
		_ = t.view.Navigate(p.opts.Pages + addr.BadPath)
	}
}

func (p *winPod) Back() {
	p.eval("history.back()")
}

func (p *winPod) Forward() {
	p.eval("history.forward()")
}

func (p *winPod) Reload() {
	p.eval("location.reload()")
}

func (p *winPod) Find(text string) {
	if words, err := json.Marshal(text); err == nil {
		p.eval("window.find(" + string(words) + ", false, false, true)")
	}
}

func (p *winPod) FocusURLBar(start string) {
	if start == "" {
		p.edit(p.address, true)
		return
	}
	p.edit(start, false)
}

func (p *winPod) edit(text string, selectAll bool) {
	p.message = ""
	p.editing = true
	if ptr, err := windows.UTF16PtrFromString(text); err == nil {
		p.settingText = true
		setWindowTextW.Call(p.urlEdit, uintptr(unsafe.Pointer(ptr)))
		p.settingText = false
	}
	p.layout()
	showWindow.Call(p.urlEdit, swShow)
	setFocus.Call(p.urlEdit)
	if selectAll {
		sendMessageW.Call(p.urlEdit, emSetSel, 0, allText)
	} else {
		end := uintptr(len(text))
		sendMessageW.Call(p.urlEdit, emSetSel, end, end)
	}
	p.repaintLine()
}

func (p *winPod) stopEditing() {
	if !p.editing {
		return
	}
	p.editing = false
	p.ShowSuggestions(nil)
	showWindow.Call(p.urlEdit, swHide)
	p.repaintLine()
}

func (p *winPod) leftURLEdit() {
	if foreground, _, _ := getForegroundWindow.Call(); foreground == p.hwnd {
		p.stopEditing()
	}
}

func (p *winPod) typed() {
	if p.editing && !p.settingText && p.ready {
		p.whistles.OnTyping(p.readURLBar())
	}
}

func (p *winPod) ShowSuggestions(suggestions []Suggestion) {
	if !p.editing {
		suggestions = nil
	}
	resized := len(suggestions) != len(p.suggestions)
	p.suggestions, p.suggested = suggestions, -1
	if resized {
		p.layout()
	}
	p.repaint()
}

func (p *winPod) pickSuggestion(step int) bool {
	count := len(p.suggestions)
	if count == 0 {
		return false
	}
	p.suggested = (p.suggested+1+step+count+1)%(count+1) - 1
	p.repaint()
	return true
}

func (p *winPod) pickWith(key uintptr) bool {
	switch {
	case key == vkUp, key == vkTab && !keyDown(vkShift):
		return p.pickSuggestion(1)
	case key == vkDown, key == vkTab:
		return p.pickSuggestion(-1)
	}
	return false
}

func (p *winPod) submit(text string) {
	p.address = text
	p.stopEditing()
	p.whistles.OnSubmitURL(text)
	p.takeFocus()
}

func (p *winPod) takeFocus() {
	if p.editing {
		setFocus.Call(p.urlEdit)
		return
	}
	p.focusPage()
}

func (p *winPod) eval(script string) {
	if p.active != nil && p.active.ready {
		p.active.run(script, nil)
		p.focusPage()
	}
}

func (p *winPod) SetURLBar(text string) {
	if text != p.address {
		p.address = text
		p.message = ""
		p.repaintLine()
	}
}

func (p *winPod) SetTitle(title string) {
	if ptr, err := windows.UTF16PtrFromString(title); err == nil {
		setWindowTextW.Call(p.hwnd, uintptr(unsafe.Pointer(ptr)))
	}
}

func (p *winPod) Run() {
	showWindow.Call(p.hwnd, p.firstShow)
	updateWindow.Call(p.hwnd)
	p.layout()

	if !p.opts.SaveHistory {
		wipeEngineHistory(p.opts.DataDir)
	}

	first := p.addTab()
	first.browser.Embed(p.hwnd)
	if p.closed {
		return
	}
	p.environment = first.browser.Environment()
	p.setUp(first)
	if p.opts.Cookies != "persistent" {
		first.clearCookies()
	}
	p.first = first
	p.ready = true
	setTimer.Call(p.hwnd, statusTimer, statusInterval, 0)

	if p.whistles.OnReady != nil {
		p.whistles.OnReady()
	}

	var msg winMsg
	for {
		r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}

		if msg.message == wmKeyDown {
			p.clearMessage()
		}
		if msg.message == wmKeyDown && msg.lParam&keyRepeat == 0 && p.shortcut(msg.wParam, false) {
			continue
		}
		if msg.hwnd == p.urlEdit && msg.message == wmKeyDown {
			if msg.wParam == vkReturn {
				if p.suggested >= 0 && p.suggested < len(p.suggestions) {
					p.submit(p.suggestions[p.suggested].Address)
				} else {
					p.submit(p.readURLBar())
				}
				continue
			}
			if !keyDown(vkControl) && p.pickWith(msg.wParam) {
				continue
			}
			if msg.wParam == vkEscape {
				p.stopEditing()
				p.focusPage()
				continue
			}
			if msg.wParam == 'A' {
				ctrl, _, _ := getKeyState.Call(vkControl)
				if int16(ctrl) < 0 {
					sendMessageW.Call(p.urlEdit, emSetSel, 0, allText)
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
