//go:build windows

package main

import (
	_ "embed"
	"unsafe"
)

//go:embed fonts/Inter-Regular.ttf
var interRegular []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemibold []byte

//go:embed fonts/LICENSE.txt
var interLicense string

var (
	addFontMemory    = gdi32.NewProc("AddFontMemResourceEx")
	removeFontMemory = gdi32.NewProc("RemoveFontMemResourceEx")
	fontFamily       = "Segoe UI"
	fontResources    [2]uintptr
)

func loadAppFonts() {
	for i, data := range [2][]byte{interRegular, interSemibold} {
		var loaded uint32
		fontResources[i], _, _ = addFontMemory.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, uintptr(unsafe.Pointer(&loaded)))
	}
	if fontResources[0] != 0 && fontResources[1] != 0 {
		fontFamily = "Inter"
	}
}

func releaseAppFonts() {
	for _, f := range [...]uintptr{font, subFont, titleFont, boldFont, bigFont} {
		if f != 0 {
			deleteObj.Call(f)
		}
	}
	for _, handle := range fontResources {
		if handle != 0 {
			removeFontMemory.Call(handle)
		}
	}
}

func makeFont(size, weight int) uintptr {
	family := fontFamily
	if family == "Inter" && weight == 600 {
		family = "Inter SemiBold"
	}
	f, _, _ := pFont.Call(uintptr(-int32(size*dpi/96)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(family))))
	return f
}
