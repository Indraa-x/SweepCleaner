//go:build windows

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"unsafe"
)

const (
	idAutoScan = 105
	idRemember = 106
	idReset    = 107
)

var autoScanButton, rememberButton, resetButton uintptr
var themeMode int // 0 system, 1 light, 2 dark
var autoScan, rememberSelection bool
var settingsError bool
var settingSwitch [3]float64
var defaultSelection = [5]bool{true, true, true, true, false}

type preferences struct {
	Theme             int     `json:"theme"`
	ReduceMotion      bool    `json:"reduce_motion"`
	AutoScan          bool    `json:"auto_scan"`
	RememberSelection bool    `json:"remember_selection"`
	Selected          [5]bool `json:"selected"`
}

func settingsPath() string {
	d, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(d) {
		return ""
	}
	return filepath.Join(d, "SweepCleaner", "preferences.json")
}
func effectiveTheme() bool {
	if themeMode == 0 {
		return systemDark()
	}
	return themeMode == 2
}
func loadPreferences() {
	path := settingsPath()
	if path != "" {
		b, e := os.ReadFile(path)
		if e == nil {
			var v preferences
			if json.Unmarshal(b, &v) == nil && v.Theme >= 0 && v.Theme <= 2 {
				themeMode = v.Theme
				reduceMotion = v.ReduceMotion
				autoScan = v.AutoScan
				rememberSelection = v.RememberSelection
				if rememberSelection {
					selected = v.Selected
				}
			}
		}
	}
	dark = effectiveTheme()
	settingSwitch = [3]float64{truth(reduceMotion), truth(autoScan), truth(rememberSelection)}
}
func savePreferences() {
	settingsError = true
	path := settingsPath()
	if path == "" {
		return
	}
	v := preferences{themeMode, reduceMotion, autoScan, rememberSelection, defaultSelection}
	if rememberSelection {
		v.Selected = selected
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(path), "prefs-*.tmp")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil || ce != nil {
		return
	}
	if os.Rename(f.Name(), path) != nil {
		return
	}
	settingsError = false
}
func changeSettings(id int) {
	if busy || page != 4 {
		return
	}
	switch id {
	case 103:
		themeMode = (themeMode + 1) % 3
	case idMotion:
		reduceMotion = !reduceMotion
	case idAutoScan:
		autoScan = !autoScan
	case idRemember:
		rememberSelection = !rememberSelection
	case idReset:
		q := "Restaurar tema, movimento e preferências de análise? Nenhum arquivo de cache será excluído."
		v, _, _ := pMessage.Call(hwnd, uintptr(unsafe.Pointer(wide(q))), uintptr(unsafe.Pointer(wide("Restaurar padrões"))), 0x34|0x100)
		if v != 6 {
			return
		}
		themeMode = 0
		reduceMotion = false
		autoScan = false
		rememberSelection = false
		selected = defaultSelection
	}
	if next := effectiveTheme(); next != dark {
		dark = next
		applyTheme()
	}
	readMotionSetting()
	savePreferences()
	invalidateParent(drawDetail)
	invalidateControl(controlIndex(103))
	refresh()
}
func createSettingsControls() {
	themeButton = control("BUTTON", "Tema: alternar entre sistema, claro e escuro", wsTab|0xB, railWidth+44, 130, 612, 56, 103, font)
	motionButton = control("BUTTON", "Reduzir movimento", wsTab|0xB, railWidth+44, 188, 612, 56, idMotion, font)
	autoScanButton = control("BUTTON", "Analisar ao abrir", wsTab|0xB, railWidth+44, 292, 612, 56, idAutoScan, font)
	rememberButton = control("BUTTON", "Lembrar seleção", wsTab|0xB, railWidth+44, 350, 612, 56, idRemember, font)
	resetButton = control("BUTTON", "Restaurar padrões", wsTab|0xB, railWidth+44, 514, 612, 48, idReset, font)
}
func renderSettings(dc uintptr, p palette) {
	txt(dc, "APARÊNCIA", 36, 104, 620, 22, smallFont, p.muted, 0)
	rounded(dc, 32, 126, 636, 122, 30, p.card, p.card)
	fillRect(dc, 94, 186, 548, 1, p.border)
	txt(dc, "PREFERÊNCIAS DE LIMPEZA", 36, 266, 620, 22, smallFont, p.muted, 0)
	rounded(dc, 32, 288, 636, 122, 30, p.card, p.card)
	fillRect(dc, 94, 348, 548, 1, p.border)
	rounded(dc, 32, 428, 636, 72, 26, p.card, p.card)
	rounded(dc, 46, 445, 36, 36, 18, p.soft, p.soft)
	// shield with a check
	stroke(dc, p.muted, 2, 64, 451, 74, 455, 73, 466, 64, 475, 55, 466, 54, 455, 64, 451)
	stroke(dc, p.muted, 2, 59, 462, 63, 466, 69, 459)
	txt(dc, "Privacidade e segurança", 94, 439, 540, 24, boldFont, p.fg, 0)
	txt(dc, "Análise local. Exclusão somente após sua confirmação.", 94, 466, 550, 22, smallFont, p.muted, 0)
	rounded(dc, 32, 510, 636, 56, 26, p.card, p.card)
	renderSettingsDetail(dc, p)
	txt(dc, "SweepCleaner  •  6.7", 36, 605, 630, 24, smallFont, p.muted, 0)
}
func renderSettingsDetail(dc uintptr, p palette) {
	fillRect(dc, 36, 578, 630, 23, p.bg)
	status := "Preferências salvas neste dispositivo."
	if settingsError {
		status = "Não foi possível salvar as preferências no disco."
	}
	txt(dc, status, 36, 578, 630, 23, smallFont, p.muted, 0)
}
func settingsControl(id int) bool {
	return id == 103 || id == idMotion || id == idAutoScan || id == idRemember || id == idReset
}
func renderSettingsControl(d *drawItem, w, h int, p palette, hover, press float64, focus bool) {
	id := int(d.ID)
	dc := d.DC
	fillRect(dc, 0, 0, w, h, p.card)
	bg := blend(p.card, p.hover, math.Max(hover*.7, press*.85))
	rounded(dc, 0, 1, w, h-2, 18, bg, bg)
	var label, desc string
	kind := 0
	toggle := -1
	switch id {
	case 103:
		label = "Tema"
		desc = "Sistema, claro ou escuro"
		kind = 0
	case idMotion:
		label = "Reduzir movimento"
		desc = "Desativa as animações do aplicativo"
		kind = 1
		toggle = 0
	case idAutoScan:
		label = "Analisar ao abrir"
		desc = "Verifica os caches ao iniciar o SweepCleaner"
		kind = 2
		toggle = 1
	case idRemember:
		label = "Lembrar seleção"
		desc = "Mantém as categorias escolhidas entre sessões"
		kind = 3
		toggle = 2
	case idReset:
		label = "Restaurar padrões"
		kind = 4
	}
	y := (h - 34) / 2
	rounded(dc, 3, y, 34, 34, 16, p.soft, p.soft)
	x := 8
	yy := y + 5
	switch kind {
	case 0:
		rounded(dc, x+2, yy+2, 20, 15, 5, p.muted, p.muted)
		rounded(dc, x+4, yy+4, 16, 11, 3, p.soft, p.soft)
		stroke(dc, p.muted, 2, x+12, yy+17, x+12, yy+22, x+6, yy+22, x+18, yy+22)
	case 1:
		stroke(dc, p.muted, 2, x+1, yy+8, x+7, yy+8, x+11, yy+3, x+15, yy+18, x+19, yy+12, x+23, yy+12)
	case 2:
		stroke(dc, p.muted, 2, x+12, yy+1, x+12, yy+13, x+20, yy+17)
		rounded(dc, x+1, yy+1, 22, 22, 22, p.muted, p.muted)
		rounded(dc, x+3, yy+3, 18, 18, 18, p.soft, p.soft)
		stroke(dc, p.muted, 2, x+12, yy+6, x+12, yy+12, x+17, yy+15)
	case 3:
		stroke(dc, p.muted, 2, x+5, yy+3, x+19, yy+3, x+19, yy+22, x+12, yy+17, x+5, yy+22, x+5, yy+3)
	case 4:
		stroke(dc, p.muted, 2, x+4, yy+8, x+4, yy+3, x+9, yy+3)
		stroke(dc, p.muted, 2, x+4, yy+8, x+9, yy+5, x+16, yy+5, x+21, yy+10, x+21, yy+16, x+16, yy+21, x+8, yy+21, x+4, yy+17)
	}
	if desc == "" {
		txt(dc, label, 50, 0, w-100, h, font, p.fg, 4|32)
	} else {
		txt(dc, label, 50, 5, w-212, 24, boldFont, p.fg, 0)
		txt(dc, desc, 50, 29, w-212, 23, smallFont, p.muted, 0)
	}
	if toggle >= 0 {
		v := settingSwitch[toggle]
		track := blend(p.soft, p.accent, v)
		rounded(dc, w-58, (h-26)/2, 46, 26, 26, track, track)
		thumb := blend(p.bg, rgb(255, 255, 255), reveal())
		stretch := int(math.Round(press * 3))
		rounded(dc, w-55+int(math.Round(v*float64(20-stretch))), (h-20)/2, 20+stretch, 20, 20, thumb, thumb)
	} else if id == 103 {
		label := []string{"Sistema", "Claro", "Escuro"}[themeMode]
		rounded(dc, w-146, (h-34)/2, 134, 34, 34, p.soft, p.soft)
		txt(dc, label, w-141, 0, 105, h, subFont, p.fg, 1|4|32)
		stroke(dc, p.muted, 2, w-33, h/2-3, w-28, h/2+2, w-23, h/2-3)
	} else {
		stroke(dc, p.muted, 2, w-25, h/2-5, w-20, h/2, w-25, h/2+5)
	}
	if focus {
		roundedFocus(dc, w, h, p.accent)
	}
}
