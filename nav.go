//go:build windows

package main

import (
	"math"
)

const railWidth = 164
const railPadding = 15
const navHeight = 47
const navFirstY = 116
const navStride = 54
const navSettingsY = 536
const railPanelX, railPanelY, railPanelW, railPanelH = 15, 12, railWidth - 24, 616
const idNav = 300
const idMotion = 104

var page int
var navButtons [5]uintptr
var motionButton uintptr
var navActive [5]float64
var pageMotion float64 = 1
var reduceMotion bool
var pages = []string{"Início", "Caches", "Otimizar", "Temporários", "Ajustes"}
var pageTitles = []string{"Visão geral", "Cache de aplicativos", "Otimização gráfica", "Arquivos temporários", "Configurações"}
var pageSubtitles = []string{"Veja quanto espaço você pode recuperar neste PC.", "Navegadores, Discord e variantes.", "Caches do DirectX e dos drivers de vídeo.", "Arquivos sem alteração há pelo menos sete dias.", "Tema, movimento e preferências de limpeza."}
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
				glassControlPos[i].Y = int32(286 + row*54)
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
	glassCanvas(dc, 0, 0, railWidth, 640, p.sidebar)
	glass(dc, railPanelX, railPanelY, railPanelW, railPanelH, 28, railSurface, p.sidebar)
	if brandIcon != 0 {
		drawIcon.Call(dc, scale(16), scale(30), brandIcon, scale(29), scale(29), 0, 0, 3)
	}
	txt(dc, "SweepCleaner", 51, 29, 106, 32, smallFont, p.fg, 4|32)
	fillRect(dc, 17, 86, railWidth-34, 1, p.border)
	fillRect(dc, 17, 508, railWidth-34, 1, p.border)
	txt(dc, "Versão 7.1", 23, 595, railWidth-45, 23, smallFont, p.muted, 4|32)
	drawRailIndicator(dc, p)
}
func indicatorY() int {
	// Continuous indicator moves between the actual button centers.
	pos := math.Max(0, math.Min(4, railPosition))
	y := navFirstY + navStride*pos
	if pos > 3 {
		last := float64(navFirstY + 3*navStride)
		y = last + (navSettingsY-last)*(pos-3)
	}
	return int(math.Round(y)) + (navHeight-25)/2
}
func drawRailIndicator(dc uintptr, p palette) {
	glassCanvas(dc, railPadding-6, 0, 5, 640, p.sidebar)
	rounded(dc, railPadding-5, indicatorY(), 3, 25, 3, p.accent, p.accent)
}
func renderNav(d *drawItem, w, h int, p palette, hover, press float64, focus bool) {
	i := int(d.ID) - idNav
	dc := d.DC
	a := navActive[i]
	inset := int(math.Round(press * 2))
	if opacity := math.Max(a, hover*.73); opacity > .025 {
		glassOpacity(dc, 2+inset, 2+inset, w-4-2*inset, h-4-2*inset, 30, floatSurface, p.hover, opacity)
	}
	fg := blend(p.muted, p.accent, a)
	drawGlyph(dc, navIcons[i], 13+inset, (h-19)/2, 19, fg)
	txt(dc, pages[i], 42, 0, w-48, h, smallFont, blend(p.muted, p.fg, a), 4|32)
	if focus {
		roundedFocus(dc, w, h, p.accent)
	}
}
