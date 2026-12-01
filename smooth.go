//go:build windows

package main

import (
	"math"
	"syscall"
	"unsafe"
)

var (
	gdiplus                        = syscall.NewLazyDLL("gdiplus.dll")
	gpStart                        = gdiplus.NewProc("GdiplusStartup")
	gpStop                         = gdiplus.NewProc("GdiplusShutdown")
	gpGraphics                     = gdiplus.NewProc("GdipCreateFromHDC")
	gpDeleteGraphics               = gdiplus.NewProc("GdipDeleteGraphics")
	gpSmooth                       = gdiplus.NewProc("GdipSetSmoothingMode")
	gpPath                         = gdiplus.NewProc("GdipCreatePath")
	gpDeletePath                   = gdiplus.NewProc("GdipDeletePath")
	gpArc                          = gdiplus.NewProc("GdipAddPathArcI")
	gpClose                        = gdiplus.NewProc("GdipClosePathFigure")
	gpBrush                        = gdiplus.NewProc("GdipCreateSolidFill")
	gpBrushColor                   = gdiplus.NewProc("GdipSetSolidFillColor")
	gpDeleteBrush                  = gdiplus.NewProc("GdipDeleteBrush")
	gpFillPath                     = gdiplus.NewProc("GdipFillPath")
	gpPen                          = gdiplus.NewProc("GdipCreatePen1")
	gpPenColor                     = gdiplus.NewProc("GdipSetPenColor")
	gpPenWidth                     = gdiplus.NewProc("GdipSetPenWidth")
	gpDeletePen                    = gdiplus.NewProc("GdipDeletePen")
	gpDrawPath                     = gdiplus.NewProc("GdipDrawPath")
	gpLines                        = gdiplus.NewProc("GdipDrawLinesI")
	gpToken, gpCurrent             uintptr
	solidBrush, solidPen           uintptr
	solidBrushColor, solidPenColor uint32
	solidPenWidth                  int
)

type gdipInput struct {
	Version            uint32
	Callback           uintptr
	NoThread, NoCodecs int32
}

type pathBounds struct{ x, y, w, h, diameter uintptr }
type cachedPath struct {
	bounds pathBounds
	handle uintptr
}

// Rounded controls reuse the same geometry as their colors animate.
var pathSlots [256]cachedPath
var pathLookup = make(map[pathBounds]uintptr, len(pathSlots))
var nextPath int

func initSmooth() {
	dcBrush, _, _ = stock.Call(18) // DC_BRUSH
	dcPen, _, _ = stock.Call(19)   // DC_PEN
	in := gdipInput{Version: 1}
	gpStart.Call(uintptr(unsafe.Pointer(&gpToken)), uintptr(unsafe.Pointer(&in)), 0)
}

func endSmooth() {
	if gpToken == 0 {
		return
	}
	for _, p := range pathSlots {
		if p.handle != 0 {
			gpDeletePath.Call(p.handle)
		}
	}
	if solidBrush != 0 {
		gpDeleteBrush.Call(solidBrush)
	}
	if solidPen != 0 {
		gpDeletePen.Call(solidPen)
	}
	gpStop.Call(gpToken)
}

func argb(c uint32) uintptr { return uintptr(0xff000000 | (c&255)<<16 | c&0xff00 | (c>>16)&255) }

func makeGraphics(dc uintptr) uintptr {
	if gpToken == 0 {
		return 0
	}
	var g uintptr
	gpGraphics.Call(dc, uintptr(unsafe.Pointer(&g)))
	if g != 0 {
		gpSmooth.Call(g, 4)
	}
	return g
}

func beginGraphics(dc, graphics uintptr) func() {
	old := gpCurrent
	gpCurrent = graphics
	if graphics == 0 {
		gpCurrent = makeGraphics(dc)
	}
	return func() {
		if graphics == 0 && gpCurrent != 0 {
			gpDeleteGraphics.Call(gpCurrent)
		}
		gpCurrent = old
	}
}

func colorBrush(color uint32) uintptr {
	if solidBrush == 0 {
		gpBrush.Call(argb(color), uintptr(unsafe.Pointer(&solidBrush)))
	} else if color != solidBrushColor {
		gpBrushColor.Call(solidBrush, argb(color))
	}
	solidBrushColor = color
	return solidBrush
}

func colorPen(color uint32, width int) uintptr {
	bits := uintptr(math.Float32bits(float32(width)))
	if solidPen == 0 {
		gpPen.Call(argb(color), bits, 2, uintptr(unsafe.Pointer(&solidPen)))
	} else {
		if color != solidPenColor {
			gpPenColor.Call(solidPen, argb(color))
		}
		if width != solidPenWidth {
			gpPenWidth.Call(solidPen, bits)
		}
	}
	solidPenColor, solidPenWidth = color, width
	return solidPen
}

func roundedPath(b pathBounds) uintptr {
	if path := pathLookup[b]; path != 0 {
		return path
	}
	var path uintptr
	gpPath.Call(0, uintptr(unsafe.Pointer(&path)))
	if path == 0 {
		return 0
	}
	if replaced := pathSlots[nextPath]; replaced.handle != 0 {
		delete(pathLookup, replaced.bounds)
		gpDeletePath.Call(replaced.handle)
	}
	// GDI+ uses 32-bit float bit patterns for these angles on Windows amd64.
	const a0, a90, a180, a270 = 0, 0x42b40000, 0x43340000, 0x43870000
	x, y, w, h, d := b.x, b.y, b.w, b.h, b.diameter
	gpArc.Call(path, x, y, d, d, a180, a90)
	gpArc.Call(path, x+w-d, y, d, d, a270, a90)
	gpArc.Call(path, x+w-d, y+h-d, d, d, a0, a90)
	gpArc.Call(path, x, y+h-d, d, d, a90, a90)
	gpClose.Call(path)
	pathSlots[nextPath] = cachedPath{b, path}
	pathLookup[b] = path
	nextPath = (nextPath + 1) % len(pathSlots)
	return path
}

func smoothShape(x, y, w, h, diam int, c, edge uint32, outlineOnly bool) bool {
	if gpCurrent == 0 || w <= 0 || h <= 0 || diam <= 0 {
		return false
	}
	xx, yy, ww, hh := scale(x), scale(y), scale(w), scale(h)
	dd := min(scale(diam), ww, hh)
	path := roundedPath(pathBounds{xx, yy, ww, hh, dd})
	if path == 0 {
		return false
	}
	if !outlineOnly {
		b := colorBrush(c)
		if b == 0 {
			return false
		}
		gpFillPath.Call(gpCurrent, b, path)
	}
	if outlineOnly || c != edge {
		p := colorPen(edge, 1)
		if p == 0 {
			return false
		}
		gpDrawPath.Call(gpCurrent, p, path)
	}
	return true
}

func smoothStroke(color uint32, width int, points []point) bool {
	if gpCurrent == 0 {
		return false
	}
	p := colorPen(color, width)
	if p == 0 {
		return false
	}
	gpLines.Call(gpCurrent, p, uintptr(unsafe.Pointer(&points[0])), uintptr(len(points)))
	return true
}
