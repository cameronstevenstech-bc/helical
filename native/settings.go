package main

// The Settings dialog (the browser build has the same one). Reduce motion, High contrast, UI size and the largest
// listing; changes apply at once and are remembered. Open it with the gear next to the ? button, or with , or Ctrl+,.
// Tab moves between the parts, Space or Enter changes one, Left/Right pick a size or a limit, Esc or Done closes.

import (
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	sReduce = iota // the parts of the dialog that can have the keyboard focus
	sContrast
	sScale
	sTheme
	sMenu
	sLimit
	sRun
	sTextExts
	sReset
	sDone
	sParts
)

type settingsDlg struct {
	focus      int
	kb         bool // a key has been used: only then is the focus ring drawn (as :focus-visible does in a browser)
	startLimit int
	gear       [4]float64
}

// the palette is changed in place for High contrast, so remember the normal one
var normalFg, normalMute = colFg, colMute

func (g *Game) applyPrefs(p userPrefs) {
	g.prefs = p.clean()
	setExtraText(g.prefs.TextExts)
	if g.prefs.HighContrast {
		colFg, colMute = hex("#ffffff"), hex("#d6e6ff")
	} else {
		colFg, colMute = normalFg, normalMute
	}
	ebiten.ScheduleFrame()
}

// reduced reports whether motion should be skipped. The native build has no operating-system query, so it is the switch only.
func (g *Game) reduced() bool { return g.prefs.ReduceMotion != nil && *g.prefs.ReduceMotion }

func (g *Game) uiScale() float64 {
	if g.prefs.Scale > 0 {
		return float64(g.prefs.Scale) / 100
	}
	return 1
}

// limit is how many entries a listing may hold: -max on the command line wins, then the Settings choice, then the default.
func (g *Game) limit() int {
	if g.opt.maxFixed {
		return g.opt.max
	}
	if g.prefs.Limit > 0 {
		return g.prefs.Limit
	}
	return defaultLimit
}

func (g *Game) setPrefs(p userPrefs) {
	g.st.setPrefs(p)
	g.applyPrefs(g.st.snapshot().Prefs)
}

func (g *Game) openSettings() {
	g.set = &settingsDlg{startLimit: g.limit()}
	ebiten.ScheduleFrame()
}

func (g *Game) closeSettings() {
	if g.set == nil {
		return
	}
	changed := g.set.startLimit != g.limit()
	g.set = nil
	if changed && g.list != nil {
		g.navigate(g.list.Path, "", true)
	}
	ebiten.ScheduleFrame()
}

func (g *Game) toggleReduce() {
	p := g.prefs
	if g.reduced() {
		p.ReduceMotion = nil
	} else {
		t := true
		p.ReduceMotion = &t
	}
	g.setPrefs(p)
}

func (g *Game) toggleContrast() {
	p := g.prefs
	p.HighContrast = !p.HighContrast
	g.setPrefs(p)
}

func (g *Game) toggleTheme() {
	p := g.prefs
	p.ThemeMatch = !p.ThemeMatch
	g.theme.checked = time.Time{} // read the accent colour straight away
	g.setPrefs(p)
}

func (g *Game) toggleMenuThere() {
	p := g.prefs
	p.MenuToFront = !p.MenuToFront
	g.setPrefs(p)
}

func (g *Game) pickScale(v int) {
	p := g.prefs
	if v == 100 {
		v = 0
	}
	p.Scale = v
	g.setPrefs(p)
}

func (g *Game) pickLimit(v int) {
	if g.opt.maxFixed {
		return
	}
	p := g.prefs
	if v == defaultLimit {
		v = 0
	}
	p.Limit = v
	g.setPrefs(p)
}

func (g *Game) resetSettings() { g.setPrefs(userPrefs{}) }

// runChoices are the two ways Run on a script works: 0 in a terminal (the default), 1 quietly.
var runChoices = []int{0, 1}

func (g *Game) pickRun(v int) {
	p := g.prefs
	p.RunQuiet = v == 1
	g.setPrefs(p)
}

func (g *Game) curRun() int {
	if g.prefs.RunQuiet {
		return 1
	}
	return 0
}

// editTextExts opens a box for Settings → "Also show as text".
func (g *Game) editTextExts() {
	g.np = &namePrompt{kind: "textexts", title: "Also show as text", label: "Extensions", okText: "Save",
		whereLead: "Preview", parent: "for example: nim, fish, ahk", text: g.prefs.TextExts, cur: len([]rune(g.prefs.TextExts)),
		note: "Separated by commas or spaces. Scripts and code already show as text.", focus: fName}
}

// step moves a chip row's choice by d (-1 or 1) within the offered choices.
func stepChoice(set []int, cur, d int) int {
	i := 0
	for k, v := range set {
		if v == cur {
			i = k
		}
	}
	return set[int(math.Max(0, math.Min(float64(len(set)-1), float64(i+d))))]
}

func (g *Game) curScale() int {
	if g.prefs.Scale == 0 {
		return 100
	}
	return g.prefs.Scale
}

func (g *Game) curLimit() int { return g.limit() }

func (g *Game) setInput() {
	s := g.set
	if len(inpututil.AppendJustPressedKeys(nil)) > 0 {
		s.kb = true
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.clickRegion(g.mx, g.my)
		if g.set == nil {
			return
		}
	}
	jp := inpututil.IsKeyJustPressed
	switch {
	case jp(ebiten.KeyEscape):
		g.closeSettings()
		return
	case jp(ebiten.KeyTab):
		d := 1
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			d = -1
		}
		s.focus = (s.focus + d + sParts) % sParts
		if s.focus == sLimit && g.opt.maxFixed { // the limit is fixed by -max: nothing to change there
			s.focus = (s.focus + d + sParts) % sParts
		}
	case jp(ebiten.KeyLeft), jp(ebiten.KeyRight):
		d := 1
		if jp(ebiten.KeyLeft) {
			d = -1
		}
		switch s.focus {
		case sScale:
			g.pickScale(stepChoice(scaleChoices, g.curScale(), d))
		case sRun:
			g.pickRun(stepChoice(runChoices, g.curRun(), d))
		case sLimit:
			g.pickLimit(stepChoice(limitChoices, g.curLimit(), d))
		}
	case jp(ebiten.KeySpace), jp(ebiten.KeyEnter), jp(ebiten.KeyNumpadEnter):
		switch s.focus {
		case sReduce:
			g.toggleReduce()
		case sContrast:
			g.toggleContrast()
		case sTheme:
			g.toggleTheme()
		case sMenu:
			g.toggleMenuThere()
		case sTextExts:
			g.editTextExts()
		case sReset:
			g.resetSettings()
		case sDone:
			g.closeSettings()
		}
	}
	ebiten.ScheduleFrame()
}

func (g *Game) drawCheck(dst *ebiten.Image, x, y float64, on, focused bool, label, note string, w float64, fn func()) float64 {
	u := g.sc
	bsz := 20 * u
	fillRRect(dst, x, y, bsz, bsz, 4*u, colAccent)
	fillRRect(dst, x+u, y+u, bsz-2*u, bsz-2*u, 3*u, color.NRGBA{0, 0, 0, 120})
	if on {
		var b batch
		b.line(x+4.5*u, y+10.5*u, x+8.5*u, y+14.5*u, 2.2*u, colAccent)
		b.line(x+8.5*u, y+14.5*u, x+15.5*u, y+5.5*u, 2.2*u, colAccent)
		b.flush(dst)
	}
	drawText(dst, label, x+bsz+10*u, y+bsz/2, 14*u, colFg, false, alignLeft)
	if focused {
		outline(dst, x-3*u, y-3*u, w+6*u, bsz+6*u, 1.5*u, color.NRGBA{255, 255, 255, 200})
	}
	g.addRegion(x, y, w, bsz, fn)
	ny := y + bsz + 6*u
	for _, l := range wrap(note, w-bsz-10*u, 12*u) {
		drawText(dst, l, x+bsz+10*u, ny+6*u, 12*u, colMute, false, alignLeft)
		ny += 17 * u
	}
	return ny + 10*u
}

func (g *Game) drawChips(dst *ebiten.Image, x, y, w float64, choices []int, cur int, label func(int) string, focused, disabled bool, pick func(int)) float64 {
	u := g.sc
	n := float64(len(choices))
	cw := (w - (n-1)*6*u) / n
	cx := x
	for _, c := range choices {
		on := c == cur
		bg, fg := color.NRGBA{255, 255, 255, 20}, colFg
		switch {
		case on:
			bg, fg = colAccent, colInk
		case !disabled && g.mx >= cx && g.mx <= cx+cw && g.my >= y && g.my <= y+28*u:
			bg = withA(colAccent, 0.35)
		}
		if disabled && !on {
			fg = withA(colMute, 0.6)
		}
		fillRRect(dst, cx, y, cw, 28*u, 6*u, withA(colAccent, 0.35))
		fillRRect(dst, cx+u, y+u, cw-2*u, 26*u, 5*u, colNavy2)
		fillRRect(dst, cx+u, y+u, cw-2*u, 26*u, 5*u, bg)
		drawText(dst, label(c), cx+cw/2, y+14*u, 13*u, fg, on, alignCenter)
		if !disabled {
			c := c
			g.addRegion(cx, y, cw, 28*u, func() { pick(c) })
		}
		cx += cw + 6*u
	}
	if focused {
		outline(dst, x-3*u, y-3*u, w+6*u, 28*u+6*u, 1.5*u, color.NRGBA{255, 255, 255, 200})
	}
	return y + 28*u
}

func (g *Game) drawSettings(dst *ebiten.Image) {
	u, s := g.sc, g.set
	rect(dst, 0, 0, float64(g.W), float64(g.H), color.NRGBA{0, 0, 0, 150})
	// Two columns when the window is wide enough (most screens), one column otherwise.
	twoCol := float64(g.W) >= 1010*u
	bw := math.Min(500*u, float64(g.W)-40*u)
	bh := math.Min(850*u, float64(g.H)-40*u)
	if twoCol {
		bw, bh = 970*u, math.Min(530*u, float64(g.H)-40*u)
	}
	x, y := (float64(g.W)-bw)/2, (float64(g.H)-bh)/2
	fillRRect(dst, x, y, bw, bh, 10*u, colAccent)
	fillRRect(dst, x+u, y+u, bw-2*u, bh-2*u, 9*u, hex("#0a2147"))
	fx, fw := x+22*u, bw-44*u
	if twoCol {
		fw = (bw - 44*u - 30*u) / 2
	}
	drawText(dst, "Settings", fx, y+28*u, 17*u, colFg, true, alignLeft)
	drawText(dst, "Changes apply straight away and are remembered.", fx, y+52*u, 12.5*u, colMute, false, alignLeft)
	cy := y + 72*u
	drawText(dst, "Accessibility", fx, cy+8*u, 12.5*u, colAccent, true, alignLeft)
	rect(dst, fx, cy+20*u, fw, u, withA(colAccent, 0.45))
	cy += 28 * u
	cy = g.drawCheck(dst, fx, cy, g.reduced(), s.kb && s.focus == sReduce, "Reduce motion", "Stops the spinning and gliding: lists jump instead of gliding.", fw, g.toggleReduce)
	cy = g.drawCheck(dst, fx, cy, g.prefs.HighContrast, s.kb && s.focus == sContrast, "High contrast", "Brighter text.", fw, g.toggleContrast)
	drawText(dst, "Interface size", fx, cy+6*u, 14*u, colFg, false, alignLeft)
	cy = g.drawChips(dst, fx, cy+20*u, fw, scaleChoices, g.curScale(), func(v int) string { return fmtN(int64(v)) + "%" }, s.kb && s.focus == sScale, false, g.pickScale) + 16*u
	drawText(dst, "Appearance", fx, cy+8*u, 12.5*u, colAccent, true, alignLeft)
	rect(dst, fx, cy+20*u, fw, u, withA(colAccent, 0.45))
	cy += 28 * u
	themeNote := "The soft background behind the helix takes its colour from your desktop theme and follows it when it changes. Buttons and the helix stay blue. Not used with High contrast."
	if g.prefs.ThemeMatch && !g.theme.ok && !g.theme.checked.IsZero() && !g.theme.checking {
		themeNote = "No accent colour was found on this desktop, so the background stays blue."
	}
	cy = g.drawCheck(dst, fx, cy, g.prefs.ThemeMatch, s.kb && s.focus == sTheme, "Match my desktop theme", themeNote, fw, g.toggleTheme)
	if twoCol { // the second column
		fx, cy = fx+fw+30*u, y+72*u
	}
	drawText(dst, "Mouse", fx, cy+8*u, 12.5*u, colAccent, true, alignLeft)
	rect(dst, fx, cy+20*u, fw, u, withA(colAccent, 0.45))
	cy += 28 * u
	cy = g.drawCheck(dst, fx, cy, !g.prefs.MenuToFront, s.kb && s.focus == sMenu, "Right-click opens the menu where I click",
		"The menu is about the item under the pointer and the helix stays still until you choose an action. On empty space it is about the folder. Off: the item spins to the front first.", fw, g.toggleMenuThere)
	rect(dst, fx, cy+4*u, fw, u, withA(colAccent, 0.25))
	cy += 14 * u
	drawText(dst, "Largest folder listing", fx, cy+6*u, 14*u, colFg, false, alignLeft)
	cy = g.drawChips(dst, fx, cy+20*u, fw, limitChoices, g.curLimit(), func(v int) string { return fmtN(int64(v)) }, s.kb && s.focus == sLimit, g.opt.maxFixed, g.pickLimit) + 8*u
	note := "The most items one folder listing or Flatten shows. Bigger is slower and uses more memory; the banner tells you when a list was cut short."
	if g.opt.maxFixed {
		note = "Set with -max when the program was started, so it is fixed for this run."
	}
	for _, l := range wrap(note, fw, 12*u) {
		drawText(dst, l, fx, cy+8*u, 12*u, colMute, false, alignLeft)
		cy += 17 * u
	}
	cy += 10 * u
	drawText(dst, "Scripts and text", fx, cy+8*u, 12.5*u, colAccent, true, alignLeft)
	rect(dst, fx, cy+20*u, fw, u, withA(colAccent, 0.45))
	cy += 28 * u
	drawText(dst, "Run a script", fx, cy+6*u, 14*u, colFg, false, alignLeft)
	cy = g.drawChips(dst, fx, cy+20*u, fw, runChoices, g.curRun(), func(v int) string {
		if v == 1 {
			return "Quietly, then show its output"
		}
		return "In a terminal window"
	}, s.kb && s.focus == sRun, false, g.pickRun) + 8*u
	drawText(dst, "Open asks first, and Run asks again; previewing a script never runs it.", fx, cy+8*u, 12*u, colMute, false, alignLeft)
	cy += 30 * u
	exts := g.prefs.TextExts
	if exts == "" {
		exts = "none"
	}
	bw2 := 96 * u
	drawText(dst, "Also show as text", fx, cy+14*u, 14*u, colFg, false, alignLeft)
	lw, _ := measure("Also show as text", 14*u, false)
	drawText(dst, ellipsize(exts, fw-lw-bw2-24*u, 13*u, false), fx+lw+12*u, cy+14*u, 13*u, colMute, false, alignLeft)
	g.dlgBtn(dst, fx+fw-bw2, cy, bw2, 28*u, "Change…", false, s.kb && s.focus == sTextExts, g.editTextExts)
	by := y + bh - 46*u
	dw, rw := 90*u, 150*u
	g.dlgBtn(dst, x+bw-22*u-dw, by, dw, 32*u, "Done", true, s.kb && s.focus == sDone, g.closeSettings)
	g.dlgBtn(dst, x+bw-22*u-dw-10*u-rw, by, rw, 32*u, "Reset to defaults", false, s.kb && s.focus == sReset, g.resetSettings)
}

// drawSettingsButton draws the discreet gear after the ? button and returns where the hint text may start.
func (g *Game) drawSettingsButton(dst *ebiten.Image, fh, x float64) float64 {
	u := g.sc
	d := 24 * u
	y := float64(g.H) - fh/2 - d/2
	x -= 4 * u
	g.setGear = [4]float64{x, y, d, d}
	hot := inRect(g.mx, g.my, g.setGear) || g.set != nil
	ring, ink := withA(colAccent, 0.3), withA(colMute, 0.8)
	if hot {
		ring, ink = colAccent, colFg
	}
	cx, cy := x+d/2, y+d/2
	fillCircle(dst, cx, cy, d/2, ring)
	fillCircle(dst, cx, cy, d/2-u, hex("#04101f"))
	// the gear: eight short teeth round a ring with a hole
	var b batch
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		b.line(cx+math.Cos(a)*4.6*u, cy+math.Sin(a)*4.6*u, cx+math.Cos(a)*7.2*u, cy+math.Sin(a)*7.2*u, 2.2*u, ink)
	}
	b.flush(dst)
	fillCircle(dst, cx, cy, 5.4*u, ink)
	fillCircle(dst, cx, cy, 2.4*u, hex("#04101f"))
	g.addRegion(x, y, d, d, func() {
		if g.set != nil {
			g.closeSettings()
		} else {
			g.openSettings()
		}
	})
	return x + d + 10*u
}
