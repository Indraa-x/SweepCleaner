//go:build windows

package main

import (
	"encoding/binary"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	dialogAccept = 1
	dialogCancel = 2
)

var (
	nativeDialog   = user32.NewProc("DialogBoxIndirectParamW")
	endDialog      = user32.NewProc("EndDialog")
	dialogCallback = syscall.NewCallback(appDialogProc)
)

func appDialogProc(w uintptr, message uint32, wp, _ uintptr) uintptr {
	switch message {
	case 0x110: // WM_INITDIALOG
		applyWindowGlass(w)
		return 1
	case 0x14: // WM_ERASEBKGND
		paintDialogGlass(w, wp)
		return 1
	case 0x138: // WM_CTLCOLORSTATIC
		setMode.Call(wp, 1)
		setColor.Call(wp, uintptr(baseColors(dark).fg))
		nullBrush, _, _ := stock.Call(5)
		return nullBrush
	case wmCommand:
		id := wp & 0xffff
		if id == dialogAccept || id == dialogCancel {
			endDialog.Call(w, id)
			return 1
		}
	case wmClose:
		endDialog.Call(w, dialogCancel)
		return 1
	}
	return 0
}

func paintDialogGlass(window, dc uintptr) {
	var bounds rect
	client.Call(window, uintptr(unsafe.Pointer(&bounds)))
	width := (int(bounds.R)*96 + dpi - 1) / dpi
	height := (int(bounds.B)*96 + dpi - 1) / dpi
	if width > sceneWidth || height > sceneHeight {
		fillRect(dc, 0, 0, width, height, baseColors(dark).card)
		return
	}
	old := glassOrigin
	glassOrigin = point{int32((sceneWidth - width) / 2), int32((sceneHeight - height) / 2)}
	defer func() { glassOrigin = old }()
	p := colors()
	glassCanvas(dc, 0, 0, width, height, p.bg)
	glass(dc, 0, 0, width, height, 0, frostedSurface, p.card)
}

type dialogTemplate []byte

func (b *dialogTemplate) words(values ...uint16) {
	for _, value := range values {
		*b = binary.LittleEndian.AppendUint16(*b, value)
	}
}

func (b *dialogTemplate) dwords(values ...uint32) {
	for _, value := range values {
		*b = binary.LittleEndian.AppendUint32(*b, value)
	}
}

func (b *dialogTemplate) string(s string) {
	b.words(utf16.Encode([]rune(s))...)
	b.words(0)
}

func (b *dialogTemplate) control(style, id uint32, class, x, y, w, h uint16, text string) {
	if len(*b)%4 != 0 {
		b.words(0)
	}
	b.dwords(0, 0, style)
	b.words(x, y, w, h)
	b.dwords(id)
	b.words(0xffff, class)
	b.string(text)
	b.words(0)
}

func showAppDialog(owner uintptr, title, message, action string) bool {
	const button = 0x50010000 // WS_CHILD | WS_VISIBLE | WS_TABSTOP
	const static = 0x50000080 // WS_CHILD | WS_VISIBLE | SS_NOPREFIX
	var layout dialogTemplate
	controls, height := uint16(3), uint16(112)
	if action == "" {
		controls, height = 2, 66
	}
	layout.words(1, 0xffff)         // DLGTEMPLATEEX version and signature
	layout.dwords(0, 0, 0x80c808c0) // modal frame, centered, custom font
	layout.words(controls, 0, 0, 264, height, 0, 0)
	layout.string(title)
	layout.words(10, 400, 0)
	layout.string(fontFamily)
	layout.control(static, 0xffffffff, 0x82, 12, 12, 240, height-41, message)
	if action == "" {
		layout.control(button|1, dialogAccept, 0x80, 190, height-23, 62, 14, "OK")
	} else {
		// Put Cancel first in tab order and keep it the default for destructive actions.
		layout.control(button|1, dialogCancel, 0x80, 118, height-23, 64, 14, "Cancelar")
		layout.control(button, dialogAccept, 0x80, 188, height-23, 64, 14, action)
	}
	inst, _, _ := pModule.Call(0)
	result, _, _ := nativeDialog.Call(inst, uintptr(unsafe.Pointer(&layout[0])), owner, dialogCallback, 0)
	return result == dialogAccept
}
