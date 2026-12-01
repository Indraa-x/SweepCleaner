//go:build windows

package main

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

var (
	dwm        = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	begin      = user32.NewProc("BeginPaint")
	end        = user32.NewProc("EndPaint")
	invalid    = user32.NewProc("InvalidateRect")
	fill       = user32.NewProc("FillRect")
	drawText   = user32.NewProc("DrawTextW")
	client     = user32.NewProc("GetClientRect")
	stock      = gdi32.NewProc("GetStockObject")
	brushColor = gdi32.NewProc("SetDCBrushColor")
	penColor   = gdi32.NewProc("SetDCPenColor")
	pen        = gdi32.NewProc("CreatePen")
	selectObj  = gdi32.NewProc("SelectObject")
	deleteObj  = gdi32.NewProc("DeleteObject")
	roundRect  = gdi32.NewProc("RoundRect")
	setColor   = gdi32.NewProc("SetTextColor")
	setMode    = gdi32.NewProc("SetBkMode")
	polyline   = gdi32.NewProc("Polyline")
	memDC      = gdi32.NewProc("CreateCompatibleDC")
	bitmap     = gdi32.NewProc("CreateCompatibleBitmap")
	delDC      = gdi32.NewProc("DeleteDC")
	bitBlt     = gdi32.NewProc("BitBlt")
)

type palette struct{ bg, sidebar, card, border, fg, muted, accent, accentText, hover, soft uint32 }

var dcBrush, dcPen uintptr
var lastThemeAmount = -1.0
var framePalette palette
var contentBase, frameContent palette
var lastRevealAmount = -1.0

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }
func baseColors(isDark bool) palette {
	if isDark {
		return palette{
			bg: rgb(13, 19, 32), sidebar: rgb(17, 26, 42), card: rgb(22, 32, 51),
			border: rgb(45, 60, 83), fg: rgb(242, 247, 255), muted: rgb(165, 181, 204),
			accent: rgb(117, 223, 211), accentText: rgb(9, 37, 39), hover: rgb(35, 53, 75), soft: rgb(43, 56, 76),
		}
	}
	return palette{
		bg: rgb(239, 244, 250), sidebar: rgb(229, 237, 247), card: rgb(255, 255, 255),
		border: rgb(208, 220, 236), fg: rgb(22, 37, 59), muted: rgb(75, 95, 124),
		accent: rgb(0, 102, 97), accentText: rgb(255, 255, 255), hover: rgb(227, 243, 245), soft: rgb(220, 231, 243),
	}
}
func colors() palette {
	t := themeMotion
	if t == lastThemeAmount {
		return framePalette
	}
	a, b := baseColors(false), baseColors(true)
	lastThemeAmount = t
	framePalette = palette{blend(a.bg, b.bg, t), blend(a.sidebar, b.sidebar, t), blend(a.card, b.card, t), blend(a.border, b.border, t), blend(a.fg, b.fg, t), blend(a.muted, b.muted, t), blend(a.accent, b.accent, t), blend(a.accentText, b.accentText, t), blend(a.hover, b.hover, t), blend(a.soft, b.soft, t)}
	return framePalette
}
func contentColors(p palette) palette {
	t := reveal()
	if p == contentBase && t == lastRevealAmount {
		return frameContent
	}
	contentBase, lastRevealAmount = p, t
	p.card = blend(p.bg, p.card, t)
	p.border = blend(p.bg, p.border, t)
	p.fg = blend(p.bg, p.fg, t)
	p.muted = blend(p.bg, p.muted, t)
	p.accent = blend(p.bg, p.accent, t)
	p.soft = blend(p.bg, p.soft, t)
	p.hover = blend(p.bg, p.hover, t)
	p.accentText = blend(p.bg, p.accentText, t)
	frameContent = p
	return p
}
func systemDark() bool {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wide(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`), 0, syscall.KEY_QUERY_VALUE, &k) != nil {
		return false
	}
	defer syscall.RegCloseKey(k)
	var value, typ uint32
	sz := uint32(4)
	return syscall.RegQueryValueEx(k, wide("AppsUseLightTheme"), nil, &typ, (*byte)(unsafe.Pointer(&value)), &sz) == nil && value == 0
}
func applyTheme() {
	var d uint32
	if dark {
		d = 1
	}
	dwm.Call(hwnd, 20, uintptr(unsafe.Pointer(&d)), 4)
	var corner uint32 = 2
	dwm.Call(hwnd, 33, uintptr(unsafe.Pointer(&corner)), 4)
	c := baseColors(dark).bg
	dwm.Call(hwnd, 35, uintptr(unsafe.Pointer(&c)), 4)
}
func rc(x, y, w, h int) rect {
	x += contentOffset
	return rect{int32(scale(x)), int32(scale(y)), int32(scale(x + w)), int32(scale(y + h))}
}
func fillRect(dc uintptr, x, y, w, h int, c uint32) {
	r := rc(x, y, w, h)
	brushColor.Call(dc, uintptr(c))
	fill.Call(dc, uintptr(unsafe.Pointer(&r)), dcBrush)
}
func rounded(dc uintptr, x, y, w, h, r int, c, edge uint32) {
	x += contentOffset
	if smoothShape(x, y, w, h, r, c, edge, false) {
		return
	}
	brushColor.Call(dc, uintptr(c))
	penColor.Call(dc, uintptr(edge))
	ob, _, _ := selectObj.Call(dc, dcBrush)
	op, _, _ := selectObj.Call(dc, dcPen)
	roundRect.Call(dc, scale(x), scale(y), scale(x+w), scale(y+h), scale(r), scale(r))
	selectObj.Call(dc, ob)
	selectObj.Call(dc, op)
}
func txt(dc uintptr, s string, x, y, w, h int, f uintptr, c uint32, flags uintptr) {
	r := rc(x, y, w, h)
	old, _, _ := selectObj.Call(dc, f)
	setColor.Call(dc, uintptr(c))
	drawText.Call(dc, uintptr(unsafe.Pointer(wide(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800)
	selectObj.Call(dc, old)
}
func stroke(dc uintptr, c uint32, width int, pts ...int) {
	var points [12]point
	line := points[:len(pts)/2]
	for i := range line {
		line[i] = point{int32(scale(pts[2*i] + contentOffset)), int32(scale(pts[2*i+1]))}
	}
	if smoothStroke(c, int(scale(width)), line) {
		return
	}
	p, _, _ := pen.Call(0, scale(width), uintptr(c))
	o, _, _ := selectObj.Call(dc, p)
	polyline.Call(dc, uintptr(unsafe.Pointer(&line[0])), uintptr(len(line)))
	selectObj.Call(dc, o)
	deleteObj.Call(p)
}

type paintStruct struct {
	DC                 uintptr
	Erase              int32
	R                  rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type drawItem struct {
	Type, ID, ItemID, Action, State uint32
	HWND, DC                        uintptr
	R                               rect
	Data                            uintptr
}

type frameBuffer struct {
	dc, bmp, old, graphics uintptr
	w, h                   int32
}

var parentBuffer frameBuffer

type controlBuffer struct {
	frameBuffer
	dirty bool
	state uint32
}

var controlBuffers [17]controlBuffer

func releaseControls() {
	for i := range controlBuffers {
		controlBuffers[i].release()
	}
}

func invalidateControl(i int) {
	controlBuffers[i].dirty = true
	c := &uiControls[i]
	if c.visible && c.window != 0 {
		invalid.Call(c.window, 0, 0)
	}
}

func (b *frameBuffer) release() {
	if b.dc != 0 {
		if b.graphics != 0 {
			gpDeleteGraphics.Call(b.graphics)
		}
		if b.old != 0 {
			selectObj.Call(b.dc, b.old)
		}
		if b.bmp != 0 {
			deleteObj.Call(b.bmp)
		}
		delDC.Call(b.dc)
	}
	*b = frameBuffer{}
}
func (b *frameBuffer) ensure(dc uintptr, w, h int32) uintptr {
	if w <= 0 || h <= 0 {
		return 0
	}
	if b.dc != 0 && b.w >= w && b.h >= h {
		return b.dc
	}
	w = int32(math.Max(float64(w), float64(b.w)))
	h = int32(math.Max(float64(h), float64(b.h)))
	b.release()
	b.dc, _, _ = memDC.Call(dc)
	if b.dc == 0 {
		return 0
	}
	b.bmp, _, _ = bitmap.Call(dc, uintptr(w), uintptr(h))
	if b.bmp == 0 {
		b.release()
		return 0
	}
	b.old, _, _ = selectObj.Call(b.dc, b.bmp)
	if b.old == 0 || b.old == ^uintptr(0) {
		b.old = 0
		b.release()
		return 0
	}
	b.w = w
	b.h = h
	selectObj.Call(b.dc, dcBrush)
	setMode.Call(b.dc, 1)
	b.graphics = makeGraphics(b.dc)
	return b.dc
}

type paintParts uint8

const (
	drawRailBase paintParts = 1 << iota
	drawIndicator
	drawHeader
	drawBody
	drawSummary
	drawProgress
	drawDetail
	drawCategoryHeader
	drawAll = drawRailBase | drawHeader | drawBody
)

var parentDirty = drawAll

func invalidateParent(parts paintParts) {
	if parts == 0 {
		return
	}
	if parts&drawRailBase != 0 {
		parts &^= drawIndicator
	}
	if parts&drawBody != 0 {
		parts &^= drawSummary | drawProgress | drawDetail | drawCategoryHeader
	} else if parts&drawSummary != 0 {
		parts &^= drawProgress
	}
	pending := parentDirty
	if pending&drawBody != 0 {
		pending |= drawSummary | drawProgress | drawDetail | drawCategoryHeader
	} else if pending&drawSummary != 0 {
		pending |= drawProgress
	}
	if pending&drawRailBase != 0 {
		pending |= drawIndicator
	}
	newParts := parts &^ pending
	parentDirty |= newParts
	if newParts == drawAll {
		invalid.Call(hwnd, 0, 0)
		return
	}
	regions := [...]struct {
		part                paintParts
		x, y, width, height int
	}{
		{drawRailBase, 0, 0, railWidth, 640},
		{drawIndicator, railPadding - 6, 0, 5, 640},
		{drawHeader, railWidth, 0, 700, 100},
		{drawBody, railWidth, 100, 700, 540},
		{drawSummary, railWidth + 31, 109, 638, 140},
		{drawProgress, railWidth + 55, 238, 590, 7},
		{drawDetail, railWidth + 36, 556, 630, 74},
		{drawCategoryHeader, railWidth + 32, 254, 636, 28},
	}
	for _, region := range regions {
		if newParts&region.part != 0 {
			r := rc(region.x, region.y, region.width, region.height)
			invalid.Call(hwnd, uintptr(unsafe.Pointer(&r)), 0)
		}
	}
}

func paint(h uintptr) {
	var ps paintStruct
	dc, _, _ := begin.Call(h, uintptr(unsafe.Pointer(&ps)))
	defer end.Call(h, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 || ps.R.R <= ps.R.L || ps.R.B <= ps.R.T {
		return
	}
	var r rect
	client.Call(h, uintptr(unsafe.Pointer(&r)))
	haveBuffer := parentBuffer.dc != 0 && parentBuffer.w >= r.R && parentBuffer.h >= r.B
	m := parentBuffer.ensure(dc, r.R, r.B)
	if m == 0 {
		setMode.Call(dc, 1)
		render(dc, 0, drawAll)
		return
	}
	if !haveBuffer {
		parentDirty = drawAll
	}
	if parentDirty != 0 {
		render(m, parentBuffer.graphics, parentDirty)
		parentDirty = 0
	}
	blitRect(dc, m, ps.R)
}
func blitRect(dc, source uintptr, r rect) {
	bitBlt.Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), source, uintptr(r.L), uintptr(r.T), 0xCC0020)
}
func headingShift() int {
	return int(math.Round(6 * (1 - easeOut(math.Min(entrance, pageMotion)))))
}
func render(dc, graphics uintptr, parts paintParts) {
	defer beginGraphics(dc, graphics)()
	p := colors()
	if parts&drawRailBase != 0 {
		drawRail(dc, p)
	} else if parts&drawIndicator != 0 {
		drawRailIndicator(dc, p)
	}
	p = contentColors(p)
	contentOffset = railWidth
	defer func() { contentOffset = 0 }()
	if parts&drawHeader != 0 {
		fillRect(dc, 0, 0, 700, 100, p.bg)
		shift := headingShift()
		txt(dc, pageTitles[page], 32, 21+shift, 636, 51, titleFont, p.fg, 0)
		txt(dc, pageSubtitles[page], 34, 76+shift, 630, 20, subFont, p.muted, 0)
	}
	if parts&drawBody != 0 {
		fillRect(dc, 0, 100, 700, 540, p.bg)
		if page == 4 {
			renderSettings(dc, p)
		} else {
			renderSummary(dc, p)
			renderBody(dc, p)
			renderDetail(dc, p)
		}
	} else if page == 4 {
		if parts&drawDetail != 0 {
			renderSettingsDetail(dc, p)
		}
	} else {
		if parts&drawSummary != 0 {
			renderSummary(dc, p)
		} else if parts&drawProgress != 0 && busy {
			renderProgress(dc, p)
		}
		if parts&drawDetail != 0 {
			renderDetail(dc, p)
		}
		if parts&drawCategoryHeader != 0 {
			renderCategoryHeader(dc, p)
		}
	}
}
func renderSummary(dc uintptr, p palette) {
	fillRect(dc, 31, 109, 638, 140, p.bg)
	base, edge, title, muted, accent := summaryColors(p)
	rounded(dc, 32, 110, 636, 138, 36, base, edge)
	label, value, note := "Espaço recuperável", "—", "Inicie uma análise para descobrir."
	if scanned {
		value = format(int64(summaryBytes))
		note = fmt.Sprintf("%d arquivos selecionados", selectedFiles)
		if selectedFiles == 1 {
			note = "1 arquivo selecionado"
		}
	}
	if lastClean {
		label = "Cache removido"
		value = format(int64(summaryBytes))
		note = "Tamanho estimado dos arquivos"
	}
	if busy {
		note = headline
	}
	txt(dc, label, 57, 129, 375, 22, subFont, accent, 0)
	txt(dc, value, 53, 151, 388, 62, bigFont, blend(base, title, .35+.65*statusMotion), 4|32)
	txt(dc, note, 57, 214, 371, 20, smallFont, blend(base, muted, statusMotion), 0)
	iconKind, symbol, iconSize := iconSparkles, accent, 36
	if busy {
		iconKind = iconScan
	}
	if lastClean {
		v := easeOut(completionMotion)
		iconKind = iconCheck
		symbol = blend(accent, rgb(173, 249, 168), v)
		iconSize = 32 + int(math.Round(6*v))
	}
	drawSummaryMark(dc, iconKind, iconSize, base, symbol)
	if busy {
		renderProgress(dc, p)
	}
}
func summaryColors(p palette) (base, edge, title, muted, accent uint32) {
	t := reveal()
	return blend(p.bg, rgb(20, 39, 66), t), blend(p.bg, rgb(51, 88, 119), t),
		blend(p.bg, rgb(245, 251, 255), t), blend(p.bg, rgb(168, 196, 217), t),
		blend(p.bg, rgb(130, 249, 221), t)
}
func drawSummaryMark(dc uintptr, kind icon, size int, base, accent uint32) {
	const cx, cy = 550, 178
	for _, ring := range [...]struct {
		diameter int
		tint     float64
	}{{110, .07}, {88, .12}, {66, .22}} {
		d := ring.diameter
		rounded(dc, cx-d/2, cy-d/2, d, d, d, blend(base, accent, ring.tint*.34), blend(base, accent, ring.tint))
	}
	for _, dot := range [...]struct {
		x, y, d int
		light   float64
	}{
		{510, 141, 6, .75}, {588, 150, 4, .55}, {594, 200, 6, .70}, {502, 199, 4, .45},
		{465, 172, 3, .30}, {625, 170, 3, .35}, {620, 197, 3, .25},
	} {
		c := blend(base, accent, dot.light)
		rounded(dc, dot.x, dot.y, dot.d, dot.d, dot.d, c, c)
	}
	drawGlyph(dc, kind, cx-size/2, cy-size/2, size, accent)
}
func progressX() int {
	if !motionAllowed {
		return 56
	}
	return 56 + int(468*(.5-.5*math.Cos(progressPhase*2*math.Pi)))
}
func renderProgress(dc uintptr, p palette) {
	base, _, _, _, accent := summaryColors(p)
	// Clear the track itself, leaving the card outline and rounded corners in place.
	fillRect(dc, 55, 238, 590, 6, base)
	track := blend(base, accent, .16)
	rounded(dc, 56, 239, 588, 4, 4, track, track)
	rounded(dc, progressX(), 239, 120, 4, 4, accent, accent)
}
func renderCategoryHeader(dc uintptr, p palette) {
	fillRect(dc, 32, 254, 636, 28, p.bg)
	txt(dc, "Categorias", 34, 254, 260, 28, boldFont, p.fg, 4|32)
	total, active := 0, 0
	for i := range cats {
		if inPage(page, i) {
			total++
			if selected[i] {
				active++
			}
		}
	}
	txt(dc, fmt.Sprintf("%d de %d selecionadas", active, total), 380, 254, 285, 28, smallFont, p.muted, 2|4|32)
}
func renderBody(dc uintptr, p palette) {
	renderCategoryHeader(dc, p)
	if page == 2 {
		rounded(dc, 32, 411, 636, 95, 30, p.card, p.card)
		txt(dc, "Sobre a otimização", 52, 424, 590, 25, boldFont, p.fg, 0)
		txt(dc, "Shaders são recriados conforme necessário. Não há garantia de FPS.", 52, 455, 590, 25, smallFont, p.muted, 0)
	} else if page == 3 {
		rounded(dc, 32, 359, 636, 116, 30, p.card, p.card)
		txt(dc, "Limpeza seletiva", 52, 375, 590, 26, boldFont, p.fg, 0)
		txt(dc, "Somente arquivos em Temp sem alteração há pelo menos 7 dias.", 52, 407, 590, 25, smallFont, p.muted, 0)
		txt(dc, "A categoria é opcional. Feche os programas antes de limpar.", 52, 434, 590, 25, smallFont, p.muted, 0)
	} else if page == 1 {
		rounded(dc, 32, 411, 636, 95, 30, p.card, p.card)
		txt(dc, "Seus dados ficam intactos", 52, 424, 590, 25, boldFont, p.fg, 0)
		txt(dc, "O alvo são pastas conhecidas de cache, não cookies ou senhas.", 52, 455, 590, 25, smallFont, p.muted, 0)
	}
	rounded(dc, 32, 582, 636, 54, 28, p.card, p.border)
}
func renderDetail(dc uintptr, p palette) {
	fillRect(dc, 36, 556, 630, 24, p.bg)
	if detail != "" && (scanned || lastClean || busy) {
		txt(dc, detail, 36, 556, 628, 24, smallFont, blend(p.bg, p.muted, statusMotion), 4|32)
	}
	fillRect(dc, 45, 592, 278, 33, p.card)
	rounded(dc, 54, 605, 8, 8, 8, p.accent, p.accent)
	txt(dc, headline, 73, 592, 250, 33, subFont, p.fg, 4|32)
}
func drawControl(d *drawItem) {
	if d == nil {
		return
	}
	w, h := d.R.R-d.R.L, d.R.B-d.R.T
	if w <= 0 || h <= 0 {
		return
	}
	b := &controlBuffers[controlIndex(int(d.ID))]
	state := d.State & (1 | 4 | 16)
	haveBuffer := b.dc != 0 && b.w >= w && b.h >= h
	m := b.ensure(d.DC, w, h)
	if m == 0 {
		setMode.Call(d.DC, 1)
		renderControl(d, 0)
		return
	}
	if !haveBuffer || b.dirty || b.state != state {
		item := *d
		item.DC = m
		renderControl(&item, b.graphics)
		b.dirty, b.state = false, state
	}
	blitRect(d.DC, m, d.R)
}
func renderControl(d *drawItem, graphics uintptr) {
	if d == nil {
		return
	}
	p := colors()
	dc := d.DC
	defer beginGraphics(dc, graphics)()
	id := int(d.ID)
	w := (int(d.R.R)*96 + dpi - 1) / dpi
	h := (int(d.R.B)*96 + dpi - 1) / dpi
	idx := controlIndex(id)
	motion := &uiControls[idx]
	hover, press, en := motion.hover, math.Max(motion.press, motion.click*.65), motion.enabledAmount
	if !motionAllowed {
		press = truth(d.State&1 != 0)
		en = truth(d.State&4 == 0)
	}
	focus := d.State&16 != 0
	if id >= idNav && id < idNav+5 {
		renderNav(d, w, h, p, hover, press, focus)
		return
	}
	p = contentColors(p)
	if settingsControl(id) {
		renderSettingsControl(d, w, h, p, hover, press, focus)
		return
	}
	if id >= idCheck && id < idCheck+5 {
		i := id - idCheck
		fillRect(dc, 0, 0, w, h, p.bg)
		bg := blend(p.card, p.hover, math.Max(hover*.60, press*.9))
		rounded(dc, 1, 1, w-2, h-2, 22, bg, p.border)
		iconTile(dc, categoryIcons[i], 12, 8, 34, 22, bg, p.accent)
		txt(dc, cats[i].name, 57, 5, w-253, 23, font, p.fg, 0)
		descs := []string{"Chrome, Edge, Firefox, Brave e outros", "Cache DirectX", "NVIDIA, AMD e Intel", "Discord e variantes", "Sem alteração há mais de 7 dias"}
		txt(dc, descs[i], 57, 26, w-253, 20, smallFont, p.muted, 0)
		v := "—"
		if scanned {
			v = format(int64(rowBytes[i]))
		} else if busy {
			v = "…"
		}
		txt(dc, v, w-178, 0, 103, h, font, p.fg, 2|4|32)
		// Animated capsule switch; thumb moves continuously, not a square checkbox.
		sel := rowMotion[i]
		track := blend(p.soft, p.accent, sel)
		track = blend(p.soft, track, en)
		rounded(dc, w-60, 12, 43, 25, 25, track, track)
		thumbX := w - 57 + int(math.Round(sel*18))
		thumb := blend(p.bg, rgb(255, 255, 255), reveal())
		stretch := int(math.Round(press * 3))
		thumbX -= int(math.Round(sel * float64(stretch)))
		rounded(dc, thumbX, 15, 19+stretch, 19, 19, thumb, thumb)
		if focus {
			roundedFocus(dc, w, h, p.accent)
		}
		return
	}

	bg := p.card
	edge := p.border
	fg := p.fg
	label := "Analisar"
	if id == idClean {
		bg = p.accent
		edge = p.accent
		fg = p.accentText
		label = "Limpar selecionados"
	}
	if id == idScan && busy {
		label = "Aguarde…"
	}
	if id == idClean {
		bg = blend(bg, p.fg, hover*.08+press*.12)
		edge = bg
	} else {
		bg = blend(bg, p.hover, math.Max(hover*.8, press))
		edge = blend(edge, p.border, hover)
	}
	bg = blend(p.soft, bg, en)
	edge = blend(p.border, edge, en)
	fg = blend(p.muted, fg, en)
	fillRect(dc, 0, 0, w, h, p.card)
	inset := int(math.Round(press * 2))
	rounded(dc, 1+inset, 1+inset, w-2-2*inset, h-2-2*inset, 19, bg, edge)
	kind, iconX := iconSearch, 28
	if id == idClean {
		kind, iconX = iconSparkles, 20
	} else if busy {
		kind, iconX = iconScan, 23
	}
	drawGlyph(dc, kind, iconX, (h-17)/2, 17, fg)
	txt(dc, label, iconX+23, inset, w-iconX-26, h-2*inset, subFont, fg, 4|32)

	if focus {
		roundedFocus(dc, w, h, p.accent)
	}
}
func roundedFocus(dc uintptr, w, h int, c uint32) {
	smoothShape(3, 3, w-6, h-6, 24, 0, c, true)
}
