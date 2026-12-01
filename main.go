//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	kernel32   = syscall.NewLazyDLL("kernel32.dll")
	gdi32      = syscall.NewLazyDLL("gdi32.dll")
	pCreate    = user32.NewProc("CreateWindowExW")
	pDef       = user32.NewProc("DefWindowProcW")
	pRegister  = user32.NewProc("RegisterClassExW")
	pGet       = user32.NewProc("GetMessageW")
	pTranslate = user32.NewProc("TranslateMessage")
	pDispatch  = user32.NewProc("DispatchMessageW")
	pShow      = user32.NewProc("ShowWindow")
	pUpdate    = user32.NewProc("UpdateWindow")
	pQuit      = user32.NewProc("PostQuitMessage")
	pSend      = user32.NewProc("SendMessageW")
	pSetText   = user32.NewProc("SetWindowTextW")
	pEnable    = user32.NewProc("EnableWindow")
	pDPI       = user32.NewProc("SetProcessDPIAware")
	pGetDPI    = user32.NewProc("GetDpiForSystem")
	pIcon      = user32.NewProc("LoadIconW")
	pLoadImage = user32.NewProc("LoadImageW")
	pCursor    = user32.NewProc("LoadCursorW")
	pDestroy   = user32.NewProc("DestroyWindow")
	pFont      = gdi32.NewProc("CreateFontW")
	pModule    = kernel32.NewProc("GetModuleHandleW")
	pAdjust    = user32.NewProc("AdjustWindowRectEx")
	pDialog    = user32.NewProc("IsDialogMessageW")
)

const (
	wmDestroy       = 2
	wmClose         = 0x10
	wmCommand       = 0x111
	wmMotionFrame   = 0x8001
	wmOperationDone = 0x8002
	wmSetFont       = 0x30
	wmSetIcon       = 0x80
	wsChild         = 0x40000000
	wsVisible       = 0x10000000
	wsTab           = 0x10000
	bmGetCheck      = 0xf0
	bmSetCheck      = 0xf1
	bstChecked      = 1
	idScan          = 101
	idClean         = 102
	idCheck         = 200
)

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type msg struct {
	Hwnd           uintptr
	Message        uint32
	Wparam, Lparam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type wndclass struct {
	Size, Style                                                uint32
	Proc                                                       uintptr
	ClsExtra, WndExtra                                         int32
	Instance, Icon, Cursor, Background, Menu, Class, SmallIcon uintptr
}
type category struct{ name, desc string }

var cats = []category{
	{"Navegadores", "Chrome, Edge, Brave, Vivaldi, Opera e Firefox"},
	{"Shaders do Windows", "Cache DirectX do usuário (D3DSCache)"},
	{"Shaders de vídeo", "Caches gráficos NVIDIA, AMD e Intel"},
	{"Aplicativos", "Discord, Discord PTB e Canary"},
	{"Temporários antigos", "Arquivos em Temp sem alteração há pelo menos 7 dias"},
}

type target struct {
	path string
	cat  int
	old  bool
}
type candidate struct {
	path string
	info fs.FileInfo
	root target
}
type result struct {
	scan                     bool
	files                    []candidate
	sizes                    [5]int64
	counts                   [5]int
	freed                    int64
	removed, skipped, errors int
}

var (
	hwnd, scanButton, cleanButton, themeButton             uintptr
	checks                                                 [5]uintptr
	font, titleFont, subFont, boldFont, bigFont, smallFont uintptr
	dpi                                                    = 96
	busy, scanned, dark                                    bool
	lastClean                                              bool
	lastFreed                                              int64
	selected                                               = [5]bool{true, true, true, true, false}
	sizes                                                  [5]int64
	counts                                                 [5]int
	selectedFiles                                          int
	headline                                               = "Pronto para analisar"
	appName                                                = "SweepCleaner"
	detail                                                 = "Selecione as categorias e inicie uma análise."
	snapshot                                               []candidate
	responses                                              = make(chan result, 1)
)

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

var brandIcon uintptr
var drawIcon = user32.NewProc("DrawIconEx")

func loadResourceIcon(inst uintptr, cx, cy int) uintptr {
	v, _, _ := pLoadImage.Call(inst, 101, 1, uintptr(cx), uintptr(cy), 0)
	return v
}
func scale(v int) uintptr         { return uintptr(v * dpi / 96) }
func setText(h uintptr, s string) { pSetText.Call(h, uintptr(unsafe.Pointer(wide(s)))) }
func enable(h uintptr, b bool) {
	var n uintptr
	if b {
		n = 1
	}
	pEnable.Call(h, n)
}
func enableControl(i int, enabled bool) {
	c := &uiControls[i]
	if c.window == 0 || c.enabled == enabled {
		return
	}
	c.enabled = enabled
	if !enabled {
		c.pressed = false
	}
	enable(c.window, enabled)
	invalidateControl(i)
}
func control(class, text string, style uintptr, x, y, w, h, id int, f uintptr) uintptr {
	controlOrigins[controlIndex(id)] = point{int32(x), int32(y)}
	const clipSiblings = 0x04000000
	r, _, _ := pCreate.Call(0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), style|wsChild|wsVisible|clipSiblings, scale(x), scale(y), scale(w), scale(h), hwnd, uintptr(id), 0, 0)
	pSend.Call(r, wmSetFont, f, 1)
	return r
}
func format(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	if n < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
}
func selection() [5]bool { return selected }
func refresh() {
	count := 0
	for i, n := range counts {
		if chosen(i) {
			count += n
		}
	}
	enableControl(controlIndex(idClean), !busy && scanned && count > 0)
	if count != selectedFiles {
		selectedFiles = count
		invalidateParent(drawSummary)
	}
	enableControl(controlIndex(idScan), !busy)
	enableControl(controlIndex(idEfficiency), !busy)
	for i := range checks {
		enableControl(i, !busy)
	}
	for i := range navButtons {
		enableControl(controlIndex(idNav+i), !busy)
	}
	syncSummary()
	wakeMotion()
}
func createUI() {
	font = makeFont(15, 400)
	subFont = makeFont(13, 400)
	titleFont = makeFont(34, 600)
	boldFont = makeFont(16, 600)
	bigFont = makeFont(48, 600)
	smallFont = subFont
	for i, n := range pages {
		y := 112 + i*72
		if i == 4 {
			y = 552
		}
		navButtons[i] = control("BUTTON", n, wsTab|0xB, railPadding, y, railWidth-2*railPadding, 64, idNav+i, smallFont)
	}
	for i, c := range cats {
		checks[i] = control("BUTTON", c.name, wsTab|0xB, railWidth+32, 286+i*54, 636, 50, idCheck+i, font)
	}
	scanButton = control("BUTTON", "Analisar caches", wsTab|0xB, railWidth+337, 593, 142, 40, idScan, font)
	cleanButton = control("BUTTON", "Limpar selecionados", wsTab|0xB, railWidth+489, 593, 179, 40, idClean, font)
	efficiencyButton = control("BUTTON", "Gerenciar eficiência", wsTab|0xB, railWidth+481, 434, 166, 40, idEfficiency, font)
	createSettingsControls()
	registerMotionControls()
	navActive[0] = 1
	layoutPage()
	applyTheme()
	refresh()
	initMotion()
}
func runOperation(job func() result) {
	h := hwnd
	go func() {
		responses <- job()
		pPost.Call(h, wmOperationDone, 0, 0)
	}()
}
func startScan() {
	if busy || page == 4 {
		return
	}
	busy = true
	lastClean = false
	scanned = false
	snapshot = nil
	sizes = [5]int64{}
	counts = [5]int{}
	headline = "Analisando..."
	detail = "Verificando as pastas de cache conhecidas."
	refresh()
	runOperation(scan)
}
func startClean() {
	if busy || !scanned || page == 4 {
		return
	}
	var list []candidate
	var bytes int64
	for _, f := range snapshot {
		if chosen(f.root.cat) {
			list = append(list, f)
			bytes += f.info.Size()
		}
	}
	if len(list) == 0 {
		return
	}
	q := fmt.Sprintf("Remover %d arquivos de cache (%s estimados)?\n\nFeche os aplicativos antes de continuar. Arquivos bloqueados ou alterados serão ignorados. A exclusão é permanente.", len(list), format(bytes))
	if !showAppDialog(hwnd, "Confirmar limpeza", q, "Limpar") {
		return
	}
	busy = true
	headline = "Limpando..."
	detail = "Removendo somente os arquivos selecionados."
	refresh()
	runOperation(func() result { return clean(list) })
}
func finish(r result) {
	busy = false
	if r.scan {
		scanned = true
		snapshot = r.files
		sizes = r.sizes
		counts = r.counts
		headline = "Análise concluída"
		lastClean = false
		if r.errors == 0 {
			detail = ""
		} else {
			detail = fmt.Sprintf("Análise concluída • %d ocorrências ignoradas.", r.errors)
		}
	} else {
		scanned = false
		snapshot = nil
		sizes = [5]int64{}
		counts = [5]int{}
		lastClean = true
		lastFreed = r.freed
		headline = "Limpeza concluída"
		detail = fmt.Sprintf("%d arquivos removidos • %d ignorados. Analise novamente.", r.removed, r.skipped)
	}
	refresh()
}
func proc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0xF:
		paint(h)
		return 0
	case 0x14:
		return 1
	case 0x135: // WM_CTLCOLORBTN
		brushColor.Call(w, uintptr(colors().bg))
		return dcBrush
	case 0x2B:
		drawControl((*drawItem)(unsafe.Pointer(l)))
		return 1
	case wmCommand:
		if w>>16 == 0 && l != 0 {
			clickFeedback(int(w & 0xffff))
		}
		switch int(w & 0xffff) {
		case idNav, idNav + 1, idNav + 2, idNav + 3, idNav + 4:
			navigate(int(w&0xffff) - idNav)
		case 103, idMotion, idAutoScan, idRemember, idReset:
			changeSettings(int(w & 0xffff))
		case idScan:
			startScan()
		case idClean:
			startClean()
		case idEfficiency:
			changeEfficiency()
		default:
			i := int(w&0xffff) - idCheck
			if i >= 0 && i < 5 && !busy && inPage(page, i) {
				selected[i] = !selected[i]
				if rememberSelection {
					savePreferences()
				}
				refresh()
			}
		}
		wakeMotion()
		return 0
	case 0x1A: // WM_SETTINGCHANGE
		if themeMode == 0 {
			if next := systemDark(); next != dark {
				dark = next
				applyTheme()
			}
		}
		setNativeGlass()
		readMotionSetting()
		wakeMotion()
		return 0
	case 0x31e: // WM_DWMCOMPOSITIONCHANGED
		applyTheme()
	case 6: // WM_ACTIVATE
		if w&0xffff == 0 {
			stopLocalGlass()
		} else {
			pPost.Call(h, wmLocalGlassFocus, 0, 0)
		}
	case wmLocalGlassFocus:
		startLocalGlass()
		return 0
	case 0x113: // WM_TIMER
		if w == localGlassTimer {
			captureLocalGlass()
			return 0
		}
	case 0x112: // WM_SYSCOMMAND
		if w&0xfff0 == localGlassMenu {
			toggleLocalGlass()
			return 0
		}
	case 5: // WM_SIZE
		suspendMotion(w == 1) // SIZE_MINIMIZED
		if w == 1 {
			stopLocalGlass()
		}
	case wmMotionFrame:
		motionFrame()
		return 0
	case wmOperationDone:
		select {
		case r := <-responses:
			finish(r)
		default:
		}
		return 0
	case wmClose:
		if busy {
			showAppDialog(h, appName, "Aguarde a operação terminar antes de fechar.", "")
			return 0
		}
		if !restoreEfficiency() {
			showAppDialog(h, "Modo de eficiência", "Não foi possível restaurar a prioridade. Tente novamente antes de fechar.", "")
			return 0
		}
		pDestroy.Call(h)
		return 0
	case wmDestroy:
		stopLocalGlass()
		stopMotion()
		pQuit.Call(0)
		return 0
	}
	r, _, _ := pDef.Call(h, uintptr(m), w, l)
	return r
}

// Reject reparse points (including junctions), symlinks and non-absolute paths.
func plain(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		u, e := syscall.UTF16PtrFromString(p)
		if e != nil {
			return false
		}
		a, e := syscall.GetFileAttributes(u)
		if e != nil || a&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
		if filepath.Dir(p) == p {
			return true
		}
	}
}
func targets() []target {
	var out []target
	seen := map[string]bool{}
	add := func(base string, cat int, old bool, parts ...string) {
		if base == "" || !filepath.IsAbs(base) {
			return
		}
		p := filepath.Join(append([]string{base}, parts...)...)
		key := strings.ToLower(p)
		if !seen[key] {
			seen[key] = true
			out = append(out, target{p, cat, old})
		}
	}
	local, roam := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	caches := []string{"Cache", "Code Cache", "GPUCache"}
	for _, p := range [][]string{{"Google", "Chrome", "User Data"}, {"Microsoft", "Edge", "User Data"}, {"BraveSoftware", "Brave-Browser", "User Data"}, {"Vivaldi", "User Data"}} {
		if local == "" {
			continue
		}
		root := filepath.Join(append([]string{local}, p...)...)
		if !plain(root) {
			continue
		}
		es, _ := os.ReadDir(root)
		for _, e := range es {
			n := e.Name()
			if !e.IsDir() || !(n == "Default" || strings.HasPrefix(n, "Profile ")) {
				continue
			}
			for _, c := range caches {
				add(root, 0, false, n, c)
			}
		}
	}
	for _, base := range []string{local, roam} {
		for _, p := range []string{"Opera Stable", "Opera GX Stable"} {
			for _, c := range caches {
				add(base, 0, false, "Opera Software", p, c)
			}
		}
	}
	if local != "" {
		root := filepath.Join(local, "Mozilla", "Firefox", "Profiles")
		if plain(root) {
			es, _ := os.ReadDir(root)
			for _, e := range es {
				if e.IsDir() {
					add(root, 0, false, e.Name(), "cache2")
				}
			}
		}
	}
	add(local, 1, false, "D3DSCache")
	for _, p := range [][]string{{"NVIDIA", "DXCache"}, {"NVIDIA", "GLCache"}, {"NVIDIA Corporation", "NV_Cache"}, {"AMD", "DxCache"}, {"AMD", "DxcCache"}, {"AMD", "GLCache"}, {"AMD", "VkCache"}, {"Intel", "ShaderCache"}} {
		add(local, 2, false, p...)
	}
	for _, d := range []string{"discord", "discordptb", "discordcanary"} {
		for _, c := range caches {
			add(roam, 3, false, d, c)
		}
	}
	add(local, 4, true, "Temp")
	return out
}
func scan() result {
	r := result{scan: true}
	now := time.Now()
	for _, t := range targets() {
		if _, e := os.Lstat(t.path); e != nil {
			if !os.IsNotExist(e) {
				r.errors++
			}
			continue
		}
		if !plain(t.path) {
			r.errors++
			continue
		}
		_ = filepath.WalkDir(t.path, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				r.errors++
				return nil
			}
			if d.IsDir() {
				if path != t.path && !plain(path) {
					r.errors++
					return filepath.SkipDir
				}
				return nil
			}
			if path == t.path {
				return nil
			}
			info, e := d.Info()
			if e != nil {
				r.errors++
				return nil
			}
			// ReadDir already returned Win32 attributes and metadata for this file.
			// Keep the directory checks above and the full path recheck before removal.
			attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
			if (ok && attrs.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0) || (!ok && !plain(path)) {
				r.errors++
				return nil
			}
			if !info.Mode().IsRegular() || t.old && now.Sub(info.ModTime()) < 7*24*time.Hour {
				return nil
			}
			r.files = append(r.files, candidate{path, info, t})
			r.sizes[t.cat] += info.Size()
			r.counts[t.cat]++
			return nil
		})
	}
	return r
}
func clean(list []candidate) result {
	var r result
	for _, f := range list {
		rel, e := filepath.Rel(f.root.path, f.path)
		if e != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !plain(f.path) {
			r.skipped++
			continue
		}
		i, e := os.Lstat(f.path)
		if e != nil || !i.Mode().IsRegular() || i.Size() != f.info.Size() || !i.ModTime().Equal(f.info.ModTime()) || !os.SameFile(i, f.info) || f.root.old && time.Since(i.ModTime()) < 7*24*time.Hour {
			r.skipped++
			continue
		}
		if e = os.Remove(f.path); e != nil {
			r.skipped++
			continue
		}
		r.removed++
		r.freed += i.Size()
	}
	return r
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--font-license" {
		fmt.Print(interLicense)
		return
	}
	runtime.LockOSThread()
	loadAppFonts()
	defer restoreEfficiency()
	defer releaseAppFonts()
	initSmooth()
	defer endSmooth()
	defer parentBuffer.release()
	defer glassPresent.release()
	defer releaseControls()
	pDPI.Call()
	loadPreferences()
	if len(os.Args) == 2 && os.Args[1] == "--vidro-local" {
		localGlassEnabled = true
		savePreferences()
	}
	if pGetDPI.Find() == nil {
		v, _, _ := pGetDPI.Call()
		if v > 0 {
			dpi = int(v)
		}
	}
	inst, _, _ := pModule.Call(0)
	cl, _ := syscall.UTF16PtrFromString("SweepCleanerWin11")
	ic, _, _ := pIcon.Call(0, 32512)
	cur, _, _ := pCursor.Call(0, 32512)
	big := loadResourceIcon(inst, int(scale(48)), int(scale(48)))
	small := loadResourceIcon(inst, int(scale(16)), int(scale(16)))
	brandIcon = loadResourceIcon(inst, int(scale(54)), int(scale(54)))
	if big == 0 {
		big = ic
	}
	if small == 0 {
		small = big
		if small == 0 {
			small = ic
		}
	}
	wc := wndclass{Size: uint32(unsafe.Sizeof(wndclass{})), Proc: syscall.NewCallback(proc), Instance: inst, Icon: big, Cursor: cur, Class: uintptr(unsafe.Pointer(cl)), SmallIcon: small}
	pRegister.Call(uintptr(unsafe.Pointer(&wc)))
	style := uintptr(0x02CA0000)
	rr := rect{R: int32(scale(700 + railWidth)), B: int32(scale(640))}
	pAdjust.Call(uintptr(unsafe.Pointer(&rr)), style, 0, 0)
	hwnd, _, _ = pCreate.Call(0, uintptr(unsafe.Pointer(cl)), uintptr(unsafe.Pointer(wide(appName))), style, 0x80000000, 0x80000000, uintptr(rr.R-rr.L), uintptr(rr.B-rr.T), 0, 0, inst, 0)
	if hwnd != 0 {
		pSend.Call(hwnd, wmSetIcon, 0, small)
		pSend.Call(hwnd, wmSetIcon, 1, big)
	}
	if hwnd == 0 {
		return
	}
	createUI()
	setupGlassMenu()
	pShow.Call(hwnd, 5)
	pUpdate.Call(hwnd)
	startLocalGlass()
	wakeMotion()
	if autoScan {
		startScan()
	}
	var m msg
	for {
		v, _, _ := pGet.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		if v, _, _ := pDialog.Call(hwnd, uintptr(unsafe.Pointer(&m))); v != 0 {
			continue
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
