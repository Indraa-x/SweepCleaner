//go:build windows

package main

import (
	"encoding/binary"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	dialogAccept = 1
	dialogCancel = 2
	dialogTitle  = 10
	dialogLead   = 11
	dialogBody   = 12
)

var (
	nativeDialog   = user32.NewProc("DialogBoxIndirectParamW")
	endDialog      = user32.NewProc("EndDialog")
	dialogCallback = syscall.NewCallback(appDialogProc)
	dialogKeyProc  uintptr
	dialogItem     = user32.NewProc("GetDlgItem")
	dialogMap      = user32.NewProc("MapDialogRect")
	controlID      = user32.NewProc("GetDlgCtrlID")
	dialogText     = user32.NewProc("GetWindowTextW")
)

func appDialogProc(w uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
	case 0x110: // WM_INITDIALOG
		p := baseColors(dark)
		dwmValue(w, 20, uint32(truth(dark)))
		dwmValue(w, 33, 2)
		dwmValue(w, 34, p.border)
		for _, item := range [...]struct{ id, font uintptr }{
			{dialogTitle, boldFont}, {dialogLead, font}, {dialogBody, subFont},
		} {
			child, _, _ := dialogItem.Call(w, item.id)
			if child != 0 {
				pSend.Call(child, wmSetFont, item.font, 0)
			}
		}
		for _, id := range [...]uintptr{dialogCancel, dialogAccept} {
			child, _, _ := dialogItem.Call(w, id)
			if child != 0 {
				setSubclass.Call(child, dialogKeyProc, id, w)
			}
		}
		pSend.Call(w, 0x401, lp, 0) // DM_SETDEFID
		if child, _, _ := dialogItem.Call(w, lp); child != 0 {
			setFocus.Call(child)
		}
		return 0
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0xF:
		paintAppDialog(w)
		return 1
	case 0x135, 0x138: // WM_CTLCOLORBTN, WM_CTLCOLORSTATIC
		p := baseColors(dark)
		id, _, _ := controlID.Call(lp)
		fg := p.fg
		if id == dialogBody {
			fg = p.muted
		}
		setMode.Call(wp, 1)
		setColor.Call(wp, uintptr(fg))
		brushColor.Call(wp, uintptr(p.bg))
		return dcBrush
	case 0x2B: // WM_DRAWITEM
		if lp != 0 {
			paintDialogButton((*drawItem)(unsafe.Pointer(lp)))
		}
		return 1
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

func dialogButtonKeys(h uintptr, message uint32, wp, lp, id, parent uintptr) uintptr {
	switch message {
	case 0x82:
		removeSubclass.Call(h, dialogKeyProc, id)
	case 0x14:
		return 1
	case 0x87: // WM_GETDLGCODE
		if lp != 0 && wp == 0x0d {
			return 0x2004 // DLGC_BUTTON | DLGC_WANTMESSAGE
		}
	case 0x100: // WM_KEYDOWN
		if wp == 0x0d {
			if lp&(1<<30) == 0 {
				pSend.Call(parent, wmCommand, id, h)
			}
			return 0
		}
	}
	result, _, _ := defSubclass.Call(h, uintptr(message), wp, lp)
	return result
}

func paintAppDialog(w uintptr) {
	var ps paintStruct
	dc, _, _ := begin.Call(w, uintptr(unsafe.Pointer(&ps)))
	defer end.Call(w, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer beginGraphics(dc, 0)()
	var bounds rect
	client.Call(w, uintptr(unsafe.Pointer(&bounds)))
	footer := rect{B: 33}
	dialogMap.Call(w, uintptr(unsafe.Pointer(&footer)))
	width, height := logicalSize(bounds.R), logicalSize(bounds.B)
	y := height - logicalSize(footer.B)
	p := baseColors(dark)
	fillRect(dc, 0, 0, width, height, p.bg)
	fillRect(dc, 0, y, width, height-y, p.card)
	fillRect(dc, 0, y, width, 1, p.border)
	kind := iconShield
	if cancel, _, _ := dialogItem.Call(w, dialogCancel); cancel == 0 {
		kind = iconScan
	}
	iconTile(dc, kind, 22, 16, 35, 22, p.bg, p.accent)
}

func logicalSize(pixels int32) int { return (int(pixels)*96 + dpi - 1) / dpi }

func paintDialogButton(d *drawItem) {
	p := baseColors(dark)
	dc := d.DC
	defer beginGraphics(dc, 0)()
	w, h := logicalSize(d.R.R), logicalSize(d.R.B)
	fillRect(dc, 0, 0, w, h, p.card)
	var labelBuffer [64]uint16
	dialogText.Call(d.HWND, uintptr(unsafe.Pointer(&labelBuffer[0])), uintptr(len(labelBuffer)))
	label := syscall.UTF16ToString(labelBuffer[:])
	bg, edge, fg := p.soft, p.border, p.fg
	if d.ID == dialogAccept {
		bg, edge, fg = p.accent, p.accent, p.accentText
	}
	if d.State&1 != 0 {
		bg = blend(bg, fg, .14)
	}
	rounded(dc, 1, 1, w-2, h-2, 22, bg, edge)
	setMode.Call(dc, 1)
	txt(dc, label, 0, 0, w, h, subFont, fg, 1|4|32)
	if d.State&16 != 0 {
		smoothShape(4, 4, w-8, h-8, 16, 0, blend(p.accent, fg, .35), true)
	}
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
	if dialogKeyProc == 0 {
		dialogKeyProc = syscall.NewCallback(dialogButtonKeys)
	}
	const button = 0x5001000b // WS_CHILD | WS_VISIBLE | WS_TABSTOP | BS_OWNERDRAW
	const static = 0x50000080 // WS_CHILD | WS_VISIBLE | SS_NOPREFIX
	var layout dialogTemplate
	lead, body, split := strings.Cut(message, "\n\n")
	controls, height := uint16(3), uint16(103)
	if action != "" {
		controls++
	}
	if split {
		controls++
		height = 122
	}
	layout.words(1, 0xffff)         // DLGTEMPLATEEX version and signature
	layout.dwords(0, 0, 0x82000840) // popup, clip children, centered, app font
	layout.words(controls, 0, 0, 246, height, 0, 0)
	layout.string(title)
	layout.words(10, 400, 0)
	layout.string(fontFamily)
	layout.control(static, dialogTitle, 0x82, 43, 13, 189, 16, title)
	layout.control(static, dialogLead, 0x82, 13, 38, 220, 27, lead)
	if split {
		layout.control(static, dialogBody, 0x82, 13, 58, 220, 30, body)
	}
	defaultID := uintptr(dialogAccept)
	if action == "" {
		layout.control(button, dialogAccept, 0x80, 166, height-25, 67, 17, "OK")
	} else {
		defaultID = dialogCancel
		layout.control(button, dialogCancel, 0x80, 91, height-25, 67, 17, "Cancelar")
		layout.control(button, dialogAccept, 0x80, 166, height-25, 67, 17, action)
	}
	inst, _, _ := pModule.Call(0)
	result, _, _ := nativeDialog.Call(inst, uintptr(unsafe.Pointer(&layout[0])), owner, dialogCallback, defaultID)
	return result == dialogAccept
}
