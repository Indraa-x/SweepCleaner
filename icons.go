//go:build windows

package main

type icon int

const (
	iconHome icon = iota
	iconLayers
	iconChip
	iconBin
	iconSliders
	iconBrowser
	iconWindows
	iconGPU
	iconChat
	iconTemp
	iconDisplay
	iconMotion
	iconScan
	iconBookmark
	iconReset
	iconShield
	iconSparkles
	iconCheck
	iconSearch
	iconChevronDown
	iconChevronRight
)

var navIcons = [...]icon{iconHome, iconLayers, iconChip, iconBin, iconSliders}
var categoryIcons = [...]icon{iconBrowser, iconWindows, iconGPU, iconChat, iconTemp}

// All marks share a 24-unit grid and scale with the window DPI.
func drawGlyph(dc uintptr, kind icon, x, y, size int, color uint32) {
	unit := func(v int) int { return (v*size + 12) / 24 }
	width := max(1, (size+8)/14)
	line := func(coords ...int) {
		var scaled [24]int
		for i := 0; i < len(coords); i += 2 {
			scaled[i], scaled[i+1] = x+unit(coords[i]), y+unit(coords[i+1])
		}
		stroke(dc, color, width, scaled[:len(coords)]...)
	}
	box := func(left, top, w, h, corner int) {
		if gpCurrent != 0 {
			d := min(scale(unit(corner)), scale(unit(w)), scale(unit(h)))
			path := roundedPath(pathBounds{scale(x + unit(left) + contentOffset), scale(y + unit(top)), scale(unit(w)), scale(unit(h)), d})
			if pen := colorPen(color, int(scale(width))); path != 0 && pen != 0 {
				gpDrawPath.Call(gpCurrent, pen, path)
				return
			}
		}
		line(left, top, left+w, top, left+w, top+h, left, top+h, left, top)
	}
	dot := func(left, top, diameter int) {
		d := max(1, unit(diameter))
		rounded(dc, x+unit(left), y+unit(top), d, d, d, color, color)
	}
	switch kind {
	case iconHome:
		line(3, 11, 12, 3, 21, 11)
		line(5, 10, 5, 21, 10, 21, 10, 15, 14, 15, 14, 21, 19, 21, 19, 10)
	case iconLayers:
		line(3, 8, 12, 3, 21, 8, 12, 13, 3, 8)
		line(3, 12, 12, 17, 21, 12)
		line(3, 16, 12, 21, 21, 16)
	case iconChip:
		box(5, 5, 14, 14, 4)
		box(9, 9, 6, 6, 2)
		for _, v := range [...]int{9, 15} {
			line(v, 2, v, 5)
			line(v, 19, v, 22)
			line(2, v, 5, v)
			line(19, v, 22, v)
		}
	case iconBin:
		line(4, 7, 20, 7)
		line(9, 7, 9, 4, 15, 4, 15, 7)
		line(6, 7, 7, 20, 17, 20, 18, 7)
		line(10, 10, 10, 17)
		line(14, 10, 14, 17)
	case iconSliders:
		line(3, 6, 8, 6)
		line(12, 6, 21, 6)
		line(3, 12, 13, 12)
		line(17, 12, 21, 12)
		line(3, 18, 7, 18)
		line(11, 18, 21, 18)
		box(8, 4, 4, 4, 4)
		box(13, 10, 4, 4, 4)
		box(7, 16, 4, 4, 4)
	case iconBrowser:
		box(3, 4, 18, 16, 4)
		line(3, 9, 21, 9)
		dot(6, 6, 2)
		dot(10, 6, 2)
		line(8, 14, 16, 14)
	case iconWindows:
		box(4, 4, 16, 16, 3)
		line(12, 4, 12, 20)
		line(4, 12, 20, 12)
	case iconGPU:
		box(3, 6, 18, 12, 3)
		box(6, 9, 6, 6, 6)
		line(15, 10, 18, 10)
		line(15, 14, 18, 14)
		line(7, 18, 7, 21, 13, 21, 13, 18)
	case iconChat:
		line(4, 7, 6, 5, 18, 5, 20, 7, 20, 15, 18, 17, 10, 17, 5, 21, 5, 16, 4, 15, 4, 7)
		for _, v := range [...]int{7, 11, 15} {
			dot(v, 10, 2)
		}
	case iconTemp:
		line(5, 11, 5, 5, 14, 5, 19, 10, 19, 20, 5, 20, 5, 15)
		line(13, 5, 13, 11, 19, 11)
		line(2, 13, 9, 13)
		line(7, 11, 9, 13, 7, 15)
	case iconDisplay:
		box(3, 4, 18, 13, 4)
		line(12, 17, 12, 21)
		line(8, 21, 16, 21)
	case iconMotion:
		line(3, 13, 6, 13, 9, 7, 13, 18, 16, 11, 21, 11)
	case iconScan:
		line(3, 9, 3, 4, 8, 4)
		line(16, 4, 21, 4, 21, 9)
		line(21, 15, 21, 20, 16, 20)
		line(8, 20, 3, 20, 3, 15)
		line(6, 12, 18, 12)
	case iconBookmark:
		line(6, 20, 6, 5, 7, 4, 17, 4, 18, 5, 18, 20, 12, 16, 6, 20)
	case iconReset:
		line(4, 10, 6, 6, 10, 4, 15, 4, 19, 7, 21, 12, 19, 17, 15, 20, 10, 20, 6, 18)
		line(3, 5, 3, 10, 8, 10)
	case iconShield:
		line(12, 3, 20, 6, 19, 14, 17, 18, 12, 21, 7, 18, 5, 14, 4, 6, 12, 3)
		line(8, 12, 11, 15, 16, 10)
	case iconSparkles:
		line(10, 3, 12, 9, 18, 11, 12, 13, 10, 19, 8, 13, 2, 11, 8, 9, 10, 3)
		line(19, 14, 19, 21)
		line(16, 18, 22, 18)
		dot(19, 4, 2)
	case iconCheck:
		line(5, 12, 10, 17, 20, 7)
	case iconSearch:
		box(3, 3, 13, 13, 13)
		line(14, 14, 21, 21)
	case iconChevronDown:
		line(5, 9, 12, 16, 19, 9)
	case iconChevronRight:
		line(9, 5, 16, 12, 9, 19)
	}
}

func iconTile(dc uintptr, kind icon, x, y, size, glyphSize int, bg, accent uint32) {
	tint := blend(bg, accent, .13)
	rounded(dc, x, y, size, size, size*5/11, tint, tint)
	inset := (size - glyphSize) / 2
	drawGlyph(dc, kind, x+inset, y+inset, glyphSize, accent)
}
