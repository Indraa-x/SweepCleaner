//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const (
	dwmCaptionColor    = 35
	dwmSystemBackdrop  = 38
	dwmRedirectedAlpha = 39
	dwmBackdropNone    = 1
	dwmBackdropAcrylic = 3
)

var (
	nativeGlass  bool
	glassPresent dibSurface
	dibSection   = gdi32.NewProc("CreateDIBSection")
	flushGDI     = gdi32.NewProc("GdiFlush")
	extendGlass  = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmExtendFrameIntoClientArea")
)

func systemTransparency() bool {
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wide(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`), 0, syscall.KEY_QUERY_VALUE, &key) != nil {
		return false
	}
	defer syscall.RegCloseKey(key)
	var value, kind uint32
	size := uint32(4)
	return syscall.RegQueryValueEx(key, wide("EnableTransparency"), nil, &kind, (*byte)(unsafe.Pointer(&value)), &size) == nil && kind == syscall.REG_DWORD && value != 0
}

func dwmValue(window, attribute uintptr, value uint32) bool {
	status, _, _ := dwm.Call(window, attribute, uintptr(unsafe.Pointer(&value)), 4)
	return int32(status) >= 0
}

func setNativeGlass() {
	var margins [4]int32
	enabled := false
	if systemTransparency() && !localGlassEnabled {
		margins = [4]int32{-1, -1, -1, -1}
		status, _, _ := extendGlass.Call(hwnd, uintptr(unsafe.Pointer(&margins[0])))
		enabled = int32(status) >= 0 &&
			dwmValue(hwnd, dwmSystemBackdrop, dwmBackdropAcrylic) &&
			dwmValue(hwnd, dwmRedirectedAlpha, 1)
	}
	if enabled {
		dwmValue(hwnd, dwmCaptionColor, 0xffffffff)
	} else {
		margins = [4]int32{}
		extendGlass.Call(hwnd, uintptr(unsafe.Pointer(&margins[0])))
		dwmValue(hwnd, dwmRedirectedAlpha, 0)
		dwmValue(hwnd, dwmSystemBackdrop, dwmBackdropNone)
		dwmValue(hwnd, dwmCaptionColor, baseColors(dark).bg)
	}
	if nativeGlass != enabled {
		nativeGlass = enabled
		parentDirty = drawAll
		invalid.Call(hwnd, 0, 0)
		for i := range uiControls {
			invalidateControl(i)
		}
	}
}

type dibSurface struct {
	dc, bitmap, old uintptr
	pixels          []uint32
	w, h            int32
}

func newDIB(dc uintptr, width, height int32) (uintptr, []uint32) {
	header := [10]uint32{40, uint32(width), uint32(-height), 1 | 32<<16}
	var pixels *uint32
	bitmap, _, _ := dibSection.Call(dc, uintptr(unsafe.Pointer(&header[0])), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 || pixels == nil {
		return 0, nil
	}
	return bitmap, unsafe.Slice(pixels, int(width)*int(height))
}

func (s *dibSurface) release() {
	if s.old != 0 {
		selectObj.Call(s.dc, s.old)
	}
	if s.bitmap != 0 {
		deleteObj.Call(s.bitmap)
	}
	if s.dc != 0 {
		delDC.Call(s.dc)
	}
	*s = dibSurface{}
}

func (s *dibSurface) ensure(dc uintptr, width, height int32) bool {
	if s.dc != 0 && s.w >= width && s.h >= height {
		return true
	}
	width, height = max(s.w, width), max(s.h, height)
	s.release()
	s.dc, _, _ = memDC.Call(dc)
	if s.dc != 0 {
		s.bitmap, s.pixels = newDIB(dc, width, height)
		if s.bitmap != 0 {
			s.old, _, _ = selectObj.Call(s.dc, s.bitmap)
			if s.old != 0 && s.old != ^uintptr(0) {
				s.w, s.h = width, height
				return true
			}
			s.old = 0
		}
	}
	s.release()
	return false
}

func dibRGB(color uint32) uint32 { return color&0xff<<16 | color&0xff00 | color>>16&0xff }

// Win32 drawing writes RGB, so supply premultiplied opacity explicitly before
// presenting it to DWM. Text, glyphs and accent controls retain their contrast.
func presentUI(dc uintptr, source *frameBuffer, area rect, origin point) {
	local := localGlassValid && area.L+origin.X >= 0 && area.T+origin.Y >= 0 &&
		area.R+origin.X <= localGlassViewport.R && area.B+origin.Y <= localGlassViewport.B
	if (!nativeGlass && !local) || len(source.pixels) == 0 {
		blitRect(dc, source.dc, area)
		return
	}
	width, height := area.R-area.L, area.B-area.T
	if width <= 0 || height <= 0 || !glassPresent.ensure(dc, width, height) {
		blitRect(dc, source.dc, area)
		return
	}
	flushGDI.Call()
	p := colors()
	content := contentColors(p)
	back, card, sidebar := dibRGB(p.bg), dibRGB(content.card), dibRGB(p.sidebar)
	cardColor := dibRGB(p.card)
	for y := int32(0); y < height; y++ {
		start := (y+area.T)*source.w + area.L
		in := source.pixels[start : start+width]
		out := glassPresent.pixels[y*glassPresent.w : y*glassPresent.w+width]
		if local {
			at := (y+area.T+origin.Y)*localGlassFrame.w + area.L + origin.X
			backdrop := localGlassFrame.pixels[at : at+width]
			baseOpacity, cardOpacity := uint32(196), uint32(225)
			if dark {
				baseOpacity, cardOpacity = 175, 209
			}
			for x, color := range in {
				c := color & 0xffffff
				switch c {
				case back, sidebar:
					out[x] = colorOverBackdrop(c, backdrop[x], baseOpacity)
				case card, cardColor:
					out[x] = colorOverBackdrop(c, backdrop[x], cardOpacity)
				default:
					out[x] = c | 0xff000000
				}
			}
			continue
		}
		for x, color := range in {
			c := color & 0xffffff
			switch c {
			case back, sidebar:
				out[x] = glassColor(c, 68)
			case card, cardColor:
				out[x] = glassColor(c, 184)
			default:
				out[x] = c | 0xff000000
			}
		}
	}
	bitBlt.Call(dc, uintptr(area.L), uintptr(area.T), uintptr(width), uintptr(height), glassPresent.dc, 0, 0, 0xCC0020)
}

func glassColor(c, opacity uint32) uint32 {
	r := ((c>>16&255)*opacity + 127) / 255
	g := ((c>>8&255)*opacity + 127) / 255
	b := ((c&255)*opacity + 127) / 255
	return opacity<<24 | r<<16 | g<<8 | b
}
