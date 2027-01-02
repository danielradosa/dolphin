package engine

import (
	"fmt"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"dolphin/internal/config"
)

var (
	dwmapi                = windows.NewLazySystemDLL("dwmapi.dll")
	dwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	createSolidBrush = gdi32.NewProc("CreateSolidBrush")
	selectObject     = gdi32.NewProc("SelectObject")
	setBkMode        = gdi32.NewProc("SetBkMode")
	setBkColor       = gdi32.NewProc("SetBkColor")
	setTextColor     = gdi32.NewProc("SetTextColor")
	getTextExtent    = gdi32.NewProc("GetTextExtentPoint32W")

	beginPaint     = user32.NewProc("BeginPaint")
	endPaint       = user32.NewProc("EndPaint")
	fillRect       = user32.NewProc("FillRect")
	drawTextW      = user32.NewProc("DrawTextW")
	invalidateRect = user32.NewProc("InvalidateRect")
)

const (
	dwmDarkTitleBar = 20
	dwmTitleBarFill = 35
	dwmTitleBarText = 36

	transparent = 1

	textCenter     = 0x0001
	textRight      = 0x0002
	textMiddle     = 0x0004
	textSingleLine = 0x0020
	textNoPrefix   = 0x0800
	textEllipsis   = 0x8000

	regularWeight = 400
	mediumWeight  = 600

	lineHeight     = 26
	tabStripHeight = 28
	maxTabWidth    = 220
	closeWidth     = 24
	plusWidth      = 30
	modeWidth      = 64
	sideWidth      = 76
	zoomStepWidth  = 24
	zoomTextWidth  = 42
	zoomEnd        = 4
	edgeGap        = 10
)

var zoomActions = []string{"zoom_out", "zoom_reset", "zoom_in"}

type palette struct {
	bar, page, ink, quiet, problem uint32
}

func paletteOf(look config.Look, dark bool) palette {
	color := func(name string) uint32 {
		text := look.Colors[name].Light
		if dark {
			text = look.Colors[name].Dark
		}
		rgb, _ := strconv.ParseUint(text[1:], 16, 32)
		return colorOf(uint32(rgb))
	}
	return palette{bar: color("bar"), page: color("page"), ink: color("text"), quiet: color("quiet"), problem: color("error")}
}

type paintStruct struct {
	dc        uintptr
	erase     int32
	area      winRect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

func colorOf(rgb uint32) uint32 {
	return rgb>>16&0xFF | rgb&0xFF00 | rgb&0xFF<<16
}

func (r winRect) contains(x, y int32) bool {
	return x >= r.left && x < r.right && y >= r.top && y < r.bottom
}

func prefersDark() bool {
	const settings = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	key, err := registry.OpenKey(registry.CURRENT_USER, settings, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	light, _, err := key.GetIntegerValue("AppsUseLightTheme")
	return err == nil && light == 0
}

func (p *winPod) applyTheme() {
	theme, dark := p.opts.Look.Theme, int32(0)
	if theme == "dark" || theme == "system" && prefersDark() {
		dark = 1
	}
	p.colors = paletteOf(p.opts.Look, dark == 1)
	if p.pageBrush != 0 {
		deleteObject.Call(p.pageBrush)
	}
	p.pageBrush, _, _ = createSolidBrush.Call(uintptr(p.colors.page))

	if dwmSetWindowAttribute.Find() == nil {
		fill, text := p.colors.bar, p.colors.ink
		dwmSetWindowAttribute.Call(p.hwnd, dwmDarkTitleBar, uintptr(unsafe.Pointer(&dark)), 4)
		dwmSetWindowAttribute.Call(p.hwnd, dwmTitleBarFill, uintptr(unsafe.Pointer(&fill)), 4)
		dwmSetWindowAttribute.Call(p.hwnd, dwmTitleBarText, uintptr(unsafe.Pointer(&text)), 4)
	}
	p.repaint()
}

func (p *winPod) createFont(size int32, weight uintptr) uintptr {
	family := p.opts.Look.Font
	if family == "" {
		family = "Segoe UI"
	}
	name, _ := windows.UTF16PtrFromString(family)
	font, _, _ := createFontW.Call(
		uintptr(-p.dpiScale(size)), 0, 0, 0,
		weight, 0, 0, 0, 0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(name)),
	)
	return font
}

func (p *winPod) repaint() {
	invalidateRect.Call(p.hwnd, 0, 0)
}

func (p *winPod) repaintLine() {
	_, _, line := p.areas()
	invalidateRect.Call(p.hwnd, uintptr(unsafe.Pointer(&line)), 0)
}

func (p *winPod) areas() (strip, page, line winRect) {
	var client winRect
	getClientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&client)))
	stripBottom := int32(0)
	if p.stripShown {
		stripBottom = p.dpiScale(tabStripHeight)
	}
	lineTop := max(stripBottom, client.bottom-p.dpiScale(lineHeight))
	strip = winRect{0, 0, client.right, stripBottom}
	listTop := max(stripBottom, lineTop-int32(len(p.suggestions))*p.dpiScale(lineHeight))
	page = winRect{0, stripBottom, client.right, listTop}
	line = winRect{0, lineTop, client.right, client.bottom}
	return strip, page, line
}

func (p *winPod) lineParts(line winRect) (mode, address, side winRect) {
	left := int32(0)
	if p.mode != "" {
		left = p.dpiScale(modeWidth)
	}
	end := p.zoomParts(line)[0].left
	right := max(left, end-p.dpiScale(sideWidth))
	gap := p.dpiScale(edgeGap)
	mode = winRect{gap, line.top, left, line.bottom}
	address = winRect{left, line.top, right, line.bottom}
	side = winRect{right, line.top, max(right, end-gap), line.bottom}
	return mode, address, side
}

func (p *winPod) zoomParts(line winRect) [3]winRect {
	step, text := p.dpiScale(zoomStepWidth), p.dpiScale(zoomTextWidth)
	end := line.right - p.dpiScale(zoomEnd)
	return [3]winRect{
		{end - 2*step - text, line.top, end - step - text, line.bottom},
		{end - step - text, line.top, end - step, line.bottom},
		{end - step, line.top, end, line.bottom},
	}
}

func (p *winPod) tabWidth(strip winRect) int32 {
	if len(p.labels) == 0 {
		return 0
	}
	space := strip.right - p.dpiScale(plusWidth)
	return max(1, min(p.dpiScale(maxTabWidth), space/int32(len(p.labels))))
}

func (p *winPod) paint() {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	setBkMode.Call(dc, transparent)

	strip, page, line := p.areas()
	fill(dc, page, p.colors.page)
	if p.stripShown {
		p.paintTabs(dc, strip)
	}
	p.paintSuggestions(dc, line)
	p.paintLine(dc, line)

	endPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
}

func (p *winPod) paintTabs(dc uintptr, strip winRect) {
	fill(dc, strip, p.colors.bar)
	width := p.tabWidth(strip)
	closeSpace := p.dpiScale(closeWidth)
	for i, label := range p.labels {
		left := int32(i) * width
		tab := winRect{left, 0, left + width, strip.bottom}
		color := p.colors.quiet
		if i == p.picked {
			fill(dc, tab, p.colors.page)
			color = p.colors.ink
		}
		title := winRect{left + p.dpiScale(edgeGap), 0, tab.right - closeSpace, strip.bottom}
		drawText(dc, p.smallFont, color, label.Title, title, textEllipsis)
		cross := winRect{tab.right - closeSpace, 0, tab.right, strip.bottom}
		drawText(dc, p.addressFont, p.colors.quiet, "×", cross, textCenter)
	}
	end := int32(len(p.labels)) * width
	plus := winRect{end, 0, end + p.dpiScale(plusWidth), strip.bottom}
	drawText(dc, p.addressFont, p.colors.quiet, "+", plus, textCenter)
}

func (p *winPod) suggestionArea(line winRect, i int) winRect {
	height := p.dpiScale(lineHeight)
	bottom := line.top - int32(i)*height
	return winRect{0, bottom - height, line.right, bottom}
}

func (p *winPod) paintSuggestions(dc uintptr, line winRect) {
	_, address, _ := p.lineParts(line)
	for i, suggestion := range p.suggestions {
		area := p.suggestionArea(line, i)
		background, quiet := p.colors.bar, p.colors.quiet
		if i == p.suggested {
			background, quiet = p.colors.page, p.colors.ink
		}
		fill(dc, area, background)
		area.left = address.left + p.addressInset()
		area.right -= p.dpiScale(edgeGap)
		name := suggestion.Title
		if name == "" {
			name = suggestion.Address
		}
		drawText(dc, p.addressFont, p.colors.ink, name, area, textEllipsis)
		if suggestion.Title != "" {
			area.left += textWidth(dc, p.addressFont, name) + p.dpiScale(edgeGap)
			drawText(dc, p.smallFont, quiet, suggestion.Address, area, textEllipsis)
		}
	}
}

func textWidth(dc, font uintptr, words string) int32 {
	units, err := windows.UTF16FromString(words)
	if err != nil {
		return 0
	}
	var size winPoint
	previous, _, _ := selectObject.Call(dc, font)
	getTextExtent.Call(dc, uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)-1), uintptr(unsafe.Pointer(&size)))
	selectObject.Call(dc, previous)
	return size.x
}

func (p *winPod) addressInset() int32 {
	if p.mode == "" {
		return p.dpiScale(edgeGap)
	}
	return p.dpiScale(edgeGap / 2)
}

func (p *winPod) paintLine(dc uintptr, line winRect) {
	fill(dc, line, p.colors.bar)
	mode, address, side := p.lineParts(line)

	name := p.mode
	if p.editing {
		if name != "" {
			name = "Address"
		}
		fill(dc, address, p.colors.page)
	}
	drawText(dc, p.modeFont, p.colors.ink, name, mode, textEllipsis)
	drawText(dc, p.smallFont, p.colors.quiet, p.side, side, textRight)
	zoom := p.zoomParts(line)
	drawText(dc, p.addressFont, p.colors.quiet, "−", zoom[0], textCenter)
	drawText(dc, p.smallFont, p.colors.quiet, fmt.Sprintf("%d%%", p.zoom), zoom[1], textCenter)
	drawText(dc, p.addressFont, p.colors.quiet, "+", zoom[2], textCenter)
	if p.editing {
		return
	}

	words, color := p.address, p.colors.ink
	if p.message != "" {
		words = p.message
		if p.messageIsError {
			color = p.colors.problem
		}
	}
	address.left += p.addressInset()
	drawText(dc, p.addressFont, color, words, address, textEllipsis)
}

func fill(dc uintptr, area winRect, color uint32) {
	brush, _, _ := createSolidBrush.Call(uintptr(color))
	fillRect.Call(dc, uintptr(unsafe.Pointer(&area)), brush)
	deleteObject.Call(brush)
}

func drawText(dc, font uintptr, color uint32, words string, area winRect, style uintptr) {
	text, err := windows.UTF16PtrFromString(words)
	if err != nil || words == "" || area.right <= area.left {
		return
	}
	previous, _, _ := selectObject.Call(dc, font)
	setTextColor.Call(dc, uintptr(color))
	drawTextW.Call(
		dc,
		uintptr(unsafe.Pointer(text)),
		^uintptr(0),
		uintptr(unsafe.Pointer(&area)),
		textSingleLine|textMiddle|textNoPrefix|style,
	)
	selectObject.Call(dc, previous)
}
