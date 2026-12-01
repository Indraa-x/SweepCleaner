//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

const (
	normalPriority      = 0x20
	belowNormalPriority = 0x4000
	dialogProcessList   = 20
	idEfficiency        = 108
	efficiencyTimer     = 4
)

type processChoice struct {
	handle syscall.Handle
	name   string
	pid    uint32
}

var (
	activeEfficiency     processChoice
	processChoices       []processChoice
	choiceOwner          string
	efficiencyButton     uintptr
	appWindows           = user32.NewProc("EnumWindows")
	windowProcess        = user32.NewProc("GetWindowThreadProcessId")
	windowVisible        = user32.NewProc("IsWindowVisible")
	windowTitleLength    = user32.NewProc("GetWindowTextLengthW")
	shellWindow          = user32.NewProc("GetShellWindow")
	imageName            = kernel32.NewProc("QueryFullProcessImageNameW")
	getPriority          = kernel32.NewProc("GetPriorityClass")
	setPriority          = kernel32.NewProc("SetPriorityClass")
	enumProcessWindows   uintptr
	efficiencyDialogProc uintptr
)

func processOwner(h syscall.Handle) string {
	var token syscall.Token
	if syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &token) != nil {
		return ""
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return ""
	}
	sid, _ := user.User.Sid.String()
	return sid
}

func addProcessWindow(w, shell uintptr) uintptr {
	if w == shell || len(processChoices) >= 100 {
		return 1
	}
	visible, _, _ := windowVisible.Call(w)
	length, _, _ := windowTitleLength.Call(w)
	if visible == 0 || length == 0 {
		return 1
	}
	var pid uint32
	windowProcess.Call(w, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == uint32(os.Getpid()) {
		return 1
	}
	for _, existing := range processChoices {
		if existing.pid == pid {
			return 1
		}
	}
	const processSetAndQuery = 0x0200 | 0x1000 | syscall.SYNCHRONIZE
	h, err := syscall.OpenProcess(processSetAndQuery, false, pid)
	if err != nil {
		return 1
	}
	current, _, _ := getPriority.Call(uintptr(h))
	if current != normalPriority || processOwner(h) != choiceOwner {
		syscall.CloseHandle(h)
		return 1
	}
	var path [1024]uint16
	n := uint32(len(path))
	if ok, _, _ := imageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&n))); ok == 0 || n == 0 {
		syscall.CloseHandle(h)
		return 1
	}
	exe := filepath.Base(syscall.UTF16ToString(path[:n]))
	switch strings.ToLower(exe) {
	case "explorer.exe", "taskmgr.exe", "startmenuexperiencehost.exe", "shellexperiencehost.exe", "searchhost.exe", "systemsettings.exe":
		syscall.CloseHandle(h)
	default:
		processChoices = append(processChoices, processChoice{h, exe, pid})
	}
	return 1
}

func pickEfficiencyProcess(owner uintptr) processChoice {
	if enumProcessWindows == 0 {
		enumProcessWindows = syscall.NewCallback(addProcessWindow)
		efficiencyDialogProc = syscall.NewCallback(efficiencyDialog)
	}
	processChoices = nil
	me, _ := syscall.GetCurrentProcess()
	choiceOwner = processOwner(me)
	if choiceOwner != "" {
		shell, _, _ := shellWindow.Call()
		appWindows.Call(enumProcessWindows, shell)
	}
	defer func() {
		for _, choice := range processChoices {
			if choice.handle != 0 {
				syscall.CloseHandle(choice.handle)
			}
		}
		processChoices = nil
	}()
	if len(processChoices) == 0 {
		showAppDialog(owner, "Modo de eficiência", "Nenhum aplicativo compatível está aberto.", "")
		return processChoice{}
	}
	sort.Slice(processChoices, func(i, j int) bool {
		a, b := strings.ToLower(processChoices[i].name), strings.ToLower(processChoices[j].name)
		if a == b {
			return processChoices[i].pid < processChoices[j].pid
		}
		return a < b
	})
	if dialogKeyProc == 0 {
		dialogKeyProc = syscall.NewCallback(dialogButtonKeys)
	}
	var layout dialogTemplate
	layout.words(1, 0xffff)
	layout.dwords(0, 0, 0x82000840)
	layout.words(5, 0, 0, 246, 164, 0, 0)
	layout.string("Modo de eficiência")
	layout.words(10, 400, 0)
	layout.string(fontFamily)
	layout.control(0x50000080, dialogTitle, 0x82, 43, 13, 190, 16, "Modo de eficiência")
	layout.control(0x50000080, dialogBody, 0x82, 13, 36, 220, 25,
		"Escolha um app em segundo plano. Ele terá menor prioridade de CPU até você restaurá-la ou fechar o SweepCleaner.")
	layout.control(0x50a10001, dialogProcessList, 0x83, 13, 63, 220, 66, "")
	layout.control(0x5001000b, dialogCancel, 0x80, 91, 139, 67, 17, "Cancelar")
	layout.control(0x5001000b, dialogAccept, 0x80, 166, 139, 67, 17, "Aplicar")
	inst, _, _ := pModule.Call(0)
	result, _, _ := nativeDialog.Call(inst, uintptr(unsafe.Pointer(&layout[0])), owner, efficiencyDialogProc, dialogCancel)
	idx := int(result) - 100
	if idx < 0 || idx >= len(processChoices) {
		return processChoice{}
	}
	choice := processChoices[idx]
	processChoices[idx].handle = 0
	return choice
}

func efficiencyDialog(w uintptr, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x110: // WM_INITDIALOG
		list, _, _ := dialogItem.Call(w, dialogProcessList)
		for i, choice := range processChoices {
			s := fmt.Sprintf("%s  ·  PID %d", choice.name, choice.pid)
			row, _, _ := pSend.Call(list, 0x180, 0, uintptr(unsafe.Pointer(wide(s))))
			if int(row) >= 0 {
				pSend.Call(list, 0x19a, row, uintptr(i+1)) // LB_SETITEMDATA
			}
		}
	case 0x134: // WM_CTLCOLORLISTBOX
		p := baseColors(dark)
		setColor.Call(wp, uintptr(p.fg))
		setBkColor.Call(wp, uintptr(p.card))
		brushColor.Call(wp, uintptr(p.card))
		return dcBrush
	case wmCommand:
		if wp&0xffff == dialogAccept {
			list, _, _ := dialogItem.Call(w, dialogProcessList)
			selected, _, _ := pSend.Call(list, 0x188, 0, 0) // LB_GETCURSEL
			if int(selected) >= 0 {
				index, _, _ := pSend.Call(list, 0x199, selected, 0) // LB_GETITEMDATA
				if index > 0 && index <= uintptr(len(processChoices)) {
					endDialog.Call(w, index+99)
					return 1
				}
			}
			setFocus.Call(list)
			return 1
		}
	}
	return appDialogProc(w, m, wp, lp)
}

func applyEfficiency(choice processChoice) bool {
	current, _, _ := getPriority.Call(uintptr(choice.handle))
	if current != normalPriority {
		return false
	}
	ok, _, _ := setPriority.Call(uintptr(choice.handle), belowNormalPriority)
	return ok != 0
}

func restoreEfficiency() bool {
	if activeEfficiency.handle == 0 {
		return true
	}
	h := uintptr(activeEfficiency.handle)
	if processFinished() {
		clearEfficiency()
		return true
	}
	current, _, _ := getPriority.Call(h)
	switch current {
	case 0:
		if !processFinished() {
			return false
		}
	case belowNormalPriority:
		if ok, _, _ := setPriority.Call(h, normalPriority); ok == 0 && !processFinished() {
			return false
		}
	}
	clearEfficiency()
	return true
}

func processFinished() bool {
	state, err := syscall.WaitForSingleObject(activeEfficiency.handle, 0)
	return err == nil && state == syscall.WAIT_OBJECT_0
}

func clearEfficiency() {
	syscall.CloseHandle(activeEfficiency.handle)
	activeEfficiency = processChoice{}
	if hwnd != 0 {
		killUITimer.Call(hwnd, efficiencyTimer)
		invalidateEfficiency()
	}
}

func refreshEfficiency() {
	if activeEfficiency.handle != 0 && processFinished() {
		clearEfficiency()
	}
}

func invalidateEfficiency() {
	if page == 2 {
		invalidateParent(drawBody)
		invalidateControl(controlIndex(idEfficiency))
	}
}

func changeEfficiency() {
	if page != 2 || busy {
		return
	}
	refreshEfficiency()
	if activeEfficiency.handle != 0 {
		if !showAppDialog(hwnd, "Modo de eficiência", "Restaurar a prioridade de "+activeEfficiency.name+"?", "Restaurar") {
			return
		}
		if !restoreEfficiency() {
			showAppDialog(hwnd, "Modo de eficiência", "O Windows não permitiu restaurar a prioridade. Tente novamente.", "")
		}
	} else {
		choice := pickEfficiencyProcess(hwnd)
		if choice.handle == 0 {
			return
		}
		if !applyEfficiency(choice) {
			syscall.CloseHandle(choice.handle)
			showAppDialog(hwnd, "Modo de eficiência", "O Windows não permitiu mudar a prioridade desse processo.", "")
			return
		}
		activeEfficiency = choice
		if timer, _, _ := setUITimer.Call(hwnd, efficiencyTimer, 500, 0); timer == 0 {
			message := "O Windows não iniciou o monitoramento. A prioridade foi restaurada."
			if !restoreEfficiency() {
				message = "O Windows não iniciou o monitoramento. Use Restaurar prioridade para desfazer a mudança."
			}
			showAppDialog(hwnd, "Modo de eficiência", message, "")
		}
	}
	invalidateEfficiency()
}
