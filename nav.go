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
var moveWindow = user32.NewProc("MoveWindow")
var setFocus = user32.NewProc("SetFocus")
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
func showControl(i int, visible bool) {
	c := &uiControls[i]
	if c.visible == visible {
		return
	}
	c.visible = visible
	if !visible {
		c.pressed = false
		if hovered == i {
			hovered = -1
		}
	}
	v := uintptr(0)
	if visible {
		v = 5
	}
	pShow.Call(c.window, v)
}
func layoutPage() {
	row := 0
	for i, h := range checks {
		visible := inPage(page, i)
		if visible {
			if rowPositions[i] != row {
				moveWindow.Call(h, scale(railWidth+32), scale(286+row*54), scale(636), scale(50), 0)
				rowPositions[i] = row
			}
			row++
		}
		showControl(i, visible)
	}
	for _, id := range [...]int{idScan, idClean, 103, idMotion, idAutoScan, idRemember, idReset} {
		showControl(controlIndex(id), (id != idScan && id != idClean) == (page == 4))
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
}

var rowPositions = [5]int{0, 1, 2, 3, 4}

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
func navGlyph(dc uintptr, i, x, y int, c uint32) {
	switch i {
	case 0:
		stroke(dc, c, 2, x+2, y+11, x+12, y+2, x+22, y+11)
		stroke(dc, c, 2, x+5, y+10, x+5, y+22, x+10, y+22, x+10, y+15, x+15, y+15, x+15, y+22, x+20, y+22, x+20, y+10)
	case 1:
		stroke(dc, c, 2, x+2, y+7, x+12, y+2, x+22, y+7, x+12, y+12, x+2, y+7)
		stroke(dc, c, 2, x+2, y+12, x+12, y+17, x+22, y+12)
		stroke(dc, c, 2, x+2, y+17, x+12, y+22, x+22, y+17)
	case 2:
		glyph(dc, 1, x, y, c)
	case 3:
		glyph(dc, 4, x, y, c)
	case 4:
		for k := 0; k < 3; k++ {
			yy := y + 5 + k*7
			xx := x + 7
			if k == 1 {
				xx = x + 17
			}
			stroke(dc, c, 2, x+2, yy, x+22, yy)
			rounded(dc, xx-3, yy-3, 6, 6, 6, c, c)
		}
	}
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
	navGlyph(dc, i, (w-24)/2, 9+inset, fg)
	txt(dc, pages[i], 5, 35, w-10, 24, smallFont, blend(p.muted, p.fg, a), 1|4|32)
	if focus {
		roundedFocus(dc, w, h, p.accent)
	}
}
