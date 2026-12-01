//go:build windows

package main

import (
	"math"
)

const railWidth = 112
const railPadding = 6
const idNav = 300
const idMotion = 104

var page int
var navButtons [5]uintptr
var motionButton uintptr
var navActive [5]float64
var pageMotion float64 = 1
var reduceMotion bool
var pages = []string{"Início", "Caches", "Otimizar", "Temporários", "Ajustes"}
var pageTitles = []string{"SweepCleaner", "Cache de aplicativos", "Otimização gráfica", "Arquivos temporários", "Configurações"}
var pageSubtitles = []string{"Um pouco mais de espaço para o que importa.", "Gerencie os caches dos navegadores e aplicativos.", "Gerencie os caches gráficos do Windows e dos drivers.", "Remova arquivos temporários antigos do seu usuário.", "Personalize a experiência do seu jeito."}
var (
	beginWindowLayout = user32.NewProc("BeginDeferWindowPos")
	deferWindowLayout = user32.NewProc("DeferWindowPos")
	endWindowLayout   = user32.NewProc("EndDeferWindowPos")
	setWindowPosition = user32.NewProc("SetWindowPos")
	setFocus          = user32.NewProc("SetFocus")
)
var contentOffset int

func inPage(p, cat int) bool {
	switch p {
	case 0:
		return cat >= 0 && cat < 5
	case 1:
		return cat == 0 || cat == 3
	case 2:
		return cat == 1 || cat == 2
	case 3:
		return cat == 4
	}
	return false
}
func chosen(cat int) bool { return inPage(page, cat) && selected[cat] }

type controlLayoutChange struct {
	window, flags uintptr
	origin        point
}

func queueControlLayout(changes []controlLayoutChange, i int, visible, moved bool) []controlLayoutChange {
	c := &uiControls[i]
	const (
		noSize     = 0x0001
		noMove     = 0x0002
		noZOrder   = 0x0004
		noRedraw   = 0x0008
		noActivate = 0x0010
		showWindow = 0x0040
		hideWindow = 0x0080
		noCopyBits = 0x0100
	)
	if c.window == 0 || (!moved && c.visible == visible) {
		return changes
	}
	flags := uintptr(noSize | noZOrder | noRedraw | noActivate | noCopyBits)
	if !moved {
		flags |= noMove
	}
	if c.visible != visible {
		if visible {
			flags |= showWindow
		} else {
			flags |= hideWindow
		}
	}
	c.visible = visible
	if !visible {
		c.pressed = false
		if hovered == i {
			hovered = -1
		}
	}
	return append(changes, controlLayoutChange{c.window, flags, controlOrigins[i]})
}

func layoutPage() {
	var storage [13]controlLayoutChange
	changes := storage[:0]
	row := 0
	for i := range checks {
		visible := inPage(page, i)
		moved := false
		if visible {
			y := int32(286 + row*54)
			moved = controlOrigins[i].Y != y
			controlOrigins[i].Y = y
			row++
		}
		changes = queueControlLayout(changes, i, visible, moved)
	}
	for _, id := range [...]int{idScan, idClean, 103, idMotion, idAutoScan, idRemember, idReset} {
		changes = queueControlLayout(changes, controlIndex(id), (id != idScan && id != idClean) == (page == 4), false)
	}
	changes = queueControlLayout(changes, controlIndex(idEfficiency), page == 2, false)
	if len(changes) == 0 {
		return
	}
	// Commit visibility and positions together. Paint only after every child has moved.
	batch, _, _ := beginWindowLayout.Call(uintptr(len(changes)))
	for _, change := range changes {
		if batch == 0 {
			break
		}
		batch, _, _ = deferWindowLayout.Call(batch, change.window, 0,
			scale(int(change.origin.X)), scale(int(change.origin.Y)), 0, 0, change.flags)
	}
	if batch != 0 {
		if ok, _, _ := endWindowLayout.Call(batch); ok != 0 {
			return
		}
	}
	for _, change := range changes {
		setWindowPosition.Call(change.window, 0, scale(int(change.origin.X)), scale(int(change.origin.Y)), 0, 0, change.flags)
	}
}
func navigate(p int) {
	if p < 0 || p >= len(pages) || p == page || busy {
		return
	}
	page = p
	pageMotion = 0
	if lastClean {
		detail = "Inicie outra análise para verificar os caches restantes."
	}
	lastClean = false
	layoutPage()
	invalidateParent(drawHeader | drawBody)
	for i := range uiControls {
		if i < 8 || i >= 13 {
			invalidateControl(i)
		}
	}
	refresh()
	setFocus.Call(navButtons[p])
	repaintPage()
}

func drawRail(dc uintptr, p palette) {
	fillRect(dc, 0, 0, railWidth, 640, p.sidebar)
	if brandIcon != 0 {
		drawIcon.Call(dc, scale((railWidth-54)/2), scale(18), brandIcon, scale(54), scale(54), 0, 0, 3)
	}
	rounded(dc, railWidth-2, 22, 1, 596, 1, p.border, p.border)
	drawRailIndicator(dc, p)
}
func indicatorY() int {
	// Continuous indicator moves between the actual button centers.
	pos := math.Max(0, math.Min(4, railPosition))
	y := 112 + 72*pos
	if pos > 3 {
		y = 328 + (552-328)*(pos-3)
	}
	return int(math.Round(y)) + 17
}
func drawRailIndicator(dc uintptr, p palette) {
	fillRect(dc, 0, 0, 5, 640, p.sidebar)
	rounded(dc, 1, indicatorY(), 3, 30, 3, p.accent, p.accent)
}
func renderNav(d *drawItem, w, h int, p palette, hover, press float64, focus bool) {
	i := int(d.ID) - idNav
	dc := d.DC
	fillRect(dc, 0, 0, w, h, p.sidebar)
	a := navActive[i]
	bg := blend(p.sidebar, p.soft, math.Max(hover*.7, a))
	bg = blend(bg, p.hover, press*.6)
	inset := int(math.Round(press * 2))
	rounded(dc, 2+inset, 2+inset, w-4-2*inset, h-4-2*inset, 26, bg, bg)
	fg := blend(p.muted, p.accent, a)
	drawGlyph(dc, navIcons[i], (w-24)/2, 9+inset, 24, fg)
	txt(dc, pages[i], 5, 35, w-10, 24, smallFont, blend(p.muted, p.fg, a), 1|4|32)
	if focus {
		roundedFocus(dc, w, h, p.accent)
	}
}
