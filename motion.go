//go:build windows

package main

import (
	"math"
	"syscall"
	"time"
	"unsafe"
)

const frameInterval = time.Second / 60

var (
	spi                                           = user32.NewProc("SystemParametersInfoW")
	trackMouse                                    = user32.NewProc("TrackMouseEvent")
	comctl32                                      = syscall.NewLazyDLL("comctl32.dll")
	setSubclass                                   = comctl32.NewProc("SetWindowSubclass")
	defSubclass                                   = comctl32.NewProc("DefSubclassProc")
	removeSubclass                                = comctl32.NewProc("RemoveWindowSubclass")
	pPost                                         = user32.NewProc("PostMessageW")
	motionAllowed                                 = true
	motionReady                                   bool
	motionSuspended                               bool
	motionTimer                                   *time.Timer
	motionLast                                    time.Time
	motionDue                                     time.Time
	hovered                                       = -1
	buttonSubclass                                uintptr
	uiControls                                    [18]controlMotion
	themeMotion, entrance, statusMotion           float64
	rowMotion, rowBytes                           [5]float64
	summaryBytes, targetBytes                     float64
	lastDetail, lastHeadline                      string
	lastScanned, lastCleaned, lastBusy            bool
	progressPhase, railPosition, completionMotion float64
)

type controlMotion struct {
	window                             uintptr
	visible, enabled, pressed          bool
	hover, press, enabledAmount, click float64
}

type mouseTracking struct {
	size, flags uint32
	window      uintptr
	hoverTime   uint32
}

func blend(a, b uint32, t float64) uint32 {
	if t <= 0 || a == b {
		return a
	}
	if t >= 1 {
		return b
	}
	var r uint32
	for s := uint(0); s < 24; s += 8 {
		x := float64((a >> s) & 255)
		y := float64((b >> s) & 255)
		r |= uint32(math.Round(x+(y-x)*t)) << s
	}
	return r
}

func truth(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func approach(v *float64, target, dt, tau, epsilon float64) bool {
	old := *v
	if old == target {
		return false
	}
	if !motionAllowed || math.Abs(old-target) <= epsilon {
		*v = target
	} else {
		*v = target + (old-target)*math.Exp(-dt/tau)
		if math.Abs(*v-target) <= epsilon {
			*v = target
		}
	}
	return old != *v
}

func advance(v *float64, dt, duration float64) bool {
	old := *v
	if !motionAllowed {
		*v = 1
	} else {
		*v = math.Min(1, old+dt/duration)
	}
	return old != *v
}

func readMotionSetting() {
	var allow int32 = 1
	spi.Call(0x1042, 0, uintptr(unsafe.Pointer(&allow)), 0)
	motionAllowed = allow != 0 && !reduceMotion
}

func easeOut(t float64) float64 {
	t = 1 - math.Max(0, math.Min(1, t))
	return 1 - t*t*t
}

func reveal() float64 { return .20 + .80*easeOut(math.Min(entrance, pageMotion)) }

func clickFeedback(id int) {
	if motionAllowed {
		i := controlIndex(id)
		uiControls[i].click = 1
		invalidateControl(i)
	}
}

func initMotion() {
	readMotionSetting()
	themeMotion = truth(dark)
	for i, v := range selected {
		rowMotion[i] = truth(v)
	}
	for i := range uiControls {
		c := &uiControls[i]
		c.enabledAmount = truth(c.enabled)
	}
	if !motionAllowed {
		entrance = 1
	}
	statusMotion = 1
	lastDetail, lastHeadline = detail, headline
	motionReady = true
}

func registerMotionControls() {
	handles := [...]uintptr{checks[0], checks[1], checks[2], checks[3], checks[4], scanButton, cleanButton, themeButton, navButtons[0], navButtons[1], navButtons[2], navButtons[3], navButtons[4], motionButton, autoScanButton, rememberButton, resetButton, efficiencyButton}
	buttonSubclass = syscall.NewCallback(motionButtonProc)
	for i, h := range handles {
		uiControls[i] = controlMotion{window: h, visible: true, enabled: true}
		if h != 0 {
			setSubclass.Call(h, buttonSubclass, uintptr(i), 0)
		}
	}
}

func motionButtonProc(h uintptr, m uint32, w, l, id, ref uintptr) uintptr {
	if m == 0x14 { // WM_ERASEBKGND: WM_DRAWITEM paints the whole button.
		return 1
	}
	if m == 0x82 { // WM_NCDESTROY
		removeSubclass.Call(h, buttonSubclass, id)
	}
	result, _, _ := defSubclass.Call(h, uintptr(m), w, l)
	c := &uiControls[id]
	switch m {
	case 0x200: // WM_MOUSEMOVE
		if c.visible && hovered != int(id) {
			track := mouseTracking{flags: 2, window: h}
			track.size = uint32(unsafe.Sizeof(track))
			if ok, _, _ := trackMouse.Call(uintptr(unsafe.Pointer(&track))); ok != 0 {
				hovered = int(id)
				wakeMotion()
			}
		}
	case 0x2a3: // WM_MOUSELEAVE
		if hovered == int(id) {
			hovered = -1
			wakeMotion()
		}
	case 0xf3, 0x201, 0x202, 0x215, 0x1f, 0x8, 0x100, 0x101:
		// A native owner-drawn button also updates its pressed state via keyboard and capture.
		state, _, _ := pSend.Call(h, 0xf2, 0, 0) // BM_GETSTATE
		if pressed := c.enabled && state&4 != 0; pressed != c.pressed {
			c.pressed = pressed
			wakeMotion()
		}
	}
	return result
}

func syncSummary() {
	var total int64
	for i, n := range sizes {
		if chosen(i) {
			total += n
		}
	}
	if lastClean {
		total = lastFreed
	}
	targetBytes = float64(total)
	if !scanned && !lastClean {
		summaryBytes = 0
	}
	if lastDetail == detail && lastHeadline == headline && lastScanned == scanned && lastCleaned == lastClean && lastBusy == busy {
		return
	}
	if lastClean && !lastCleaned {
		completionMotion = 0
	}
	if motionReady {
		statusMotion = 0
	}
	lastDetail, lastHeadline = detail, headline
	lastScanned, lastCleaned, lastBusy = scanned, lastClean, busy
	invalidateParent(drawSummary | drawDetail)
	invalidateControl(controlIndex(idScan))
	for i := range checks {
		invalidateControl(i)
	}
}

func updateMotion(dt float64) bool {
	oldTheme, oldReveal := colors(), reveal()
	oldShift, oldIndicator := headingShift(), indicatorY()
	active := approach(&themeMotion, truth(dark), dt, .075, .002)
	active = advance(&pageMotion, dt, .26) || active
	active = advance(&entrance, dt, .32) || active
	active = approach(&railPosition, float64(page), dt, .055, .002) || active

	var dirty paintParts
	themeChanged := oldTheme != colors()
	revealChanged := oldReveal != reveal()
	if themeChanged {
		dirty |= drawAll
	} else {
		if revealChanged {
			dirty |= drawHeader | drawBody
		}
		if oldShift != headingShift() {
			dirty |= drawHeader
		}
		if oldIndicator != indicatorY() {
			dirty |= drawIndicator
		}
	}

	statusChanged := approach(&statusMotion, 1, dt, .07, .003)
	completionChanged := lastClean && advance(&completionMotion, dt, .42)
	oldSummary := int64(summaryBytes)
	summaryChanged := approach(&summaryBytes, targetBytes, dt, .09, math.Max(1, targetBytes*.0003))
	active = active || statusChanged || completionChanged || summaryChanged
	if page != 4 {
		if statusChanged || completionChanged || oldSummary != int64(summaryBytes) {
			dirty |= drawSummary
		}
		if statusChanged && detail != "" {
			dirty |= drawDetail
		}
		if busy && motionAllowed {
			oldProgress := progressX()
			progressPhase = math.Mod(progressPhase+dt/1.35, 1)
			if oldProgress != progressX() {
				dirty |= drawProgress
			}
			active = true
		} else if busy && dirty&drawSummary == 0 {
			dirty |= drawProgress
		}
	}
	invalidateParent(dirty)

	targetSwitches := [...]bool{reduceMotion, autoScan, rememberSelection}
	for i := range uiControls {
		c := &uiControls[i]
		isNav := i >= 8 && i < 13
		// Keep hidden controls current without animating or repainting them.
		step := dt
		if !c.visible {
			step = math.Inf(1)
		}
		changed := approach(&c.hover, truth(i == hovered && c.enabled && c.visible), step, .032, .003)
		changed = approach(&c.press, truth(c.pressed && c.visible), step, .025, .003) || changed
		changed = approach(&c.enabledAmount, truth(c.enabled), step, .06, .003) || changed
		changed = approach(&c.click, 0, step, .050, .003) || changed
		switch {
		case i < len(checks):
			changed = approach(&rowMotion[i], truth(selected[i]), step, .06, .003) || changed
			changed = approach(&rowBytes[i], float64(sizes[i]), step, .09, math.Max(1, float64(sizes[i])*.0003)) || changed
		case isNav:
			changed = approach(&navActive[i-8], truth(page == i-8), step, .065, .003) || changed
		case i >= 13 && i <= 15:
			changed = approach(&settingSwitch[i-13], truth(targetSwitches[i-13]), step, .065, .003) || changed
		}
		if c.visible {
			active = active || changed
			if changed || themeChanged || (!isNav && revealChanged) {
				invalidateControl(i)
			}
		}
	}
	return active
}

func armMotion(due time.Time) {
	motionDue = due
	delay := time.Until(due)
	if motionTimer == nil {
		window := hwnd
		motionTimer = time.AfterFunc(delay, func() { pPost.Call(window, wmMotionFrame, 0, 0) })
	} else {
		motionTimer.Reset(delay)
	}
}

func stopMotion() {
	motionDue = time.Time{}
	if motionTimer != nil {
		motionTimer.Stop()
	}
}

func wakeMotion() {
	if !motionReady || motionSuspended {
		return
	}
	if !motionAllowed {
		stopMotion()
		updateMotion(0)
		return
	}
	if motionDue.IsZero() {
		motionLast = time.Now()
		armMotion(motionLast.Add(frameInterval))
	}
}

func motionFrame() {
	now := time.Now()
	if motionDue.IsZero() || now.Before(motionDue) {
		return
	}
	next := motionDue.Add(frameInterval)
	if !next.After(now) {
		next = now.Add(frameInterval)
	}
	dt := now.Sub(motionLast).Seconds()
	motionLast = now
	if updateMotion(dt) {
		armMotion(next)
	} else {
		stopMotion()
	}
}

func suspendMotion(suspend bool) {
	if !motionReady || suspend == motionSuspended {
		return
	}
	motionSuspended = suspend
	if suspend {
		stopMotion()
		hovered = -1
		for i := range uiControls {
			uiControls[i].pressed = false
		}
		return
	}
	wakeMotion()
}

func controlIndex(id int) int {
	switch {
	case id >= idCheck && id < idCheck+5:
		return id - idCheck
	case id >= idNav && id < idNav+5:
		return 8 + id - idNav
	}
	switch id {
	case idScan:
		return 5
	case idClean:
		return 6
	case idMotion:
		return 13
	case idAutoScan:
		return 14
	case idRemember:
		return 15
	case idReset:
		return 16
	case idEfficiency:
		return 17
	}
	return 7 // Theme
}
