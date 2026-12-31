package main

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
)

var (
	kernel32        							= windows.NewLazySystemDLL("kernel32.dll")
	getModuleHandle 							= kernel32.NewProc("GetModuleHandleW")

	gdi32        									= windows.NewLazySystemDLL("gdi32.dll")
	createFontW  									= gdi32.NewProc("CreateFontW")
	deleteObject 									= gdi32.NewProc("DeleteObject")

	comctl32                      = windows.NewLazySystemDLL("comctl32.dll")
	initCommonControlsEx          = comctl32.NewProc("InitCommonControlsEx")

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
	getFocus                      = user32.NewProc("GetFocus")
	setFocus                      = user32.NewProc("SetFocus")
	postMessageW                  = user32.NewProc("PostMessageW")
	destroyWindow                 = user32.NewProc("DestroyWindow")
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
	swHide       				= 0
	swShow       				= 5
	colorWindow  				= 5
	idcArrow     				= 32512

	wmDestroy 					= 0x0002
	wmMove    					= 0x0003
	wmSize    					= 0x0005
	wmSetFont 					= 0x0030
	wmNotify  					= 0x004E
	wmKeyDown 					= 0x0100
	wmCommand 					= 0x0111
	wmRunQueue					= 0x8000
	emSetSel  					= 0x00B1
	allText   					= ^uintptr(0)
	emGetModify 				= 0x00B8
	emSetModify 				= 0x00B9

	iccTabClasses 				= 0x0008
	tcsFocusNever 				= 0x8000
	tcifText      				= 0x0001
	tcmGetItemCount				= 0x1304
	tcmDeleteItem  				= 0x1308
	tcmGetCurSel   				= 0x130B
	tcmSetCurSel   				= 0x130C
	tcmSetItemW    				= 0x133D
	tcmInsertItemW 				= 0x133E

	vkEscape  					= 0x1B
	vkF5      					= 0x74
	vkTab     					= 0x09
	vkShift   					= 0x10
	vkMenu    					= 0x12
	keyRepeat 					= 1 << 30

	vkReturn  					= 0x0D
	vkControl 					= 0x11

	idBtnBack   				= 101
	idBtnFwd    				= 102
	idBtnReload 				= 103
	idURLEdit  					= 104
	idTabs     					= 105

	barHeight 					= 32
	tabStripHeight 			= 28
	maxTabTitle    			= 24
	maxUpgrades    			= 5
)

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

type commonControls struct {
	size    uint32
	classes uint32
}

type tabItem struct {
	mask      uint32
	state     uint32
	stateMask uint32
	text      *uint16
	textMax   int32
	image     int32
	param     uintptr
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
	hwnd        uintptr
	btnBack     uintptr
	btnFwd      uintptr
	btnReload   uintptr
	urlEdit     uintptr
	tabStrip    uintptr
	font        uintptr
	opts        PodOptions
	whistles    Whistles
	environment *edge.ICoreWebView2Environment
	tabs        map[int]*winTab
	closedTabs  []*winTab
	active      *winTab
	first       *winTab
	lastTab     int
	picked      int
	stripShown  bool
	queueLock   sync.Mutex
	queue       []func()
	ready       bool
	closed      bool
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

	p := &winPod{
		hwnd:     hwnd,
		opts:     opts,
		whistles: w,
		tabs:     make(map[int]*winTab),
	}
	p.createToolbar(hInstance)
	p.createTabStrip(hInstance)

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

func (p *winPod) createTabStrip(hInstance uintptr) {
	controls := commonControls{classes: iccTabClasses}
	controls.size = uint32(unsafe.Sizeof(controls))
	initCommonControlsEx.Call(uintptr(unsafe.Pointer(&controls)))

	class, _ := windows.UTF16PtrFromString("SysTabControl32")
	p.tabStrip, _, _ = createWindowExW.Call(
		0, uintptr(unsafe.Pointer(class)), 0,
		wsChild|tcsFocusNever,
		0, 0, 0, 0,
		p.hwnd, idTabs, hInstance, 0,
	)
	sendMessageW.Call(p.tabStrip, wmSetFont, p.font, 1)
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
	if width == 0 {
		return
	}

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

	stripTop := p.dpiScale(barHeight)
	stripHeight := p.dpiScale(tabStripHeight)
	moveWindow.Call(p.tabStrip, uintptr(pad), uintptr(stripTop), uintptr(width-2*pad), uintptr(stripHeight), 1)

	if p.active != nil && p.active.ready {
		top := stripTop
		if p.stripShown {
			top += stripHeight
		}
		p.active.browser.SetSize(edge.Rect{Top: top, Right: width, Bottom: max(top, rc.bottom-rc.top)})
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
		}
		return 0
	case wmMove:
		if activePod != nil && activePod.active != nil && activePod.active.ready {
			_ = activePod.active.browser.NotifyParentWindowPositionChanged()
		}
		return 0
	case wmNotify:
		if activePod != nil && wParam == idTabs {
			activePod.pickTab()
		}
		return 0
	case wmRunQueue:
		if activePod != nil {
			activePod.runQueue()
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
			if activePod.active != nil && activePod.opts.Cookies != "persistent" {
				activePod.active.clearCookies()
			}
			for _, tab := range activePod.tabs {
				tab.browser.ShuttingDown()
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

func (p *winPod) later(f func()) {
	p.queueLock.Lock()
	p.queue = append(p.queue, f)
	p.queueLock.Unlock()
	postMessageW.Call(p.hwnd, wmRunQueue, 0, 0)
}

func (p *winPod) Later(f func()) { p.later(f) }

func (p *winPod) SetBlockedDomains(domains []string, done func(ok bool)) {
	p.opts.BlockedDomains = domains
	for _, t := range p.tabs {
		if t.ready {
			p.startBlocking(t)
		}
	}
	done(true)
}

func (p *winPod) startBlocking(t *winTab) {
	if len(p.opts.BlockedDomains) > 0 && p.opts.ShouldBlock != nil && !t.blocking {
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
	t := &winTab{id: p.lastTab, browser: edge.NewChromium()}
	t.keyPrefix = "https://dolphin.invalid/" + strings.ToLower(rand.Text()) + "/"
	t.browser.DataPath = p.opts.DataDir
	t.browser.AdditionalBrowserArgs = browserArgs
	t.browser.AcceleratorKeyCallback = func(key uint) bool { return p.shortcut(uintptr(key), true) }
	t.browser.NavigationCompletedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if p.opts.Cookies == "none" {
			t.clearCookies()
		}
		p.reportURL(t)
	}
	p.tabs[t.id] = t
	return t
}

func (p *winPod) createTab(from *popup) *winTab {
	t := p.addTab()
	t.popup = from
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
	return t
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
		if isWeb(t.url) {
			t.upgrades = 0
		}
	})
	t.on(viewAddSourceChanged, func(*comObject) { p.reportURL(t) })
	t.on(viewAddNewWindowRequested, func(args *comObject) { p.openPopup(t, args) })
	t.on(viewAddDocumentTitleChanged, func(*comObject) {
		if p.whistles.OnTitleChange != nil {
			p.whistles.OnTitleChange(t.id, t.title())
		}
	})
	t.on(viewAddWindowCloseRequested, func(*comObject) {
		p.later(func() { p.whistles.OnTabClosed(t.id) })
	})

	if p.opts.KeyScript == nil {
		p.finishSetUp(t)
		return
	}
	send := fmt.Sprintf("(open => action => { open(%q + action); })(window.open.bind(window))", t.keyPrefix)
	t.addScript(p.opts.KeyScript(send), func() { p.finishSetUp(t) })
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
	p.startBlocking(t)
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
	if action, ok := strings.CutPrefix(args.text(newWindowGetURL), from.keyPrefix); ok {
		p.later(func() {
			if from == p.active && slices.Contains(bindable, action) {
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
	t.opening = withoutFragment(url)
	if !p.needsUpgrade(url) {
		return
	}
	args.vtbl[navigationPutCancel].Call(uintptr(unsafe.Pointer(args)), 1)

	t.upgrades++
	if t.upgrades > maxUpgrades {
		t.upgrades = 0
		if t != p.active {
			return
		}
		p.SetTitle("Dolphin — only works over http, to allow it add to your config: allow_http " + withoutPort(hostOf(url)))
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
	control := keyDown(vkControl)
	shift := keyDown(vkShift)
	name := ""
	switch {
	case !inPage && (key == vkF5 || control && key == 'R'):
		name = "reload"
	case !control:
		return false
	case !inPage && key == 'F':
		name = "find"
	case key == 'L':
		name = "focus_url"
	case key == 'T' && shift:
		name = "reopen_tab"
	case key == 'T':
		name = "new_tab"
	case key == 'W' && !shift:
		name = "close_tab"
	case key == vkTab && shift:
		name = "previous_tab"
	case key == vkTab:
		name = "next_tab"
	default:
		return false
	}
	p.later(func() { p.whistles.OnAction(name) })
	return true
}

func keyDown(key uintptr) bool {
	state, _, _ := getKeyState.Call(key)
	return int16(state) < 0
}

func (p *winPod) pickTab() {
	selected, _, _ := sendMessageW.Call(p.tabStrip, tcmGetCurSel, 0, 0)
	if index := int(int32(selected)); index >= 0 && index != p.picked {
		p.whistles.OnTabPicked(index)
	}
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
	p.stopTyping()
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
	if isBlank(t.url) && isBlank(t.waiting) && t.popup == nil {
		setFocus.Call(p.urlEdit)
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

func (p *winPod) UpdateTabs(titles []string, active int) {
	result, _, _ := sendMessageW.Call(p.tabStrip, tcmGetItemCount, 0, 0)
	count := int(int32(result))
	for i, title := range titles {
		text, _ := windows.UTF16PtrFromString(tabTitle(title))
		item := tabItem{mask: tcifText, text: text}
		message := uintptr(tcmSetItemW)
		if i >= count {
			message = tcmInsertItemW
		}
		sendMessageW.Call(p.tabStrip, message, uintptr(i), uintptr(unsafe.Pointer(&item)))
	}
	for i := count - 1; i >= len(titles); i-- {
		sendMessageW.Call(p.tabStrip, tcmDeleteItem, uintptr(i), 0)
	}
	p.picked = active
	sendMessageW.Call(p.tabStrip, tcmSetCurSel, uintptr(active), 0)

	if shown := len(titles) > 1; shown != p.stripShown {
		p.stripShown = shown
		command := uintptr(swHide)
		if shown {
			command = swShow
		}
		showWindow.Call(p.tabStrip, command)
		p.layout()
	}
}

func tabTitle(title string) string {
	letters := []rune(strings.Join(strings.Fields(title), " "))
	if len(letters) > maxTabTitle {
		letters = append(letters[:maxTabTitle-1], '…')
	}
	return strings.ReplaceAll(string(letters), "&", "&&")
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
	if !t.ready {
		t.waiting = url
		return
	}
	p.navigate(t, url)
}

func (p *winPod) navigate(t *winTab, url string) {
	if err := t.view.Navigate(url); err != nil {
		p.SetTitle("Dolphin — invalid address: " + url)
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
	setFocus.Call(p.urlEdit)
	if start == "" {
		sendMessageW.Call(p.urlEdit, emSetSel, 0, allText)
		return
	}
	p.stopTyping()
	p.SetURLBar(start)
	end := uintptr(len(start))
	sendMessageW.Call(p.urlEdit, emSetSel, end, end)
	sendMessageW.Call(p.urlEdit, emSetModify, 1, 0)
}

func (p *winPod) leaveURLBar() {
	p.stopTyping()
	if p.active != nil && p.whistles.OnURLChange != nil {
		p.whistles.OnURLChange(p.active.id, p.active.url)
	}
	p.focusPage()
}

func (p *winPod) eval(script string) {
	if p.active != nil && p.active.ready {
		p.active.browser.Eval(script)
		p.focusPage()
	}
}

func (p *winPod) SetURLBar(text string) {
	if p.urlEdit == 0 || p.isTyping() {
		return
	}
	if ptr, err := windows.UTF16PtrFromString(text); err == nil {
		setWindowTextW.Call(p.urlEdit, uintptr(unsafe.Pointer(ptr)))
	}
}

func (p *winPod) isTyping() bool {
	focused, _, _ := getFocus.Call()
	changed, _, _ := sendMessageW.Call(p.urlEdit, emGetModify, 0, 0)
	return focused == p.urlEdit && changed != 0
}

func (p *winPod) stopTyping() {
	sendMessageW.Call(p.urlEdit, emSetModify, 0, 0)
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

	if p.whistles.OnReady != nil {
		p.whistles.OnReady()
	}

	var msg winMsg
	for {
		r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}

		if msg.message == wmKeyDown && msg.lParam&keyRepeat == 0 && p.shortcut(msg.wParam, false) {
			continue
		}
		if msg.hwnd == p.urlEdit && msg.message == wmKeyDown {
			if msg.wParam == vkReturn {
				p.stopTyping()
				if p.whistles.OnSubmitURL != nil {
					p.whistles.OnSubmitURL(p.readURLBar())
				}
				p.focusPage()
				continue
			}
			if msg.wParam == vkEscape {
				p.leaveURLBar()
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
