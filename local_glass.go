//go:build windows

package main

import "unsafe"

const (
	localGlassMenu    = 0x1ff0
	localGlassTimer   = 3
	wmLocalGlassFocus = 0x8003
)

var (
	localGlassEnabled  bool
	localGlassActive   bool
	localGlassExcluded bool
	localGlassFrame    dibSurface
	localGlassReduced  dibSurface
	localGlassBlurred  []uint32
	localGlassPass     []uint32
	localGlassSample   []uint32
	localGlassViewport rect
	localGlassHash     uint64
	localGlassValid    bool
	controlOrigins     [18]point
	getForeground      = user32.NewProc("GetForegroundWindow")
	screenDC           = user32.NewProc("GetDC")
	releaseScreenDC    = user32.NewProc("ReleaseDC")
	clientToScreen     = user32.NewProc("ClientToScreen")
	systemMetrics      = user32.NewProc("GetSystemMetrics")
	excludeFromCapture = user32.NewProc("SetWindowDisplayAffinity")
	setUITimer         = user32.NewProc("SetTimer")
	killUITimer        = user32.NewProc("KillTimer")
	glassStretch       = gdi32.NewProc("StretchBlt")
	glassStretchMode   = gdi32.NewProc("SetStretchBltMode")
	getSystemMenu      = user32.NewProc("GetSystemMenu")
	appendSystemMenu   = user32.NewProc("AppendMenuW")
	checkSystemMenu    = user32.NewProc("CheckMenuItem")
)

func setupGlassMenu() {
	menu, _, _ := getSystemMenu.Call(hwnd, 0)
	if menu != 0 {
		appendSystemMenu.Call(menu, 0x800, 0, 0)
		appendSystemMenu.Call(menu, 0, localGlassMenu, uintptr(unsafe.Pointer(wide("Vidro local"))))
		updateGlassMenu()
	}
}

func updateGlassMenu() {
	menu, _, _ := getSystemMenu.Call(hwnd, 0)
	var flags uintptr
	if localGlassEnabled {
		flags = 8 // MF_CHECKED
	}
	if menu != 0 {
		checkSystemMenu.Call(menu, localGlassMenu, flags)
	}
}

func toggleLocalGlass() {
	if !localGlassEnabled && !showAppDialog(hwnd, "Vidro local",
		"O SweepCleaner lê somente a área atrás da janela para desfocá-la em memória. Nenhuma imagem é salva ou enviada.\n\nCom o vidro ativo, o app pode ficar oculto em prints e gravações.", "Ativar") {
		return
	}
	localGlassEnabled = !localGlassEnabled
	updateGlassMenu()
	savePreferences()
	setNativeGlass()
	if localGlassEnabled {
		startLocalGlass()
	} else {
		stopLocalGlass()
	}
}

func startLocalGlass() {
	foreground, _, _ := getForeground.Call()
	if !localGlassEnabled || localGlassActive || hwnd == 0 || foreground != hwnd {
		return
	}
	timer, _, _ := setUITimer.Call(hwnd, localGlassTimer, 120, 0)
	localGlassActive = timer != 0
}

func stopLocalGlass() {
	if !localGlassActive {
		return
	}
	localGlassActive = false
	killUITimer.Call(hwnd, localGlassTimer)
	pauseLocalGlass()
}

func pauseLocalGlass() {
	if localGlassExcluded {
		if ok, _, _ := excludeFromCapture.Call(hwnd, 0); ok != 0 {
			localGlassExcluded = false
		}
	}
	if !localGlassValid && localGlassReduced.dc == 0 && localGlassFrame.dc == 0 {
		return
	}
	localGlassValid = false
	flushGDI.Call()
	clear(localGlassReduced.pixels)
	clear(localGlassFrame.pixels)
	clear(glassPresent.pixels)
	clear(localGlassBlurred)
	clear(localGlassPass)
	clear(localGlassSample)
	localGlassReduced.release()
	localGlassFrame.release()
	glassPresent.release()
	localGlassBlurred, localGlassPass, localGlassSample = nil, nil, nil
	invalidateGlassSurfaces()
}

func invalidateGlassSurfaces() {
	invalid.Call(hwnd, 0, 0)
	for _, c := range uiControls {
		if c.visible && c.window != 0 {
			invalid.Call(c.window, 0, 0)
		}
	}
}

func captureLocalGlass() {
	foreground, _, _ := getForeground.Call()
	if !localGlassActive || foreground != hwnd {
		stopLocalGlass()
		return
	}
	var area rect
	var origin point
	client.Call(hwnd, uintptr(unsafe.Pointer(&area)))
	clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
	width, height := area.R, area.B
	if width <= 0 || height <= 0 || !withinDesktop(origin, width, height) {
		pauseLocalGlass()
		return
	}
	if !localGlassExcluded {
		ok, _, _ := excludeFromCapture.Call(hwnd, 0x11) // WDA_EXCLUDEFROMCAPTURE
		localGlassExcluded = ok != 0
		// Give the compositor a frame before sampling the uncovered background.
		return
	}
	dc, _, _ := screenDC.Call(0)
	if dc == 0 {
		pauseLocalGlass()
		return
	}
	defer releaseScreenDC.Call(0, dc)
	sw, sh := max(1, width/5), max(1, height/5)
	if !localGlassReduced.ensure(dc, sw, sh) {
		pauseLocalGlass()
		return
	}
	glassStretchMode.Call(localGlassReduced.dc, 3) // COLORONCOLOR, before the software blur
	ok, _, _ := glassStretch.Call(localGlassReduced.dc, 0, 0, uintptr(sw), uintptr(sh), dc,
		uintptr(origin.X), uintptr(origin.Y), uintptr(width), uintptr(height), 0x00cc0020)
	if ok == 0 {
		pauseLocalGlass()
		return
	}
	flushGDI.Call()
	defer func() { clear(localGlassReduced.pixels) }()
	size := int(sw * sh)
	if len(localGlassSample) != size {
		localGlassSample = make([]uint32, size)
		localGlassPass = make([]uint32, size)
		localGlassBlurred = make([]uint32, size)
	}
	hash := uint64(14695981039346656037)
	for y := int32(0); y < sh; y++ {
		for x := int32(0); x < sw; x++ {
			c := localGlassReduced.pixels[y*localGlassReduced.w+x] & 0xffffff
			localGlassSample[y*sw+x] = c
			hash = (hash ^ uint64(c)) * 1099511628211
		}
	}
	if localGlassValid && hash == localGlassHash && area == localGlassViewport {
		clear(localGlassSample)
		return
	}
	blurPass(localGlassSample, localGlassPass, int(sw), int(sh), 4, false)
	blurPass(localGlassPass, localGlassBlurred, int(sw), int(sh), 4, true)
	blurPass(localGlassBlurred, localGlassPass, int(sw), int(sh), 4, false)
	blurPass(localGlassPass, localGlassBlurred, int(sw), int(sh), 4, true)
	clear(localGlassSample)
	clear(localGlassPass)
	if !localGlassFrame.ensure(dc, width, height) {
		pauseLocalGlass()
		return
	}
	for y := int32(0); y < sh; y++ {
		at := y * localGlassReduced.w
		copy(localGlassReduced.pixels[at:at+sw], localGlassBlurred[y*sw:(y+1)*sw])
	}
	glassStretchMode.Call(localGlassFrame.dc, 4) // HALFTONE
	ok, _, _ = glassStretch.Call(localGlassFrame.dc, 0, 0, uintptr(width), uintptr(height), localGlassReduced.dc, 0, 0, uintptr(sw), uintptr(sh), 0xCC0020)
	flushGDI.Call()
	if ok == 0 {
		pauseLocalGlass()
		return
	}
	localGlassValid = true
	localGlassViewport = area
	localGlassHash = hash
	invalidateGlassSurfaces()
}

func withinDesktop(origin point, width, height int32) bool {
	x, _, _ := systemMetrics.Call(76) // SM_XVIRTUALSCREEN
	y, _, _ := systemMetrics.Call(77)
	w, _, _ := systemMetrics.Call(78)
	h, _, _ := systemMetrics.Call(79)
	return origin.X >= int32(x) && origin.Y >= int32(y) &&
		origin.X+width <= int32(x)+int32(w) && origin.Y+height <= int32(y)+int32(h)
}

func blurPass(src, dst []uint32, width, height, radius int, vertical bool) {
	lines, length := height, width
	lineStep, step := width, 1
	if vertical {
		lines, length = width, height
		lineStep, step = 1, width
	}
	diameter := 2*radius + 1
	for line := 0; line < lines; line++ {
		base := line * lineStep
		var r, g, b int
		for j := -radius; j <= radius; j++ {
			c := src[base+min(length-1, max(0, j))*step]
			r += int(c >> 16 & 255)
			g += int(c >> 8 & 255)
			b += int(c & 255)
		}
		for j := 0; j < length; j++ {
			dst[base+j*step] = uint32(r/diameter)<<16 | uint32(g/diameter)<<8 | uint32(b/diameter)
			leaving := src[base+max(0, j-radius)*step]
			entering := src[base+min(length-1, j+radius+1)*step]
			r += int(entering>>16&255) - int(leaving>>16&255)
			g += int(entering>>8&255) - int(leaving>>8&255)
			b += int(entering&255) - int(leaving&255)
		}
	}
}

func colorOverBackdrop(color, backdrop, opacity uint32) uint32 {
	front := glassColor(color, opacity) & 0xffffff
	behind := glassColor(backdrop, 255-opacity) & 0xffffff
	return (front + behind) | 0xff000000
}
