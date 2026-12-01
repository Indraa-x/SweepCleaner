//go:build windows

package main

import (
	"math"
	"syscall"
	"unsafe"
)

const sceneWidth = 700 + railWidth
const sceneHeight = 640
const sceneStride = sceneWidth / 2
const sceneRows = sceneHeight / 2

type glassMaterial uint8

const (
	sceneSurface glassMaterial = iota
	frostedSurface
	heroSurface
	floatSurface
	railSurface
	accentSurface
)

var (
	createGlassBitmap = gdi32.NewProc("CreateDIBSection")
	stretchGlass      = gdi32.NewProc("StretchBlt")
	blendGlass        = syscall.NewLazyDLL("msimg32.dll").NewProc("AlphaBlend")
	glassOrigin       point
	glassControlPos   [17]point
	glassScenes       [2]glassScene
	glassTiles        = make(map[glassTileKey]glassTile)
	glassTileOrder    [112]glassTileKey
	nextGlassTile     int
)

type glassScene struct{ sharp, blurred []uint32 }
type glassTileKey struct {
	x, y, w, h, radius int
	material           glassMaterial
}
type glassTile struct {
	dc, bitmap, old uintptr
	w, h            int
}

func prepareGlass() {
	for i := range glassScenes {
		sharp := make([]uint32, sceneStride*sceneRows)
		dark := i == 1
		base := rgb(220, 233, 251)
		blue, lilac, aqua := rgb(170, 185, 244), rgb(218, 184, 249), rgb(145, 228, 237)
		if dark {
			base = rgb(13, 21, 45)
			blue, lilac, aqua = rgb(39, 61, 140), rgb(86, 64, 141), rgb(13, 91, 120)
		}
		for y := 0; y < sceneRows; y++ {
			yy := float64(y) / sceneRows
			for x := 0; x < sceneStride; x++ {
				xx := float64(x) / sceneStride
				cloud := func(cx, cy, sx, sy float64) float64 {
					dx, dy := (xx-cx)/sx, (yy-cy)/sy
					return math.Exp(-(dx*dx + dy*dy))
				}
				c := blend(base, lilac, .58*cloud(.23, .17, .42, .56))
				c = blend(c, aqua, .85*cloud(.94, .26, .52, .39))
				c = blend(c, blue, .76*cloud(.76, .80, .60, .46))
				// Two ribbons provide detail for the lens to diffuse and displace.
				yLine := .82 - .61*xx + .17*math.Sin(xx*5.5+.25)
				d := yy - yLine
				c = blend(c, aqua, .29*math.Exp(-d*d/.0016))
				d = yy - yLine - .07
				c = blend(c, lilac, .28*math.Exp(-d*d/.00042))
				d = yy - yLine + .135
				c = blend(c, blue, .35*math.Exp(-d*d/.0031))
				sharp[y*sceneStride+x] = c
			}
		}
		glassScenes[i] = glassScene{sharp, blurBackdrop(sharp)}
	}
}

func blurBackdrop(source []uint32) []uint32 {
	// A separable box filter at half resolution. Two passes soften the scene in both axes.
	horizontal := make([]uint32, len(source))
	vertical := make([]uint32, len(source))
	const radius = 9
	for i := range source {
		x, y := i%sceneStride, i/sceneStride
		var r, g, b uint32
		for j := -radius; j <= radius; j++ {
			c := source[y*sceneStride+max(0, min(sceneStride-1, x+j))]
			r += c & 255
			g += c >> 8 & 255
			b += c >> 16 & 255
		}
		horizontal[i] = rgb(r/19, g/19, b/19)
	}
	for i := range source {
		x, y := i%sceneStride, i/sceneStride
		var r, g, b uint32
		for j := -radius; j <= radius; j++ {
			c := horizontal[max(0, min(sceneRows-1, y+j))*sceneStride+x]
			r += c & 255
			g += c >> 8 & 255
			b += c >> 16 & 255
		}
		vertical[i] = rgb(r/19, g/19, b/19)
	}
	return vertical
}

func scenePixel(pixels []uint32, x, y float64) uint32 {
	ix := max(0, min(sceneStride-1, int(x/2)))
	iy := max(0, min(sceneRows-1, int(y/2)))
	return pixels[iy*sceneStride+ix]
}

func localGlassMaterial(m glassMaterial, dark bool) (uint32, float64) {
	if dark {
		switch m {
		case heroSurface:
			return rgb(21, 39, 75), .44
		case railSurface:
			return rgb(18, 28, 57), .62
		case accentSurface:
			return rgb(145, 242, 233), .84
		case floatSurface:
			return rgb(62, 84, 132), .42
		default:
			return rgb(29, 42, 75), .58
		}
	}
	switch m {
	case heroSurface:
		return rgb(234, 246, 255), .50
	case railSurface:
		return rgb(250, 253, 255), .54
	case accentSurface:
		return rgb(185, 246, 238), .86
	case floatSurface:
		return rgb(244, 252, 255), .50
	default:
		return rgb(251, 252, 255), .52
	}
}

func glassPixel(scene glassScene, key glassTileKey, x, y float64, dark bool) uint32 {
	sx, sy := float64(key.x)+x, float64(key.y)+y
	back := scenePixel(scene.sharp, sx, sy)
	if key.material == sceneSurface {
		return 0xff000000 | dibColor(back)
	}
	hw, hh := float64(key.w)/2, float64(key.h)/2
	r := min(float64(key.radius)/2, hw, hh)
	dx, dy := x-hw, y-hh
	qx := math.Abs(dx) - hw + r
	qy := math.Abs(dy) - hh + r
	distance := math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
	if distance > .6 {
		return 0
	}
	// Refract the actual backdrop inward along the edge of the lens.
	lens := math.Max(0, 1+distance/13)
	shift := 18 * lens * lens
	frost := scenePixel(scene.blurred, sx-dx/hw*shift, sy-dy/hh*shift)
	tint, density := localGlassMaterial(key.material, dark)
	c := blend(frost, tint, density)
	shine := math.Max(0, 1+distance/2.8) * (.50 - .31*dy/hh - .12*dx/hw)
	c = blend(c, rgb(240, 251, 255), shine)
	c = blend(c, rgb(75, 111, 172), .10*max(0, dy/hh))
	opacity := min(1, max(0, .60-distance))
	return uint32(math.Round(255*opacity))<<24 | dibColor(blend(0, c, opacity))
}

func dibColor(c uint32) uint32 { return (c&255)<<16 | c&0xff00 | c>>16 }

func (tile *glassTile) release() {
	if tile.old != 0 {
		selectObj.Call(tile.dc, tile.old)
	}
	if tile.bitmap != 0 {
		deleteObj.Call(tile.bitmap)
	}
	if tile.dc != 0 {
		delDC.Call(tile.dc)
	}
}

func releaseGlass() {
	for _, tile := range glassTiles {
		tile.release()
	}
}

func makeGlassTile(dc uintptr, key glassTileKey) glassTile {
	tile := glassTile{w: key.w, h: key.h}
	tile.dc, _, _ = memDC.Call(dc)
	if tile.dc == 0 {
		return tile
	}
	header := [10]uint32{40, uint32(tile.w), uint32(-2 * tile.h), 1 | 32<<16}
	var bits uintptr
	tile.bitmap, _, _ = createGlassBitmap.Call(dc, uintptr(unsafe.Pointer(&header[0])), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if tile.bitmap == 0 || bits == 0 {
		return tile
	}
	tile.old, _, _ = selectObj.Call(tile.dc, tile.bitmap)
	if tile.old == ^uintptr(0) {
		tile.old = 0
	}
	if tile.old == 0 {
		return tile
	}
	buffer := unsafe.Slice((*uint32)(unsafe.Pointer(bits)), 2*tile.w*tile.h)
	for i, scene := range glassScenes {
		base := i * tile.w * tile.h
		for y := 0; y < tile.h; y++ {
			for x := 0; x < tile.w; x++ {
				buffer[base+y*tile.w+x] = glassPixel(scene, key, float64(x)+.5, float64(y)+.5, i == 1)
			}
		}
	}
	return tile
}

func glass(dc uintptr, x, y, w, h, radius int, material glassMaterial, fallback uint32) {
	glassOpacity(dc, x, y, w, h, radius, material, fallback, 1)
}

func glassOpacity(dc uintptr, x, y, w, h, radius int, material glassMaterial, fallback uint32, opacity float64) {
	if w <= 0 || h <= 0 {
		return
	}
	key := glassTileKey{x + contentOffset + int(glassOrigin.X), y + int(glassOrigin.Y), w, h, radius, material}
	sourceX, sourceY := 0, 0
	if material == sceneSurface {
		sourceX, sourceY = key.x, key.y
		key = glassTileKey{w: sceneWidth, h: sceneHeight}
	}
	tile, ok := glassTiles[key]
	if !ok {
		tile = makeGlassTile(dc, key)
		if tile.old == 0 {
			tile.release()
			rounded(dc, x, y, w, h, radius, fallback, fallback)
			return
		}
		old := glassTileOrder[nextGlassTile]
		if replaced, found := glassTiles[old]; found {
			replaced.release()
			delete(glassTiles, old)
		}
		glassTileOrder[nextGlassTile] = key
		glassTiles[key] = tile
		nextGlassTile = (nextGlassTile + 1) % len(glassTileOrder)
	}
	r := rc(x, y, w, h)
	start := sourceY
	if themeMotion >= 1 {
		start += tile.h
	}
	var usePixelAlpha uintptr
	if material == sceneSurface {
		stretchGlass.Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), tile.dc, uintptr(sourceX), uintptr(start), uintptr(w), uintptr(h), 0xCC0020)
	} else {
		usePixelAlpha = 1 << 24
		alpha := uintptr(math.Round(opacity*255)) << 16
		blendGlass.Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), tile.dc, 0, uintptr(start), uintptr(w), uintptr(h), alpha|usePixelAlpha)
	}
	if themeMotion > 0 && themeMotion < 1 {
		alpha := uintptr(math.Round(themeMotion*opacity*255)) << 16
		blendGlass.Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), tile.dc, uintptr(sourceX), uintptr(sourceY+tile.h), uintptr(w), uintptr(h), alpha|usePixelAlpha)
	}
}

func glassCanvas(dc uintptr, x, y, w, h int, fallback uint32) {
	glass(dc, x, y, w, h, 0, sceneSurface, fallback)
}

func glassUnderControl(dc uintptr, id, w, h int, p palette) {
	glassCanvas(dc, 0, 0, w, h, p.bg)
	x, y := int(glassOrigin.X), int(glassOrigin.Y)
	switch {
	case id >= idNav && id < idNav+5:
		glass(dc, railPanelX-x, railPanelY-y, railPanelW, railPanelH, 28, railSurface, p.sidebar)
	case settingsControl(id):
		groupY, groupH := 126, 122
		switch id {
		case idAutoScan, idRemember:
			groupY = 288
		case idReset:
			groupY, groupH = 510, 56
		}
		glass(dc, railWidth+32-x, groupY-y, 636, groupH, 26, frostedSurface, p.card)
	case id == idScan || id == idClean:
		glass(dc, railWidth+32-x, 582-y, 636, 54, 30, railSurface, p.card)
	}
}
