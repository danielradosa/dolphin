package engine

import (
	"math"
	"strings"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"dolphin/internal/addr"
	"dolphin/internal/config"
)

const (
	comQueryInterface = 0
	comAddRef         = 1
	comRelease        = 2

	envCreateController = 3
	envCreateResponse   = 4
	controllerGetZoom   = 7
	controllerPutZoom   = 8
	controllerAddZoom   = 9
	controllerClose     = 24
	deferralComplete    = 3

	viewAddNavigationStarting      = 7
	viewAddContentLoading          = 9
	viewAddSourceChanged           = 11
	viewAddFrameNavigationStarting = 17
	viewAddScript                  = 27
	viewRemoveScript               = 28
	viewExecuteScript              = 29
	viewAddNewWindowRequested      = 44
	viewAddDocumentTitleChanged    = 46
	viewGetDocumentTitle           = 48
	viewAddWebResourceRequested    = 55
	viewAddWindowCloseRequested    = 59
	view4AddDownloadStarting       = 75
	view22AddRequestFilter         = 123

	navigationGetURL    = 3
	navigationPutCancel = 8

	newWindowGetURL          = 3
	newWindowPutNewWindow    = 4
	newWindowPutHandled      = 6
	newWindowIsUserInitiated = 8
	newWindowGetDeferral     = 9

	startingGetDownload = 3
	startingPutCancel   = 5
	startingGetPath     = 6
	startingPutPath     = 7
	startingPutHandled  = 9

	downloadAddStateChanged = 7
	downloadGetURL          = 9
	downloadGetTotalBytes   = 12
	downloadGetBytes        = 13
	downloadGetState        = 16
	downloadGetProblem      = 17
	downloadCancel          = 18

	downloadInterrupted = 1
	downloadCompleted   = 2

	allRequestSources = 0xFFFFFFFF

	exposeMode = `read => { window[Symbol.for("dolphin.mode")] = read; }`
	askMode    = `window[Symbol.for("dolphin.mode")]?.() ?? ""`
)

var shCreateMemStream = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHCreateMemStream")

var view22ID = windows.GUID{
	Data1: 0xDB75DFC7,
	Data2: 0xA857,
	Data3: 0x4632,
	Data4: [8]byte{0xA3, 0x98, 0x69, 0x69, 0xDD, 0xE2, 0x6C, 0x0A},
}

var view4ID = windows.GUID{
	Data1: 0x20D02D59,
	Data2: 0x6DF2,
	Data3: 0x42DC,
	Data4: [8]byte{0xBD, 0x06, 0xF9, 0x8A, 0x69, 0x4B, 0x13, 0x02},
}

type comObject struct {
	vtbl *[128]edge.ComProc
}

func (o *comObject) addRef() {
	o.vtbl[comAddRef].Call(uintptr(unsafe.Pointer(o)))
}

func (o *comObject) release() {
	o.vtbl[comRelease].Call(uintptr(unsafe.Pointer(o)))
}

func (o *comObject) as(id *windows.GUID) *comObject {
	var other *comObject
	o.vtbl[comQueryInterface].Call(uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&other)))
	return other
}

func (o *comObject) object(getter int) *comObject {
	var other *comObject
	o.vtbl[getter].Call(uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(&other)))
	return other
}

func (o *comObject) number(getter int) int64 {
	var number int64
	o.vtbl[getter].Call(uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(&number)))
	return number
}

func (o *comObject) on(event int, h *comHandler) {
	var token int64
	o.vtbl[event].Call(uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token)))
}

func (o *comObject) text(getter int) string {
	var text *uint16
	o.vtbl[getter].Call(uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(&text)))
	if text == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(text))
	return windows.UTF16PtrToString(text)
}

type comHandler struct {
	vtbl   *[4]uintptr
	invoke func(result uintptr, object *comObject)
}

var comHandlerVtbl = [4]uintptr{
	windows.NewCallback(func(_ *comHandler, _, _ uintptr) uintptr { return 0 }),
	windows.NewCallback(func(_ *comHandler) uintptr { return 1 }),
	windows.NewCallback(func(_ *comHandler) uintptr { return 1 }),
	windows.NewCallback(func(h *comHandler, result uintptr, object *comObject) uintptr {
		h.invoke(result, object)
		return 0
	}),
}

type popup struct {
	args     *comObject
	deferral *comObject
}

func (w *popup) setView(view *edge.ICoreWebView2) {
	w.args.vtbl[newWindowPutNewWindow].Call(uintptr(unsafe.Pointer(w.args)), uintptr(unsafe.Pointer(view)))
}

func (w *popup) finish() {
	w.deferral.vtbl[deferralComplete].Call(uintptr(unsafe.Pointer(w.deferral)))
	w.deferral.release()
	w.args.release()
}

type winTab struct {
	id        int
	browser   *edge.Chromium
	view      *edge.ICoreWebView2
	popup     *popup
	ready     bool
	blocking  bool
	mode      string
	modeRead  *comHandler
	url       string
	opening   string
	waiting   string
	upgrades  int
	diedAt    time.Time
	keyPrefix string
	script    string
	scriptID  string
	zoom      int
	handlers  []*comHandler
}

func (t *winTab) newHandler(invoke func(result uintptr, object *comObject)) *comHandler {
	h := &comHandler{vtbl: &comHandlerVtbl, invoke: invoke}
	t.handlers = append(t.handlers, h)
	return h
}

func (t *winTab) on(event int, handle func(args *comObject)) {
	h := t.newHandler(func(_ uintptr, args *comObject) { handle(args) })
	(*comObject)(unsafe.Pointer(t.view)).on(event, h)
}

func (t *winTab) addScript(script string, done func()) {
	source, err := windows.UTF16PtrFromString(script)
	if err != nil {
		done()
		return
	}
	t.script = script
	added := t.newHandler(func(_ uintptr, id *comObject) {
		if id != nil {
			t.scriptID = windows.UTF16PtrToString((*uint16)(unsafe.Pointer(id)))
		}
		done()
	})
	view := (*comObject)(unsafe.Pointer(t.view))
	result, _, _ := view.vtbl[viewAddScript].Call(
		uintptr(unsafe.Pointer(view)),
		uintptr(unsafe.Pointer(source)),
		uintptr(unsafe.Pointer(added)),
	)
	if int32(result) < 0 {
		done()
	}
}

func (t *winTab) removeScript() {
	id, err := windows.UTF16PtrFromString(t.scriptID)
	if err != nil || t.scriptID == "" {
		return
	}
	t.scriptID = ""
	view := (*comObject)(unsafe.Pointer(t.view))
	view.vtbl[viewRemoveScript].Call(uintptr(unsafe.Pointer(view)), uintptr(unsafe.Pointer(id)))
}

func (t *winTab) readMode(done func(mode string)) {
	if t.modeRead == nil {
		t.modeRead = t.newHandler(func(result uintptr, answer *comObject) {
			if int32(result) >= 0 && answer != nil {
				done(strings.Trim(windows.UTF16PtrToString((*uint16)(unsafe.Pointer(answer))), `"`))
			}
		})
	}
	t.run(askMode, t.modeRead)
}

func (t *winTab) run(script string, done *comHandler) {
	source, err := windows.UTF16PtrFromString(script)
	if err != nil {
		return
	}
	view := (*comObject)(unsafe.Pointer(t.view))
	view.vtbl[viewExecuteScript].Call(
		uintptr(unsafe.Pointer(view)),
		uintptr(unsafe.Pointer(source)),
		uintptr(unsafe.Pointer(done)),
	)
}

func (t *winTab) title() string {
	title := (*comObject)(unsafe.Pointer(t.view)).text(viewGetDocumentTitle)
	if addr.IsBlank(title) {
		return ""
	}
	return title
}

func (t *winTab) blockRequests(environment *edge.ICoreWebView2Environment, shouldBlock func(url, pageURL string) bool) {
	t.blocking = true
	t.on(viewAddWebResourceRequested, func(object *comObject) {
		args := (*edge.ICoreWebView2WebResourceRequestedEventArgs)(unsafe.Pointer(object))
		request, err := args.GetRequest()
		if err != nil {
			return
		}
		defer request.Release()
		if url, err := request.GetUri(); err != nil || !shouldBlock(url, t.pageOf(url)) {
			return
		}
		response, err := environment.CreateWebResourceResponse(nil, 403, "Blocked", "")
		if err != nil {
			return
		}
		_ = args.PutResponse(response)
		_ = response.Release()
	})

	view22 := (*comObject)(unsafe.Pointer(t.view)).as(&view22ID)
	if view22 == nil {
		t.browser.AddWebResourceRequestedFilter("*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL)
		t.on(viewAddFrameNavigationStarting, func(args *comObject) {
			if shouldBlock(args.text(navigationGetURL), t.url) {
				args.vtbl[navigationPutCancel].Call(uintptr(unsafe.Pointer(args)), 1)
			}
		})
		return
	}

	defer view22.release()
	everything, _ := windows.UTF16PtrFromString("*")
	view22.vtbl[view22AddRequestFilter].Call(
		uintptr(unsafe.Pointer(view22)),
		uintptr(unsafe.Pointer(everything)),
		edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL,
		allRequestSources,
	)
}

func (t *winTab) onDownload(start func(args *comObject)) {
	view4 := (*comObject)(unsafe.Pointer(t.view)).as(&view4ID)
	if view4 == nil {
		return
	}
	defer view4.release()
	view4.on(view4AddDownloadStarting, t.newHandler(func(_ uintptr, args *comObject) { start(args) }))
}

func (t *winTab) servePages(environment *edge.ICoreWebView2Environment, prefix string, page func(url string) string) {
	if t.view.AddWebResourceRequestedFilter(prefix+"*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_DOCUMENT) != nil {
		return
	}
	t.on(viewAddWebResourceRequested, func(object *comObject) {
		args := (*edge.ICoreWebView2WebResourceRequestedEventArgs)(unsafe.Pointer(object))
		request, err := args.GetRequest()
		if err != nil {
			return
		}
		defer request.Release()
		url, err := request.GetUri()
		if err != nil || !strings.HasPrefix(url, prefix) {
			return
		}
		if response := newPage(environment, page(url)); response != nil {
			_ = args.PutResponse((*edge.ICoreWebView2WebResourceResponse)(unsafe.Pointer(response)))
			response.release()
		}
	})
}

func newPage(environment *edge.ICoreWebView2Environment, html string) *comObject {
	if html == "" {
		return nil
	}
	reason, _ := windows.UTF16PtrFromString("OK")
	headers, _ := windows.UTF16PtrFromString("Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store")
	var body, response *comObject
	stream, _, _ := shCreateMemStream.Call(uintptr(unsafe.Pointer(unsafe.StringData(html))), uintptr(len(html)))
	if stream == 0 {
		return nil
	}
	body = *(**comObject)(unsafe.Pointer(&stream))
	defer body.release()
	self := (*comObject)(unsafe.Pointer(environment))
	self.vtbl[envCreateResponse].Call(
		uintptr(unsafe.Pointer(self)),
		stream,
		200,
		uintptr(unsafe.Pointer(reason)),
		uintptr(unsafe.Pointer(headers)),
		uintptr(unsafe.Pointer(&response)),
	)
	return response
}

func (t *winTab) pageOf(request string) string {
	if addr.WithoutFragment(request) == t.opening {
		return request
	}
	return t.url
}

func (t *winTab) clearCookies() {
	if t.view == nil {
		return
	}
	view, err := t.view.QueryInterface2()
	if err != nil {
		return
	}
	defer view.Release()
	cookies, err := view.GetCookieManager()
	if err != nil {
		return
	}
	defer cookies.Release()
	_ = cookies.DeleteAllCookies()
}

func (t *winTab) controller() *comObject {
	return (*comObject)(unsafe.Pointer(t.browser.GetController()))
}

func (t *winTab) applyZoom() {
	controller := t.controller()
	controller.vtbl[controllerPutZoom].Call(uintptr(unsafe.Pointer(controller)), uintptr(math.Float64bits(float64(t.zoom)/config.NormalZoom)))
}

func (t *winTab) onZoom(changed func(percent int)) {
	controller := t.controller()
	controller.on(controllerAddZoom, t.newHandler(func(uintptr, *comObject) {
		factor := math.Float64frombits(uint64(controller.number(controllerGetZoom)))
		changed(int(math.Round(factor * config.NormalZoom)))
	}))
}

func (t *winTab) close() {
	t.browser.ShuttingDown()
	t.ready = false
	if t.view != nil {
		closeController(t.controller())
	}
}

func closeController(controller *comObject) {
	controller.vtbl[controllerClose].Call(uintptr(unsafe.Pointer(controller)))
}
