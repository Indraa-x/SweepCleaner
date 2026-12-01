//go:build windows

package main

import "unsafe"

const (
	mainWindowStyle = 0x02ca0000
	clientWidth     = 700 + railWidth
	clientHeight    = 640
)

func fitMainWindow(work rect) (x, y, width, height uintptr) {
	var frame rect
	pAdjust.Call(uintptr(unsafe.Pointer(&frame)), mainWindowStyle, 0, 0)
	borderWidth, borderHeight := frame.R-frame.L, frame.B-frame.T
	x, y = 0x80000000, 0x80000000 // CW_USEDEFAULT
	if work.R > work.L && work.B > work.T {
		availableWidth := int(work.R - work.L - borderWidth)
		availableHeight := int(work.B - work.T - borderHeight)
		dpi = max(1, min(dpi, availableWidth*96/clientWidth, availableHeight*96/clientHeight))
		x = uintptr(work.L + (work.R-work.L-int32(scale(clientWidth))-borderWidth)/2)
		y = uintptr(work.T + (work.B-work.T-int32(scale(clientHeight))-borderHeight)/2)
	}
	return x, y, scale(clientWidth) + uintptr(borderWidth), scale(clientHeight) + uintptr(borderHeight)
}

func mainWindowBounds() (x, y, width, height uintptr) {
	var work rect
	spi.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0) // SPI_GETWORKAREA
	return fitMainWindow(work)
}
