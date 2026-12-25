package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"sort"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func (g *Game) Layout(ow, oh int) (int, int) {
	sc := ebiten.DeviceScaleFactor()
	dbg.layout(ow, oh)
	g.outW, g.outH = ow, oh // the size the window really has (winfit.go)
	return int(math.Round(float64(ow) * sc)), int(math.Round(float64(oh) * sc))
}

func (g *Game) addRightRegion(x, y, w, h float64, fn func()) {
	g.nextRights = append(g.nextRights, region{x, y, w, h, fn})
}

func (g *Game) addRegion(x, y, w, h float64, fn func()) {
	g.nextRegions = append(g.nextRegions, region{x, y, w, h, fn})
}

// btn draws a button and registers its click region.
func (g *Game) btn(dst *ebiten.Image, x, y, w, h float64, label string, on, primary, disabled bool, fn func()) {
	u := g.sc
	hot := !disabled && g.mx >= x && g.mx <= x+w && g.my >= y && g.my <= y+h && g.modal == nil && g.np == nil && g.set == nil && g.cm == nil
	bg := color.NRGBA{255, 255, 255, 20}
	fg := colFg
	switch {
	case on || primary:
		bg, fg = colAccent, colInk
	case hot:
		bg = withA(colAccent, 0.35)
	}
	if disabled {
		bg, fg = color.NRGBA{255, 255, 255, 10}, withA(colFg, 0.4)
	}
	fillRRect(dst, x, y, w, h, 6*u, withA(colAccent, 0.35))
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, colNavy2)
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, bg)
	drawLabel(dst, label, x+w/2, y+h/2, 13*u, fg, on || primary, alignCenter)
	if !disabled && fn != nil {
		g.addRegion(x, y, w, h, fn)
	}
}

func (g *Game) ensureBg() {
	stops := g.bgWanted()
	if g.bg != nil && g.bgW == g.W && g.bgH == g.H && g.bgStopsNow == stops {
		return
	}
	g.bgW, g.bgH, g.bgStopsNow = g.W, g.H, stops
	if g.bg != nil {
		g.bg.Deallocate()
	}
	g.bg = ebiten.NewImage(g.W, g.H)
	hh := 56 * g.sc
	g.bg.WritePixels(bgPixelsStops(g.W, g.H, hh, stops))
	rect(g.bg, 0, hh-1, float64(g.W), 1, withA(colAccent, 0.3))
}

func fillCircle(dst *ebiten.Image, cx, cy, r float64, c color.Color) {
	fillRRect(dst, cx-r, cy-r, 2*r, 2*r, r, c)
}

func (g *Game) Draw(screen *ebiten.Image) {
	b := screen.Bounds()
	if !g.drawNow && b.Dx() == g.drawW && b.Dy() == g.drawH {
		return // nothing changed: the screen keeps the last picture (SetScreenClearedEveryFrame(false))
	}
	g.drawW, g.drawH, g.lastDraw = b.Dx(), b.Dy(), time.Now()
	g.W, g.H = b.Dx(), b.Dy()
	g.ensureBg()
	g.nextRegions = g.nextRegions[:0]
	g.nextRights = g.nextRights[:0]
	g.tip = ""
	screen.DrawImage(g.bg, nil)
	// the helix is clipped between the banner and the footer bar, and fades out before reaching either
	g.drawHelix(screen.SubImage(image.Rect(0, int(56*g.sc), g.W, g.H-int(footH(g.sc)))).(*ebiten.Image))
	g.drawFilterBar(screen)
	g.drawHeader(screen)
	g.drawInfo(screen)
	g.drawDrawer(screen)
	g.drawPVSwitch(screen) // before the panel, which hides its right end
	if px, py, pw, ph, ok := g.panelRect(); ok {
		g.drawPanel(screen, px, py, pw, ph)
	}
	g.drawPVTab(screen)
	g.drawOpsDrawer(screen)
	g.drawHelp(screen)
	g.drawToast(screen)
	if g.set != nil {
		g.drawSettings(screen)
	}
	if g.modal != nil {
		g.drawModal(screen)
	}
	if g.np != nil { // over Settings too: "Also show as text" is edited in a name box
		g.drawNamePrompt(screen)
	}
	if g.cm != nil {
		g.drawCtx(screen)
	}
	g.drawAbout(screen)
	g.drawTip(screen)
	g.regions, g.nextRegions = g.nextRegions, g.regions
	g.rights, g.nextRights = g.nextRights, g.rights
	if g.opt.shot != "" && g.frame >= g.opt.shotFrames && !g.quit {
		g.screenshot(screen)
	}
}

func (g *Game) screenshot(screen *ebiten.Image) {
	pix := make([]byte, 4*g.W*g.H)
	screen.ReadPixels(pix)
	img := &image.NRGBA{Pix: pix, Stride: 4 * g.W, Rect: image.Rect(0, 0, g.W, g.H)}
	if f, err := os.Create(g.opt.shot); err == nil {
		_ = png.Encode(f, img)
		f.Close()
	}
	g.quit = true
}

// ---------- header ----------

func (g *Game) drawHeader(dst *ebiten.Image) {
	u := g.sc
	hh := 56 * u
	cy := hh / 2
	x := 14 * u
	// logo: a trunk with three coils
	mx0, my0 := x+13*u, cy
	var lb batch
	lb.line(mx0, my0-12*u, mx0, my0+12*u, 2.2*u, color.White)
	for k := -1; k <= 1; k++ {
		yy := my0 + float64(k)*7*u
		var px, py float64
		for i := 0; i <= 12; i++ {
			t := float64(i) / 12
			xx := mx0 - 11*u + 22*u*t
			y2 := yy + math.Sin(t*math.Pi*2)*2.5*u - 2*u
			if i > 0 {
				lb.line(px, py, xx, y2, 1.8*u, color.NRGBA{255, 255, 255, 230})
			}
			px, py = xx, y2
		}
	}
	lb.flush(dst)
	x += 34 * u
	if float64(g.W) >= 900*u { // narrow windows (or a big interface size) drop the name so the buttons never overlap
		x += drawText(dst, appName, x, cy, 15*u, colFg, true, alignLeft) + 18*u
	} else {
		x += 6 * u
	}

	bh := 30 * u
	by := cy - bh/2
	w := 56 * u
	g.btn(dst, x, by, w, bh, "↑ Up", false, false, g.list == nil || !g.list.HasParent, g.up)
	x += w + 6*u
	g.btn(dst, x, by, 38*u, bh, "~", false, false, false, g.home)
	x += 38*u + 6*u
	stw, _ := measure("Servers", 13*u, false)
	sbx, sbw := x, stw+24*u
	g.srvAt = [2]float64{sbx, by + bh + 4*u}
	g.btn(dst, sbx, by, sbw, bh, "&Servers", g.onServer(), false, false, func() { g.openServers(sbx, by+bh+4*u, false) })
	x += sbw + 10*u

	// right side, laid out from the right edge
	r := float64(g.W) - 14*u
	cw := 20*u + func() float64 { w, _ := measure("Hidden", 13*u, false); return w }()
	hx := r - cw
	box := 16 * u
	fillRRect(dst, hx, cy-box/2, box, box, 3*u, withA(colAccent, 0.5))
	fillRRect(dst, hx+u, cy-box/2+u, box-2*u, box-2*u, 2.5*u, colNavy2)
	if g.showHidden {
		fillRRect(dst, hx+3.5*u, cy-box/2+3.5*u, box-7*u, box-7*u, 2*u, colAccent)
	}
	drawText(dst, "Hidden", hx+box+6*u, cy, 13*u, colFg, false, alignLeft)
	g.addRegion(hx, by, cw, bh, g.toggleHidden)
	r = hx - 16*u

	modes := []struct{ key, label string }{{"type", "Type"}, {"size", "Size"}, {"age", "Age"}}
	total := 0.0
	for _, m := range modes {
		w, _ := measure(m.label, 13*u, false)
		total += w + 22*u
	}
	sx := r - total
	for _, m := range modes {
		w, _ := measure(m.label, 13*u, false)
		bw := w + 22*u
		mk := m.key
		g.btn(dst, sx, by, bw, bh, m.label, g.mode == mk, false, false, func() { g.setMode(mk) })
		sx += bw - u
	}
	lw, _ := measure("Colour:", 13*u, false)
	drawText(dst, "Colour:", r-total-8*u, cy, 13*u, colMute, false, alignRight)
	r = r - total - 8*u - lw - 16*u

	ftw, _ := measure("Filter", 13*u, false)
	fbw := ftw + 28*u
	fx := r - fbw
	g.btn(dst, fx, by, fbw, bh, "Filter", g.filterOpen(), false, false, g.toggleFilter)
	r = fx - 14*u

	// breadcrumb: as many trailing segments as fit
	if g.list == nil {
		return
	}
	avail := r - x
	cs := g.list.Crumbs
	sepW := 16 * u
	widths := make([]float64, len(cs))
	for i, c := range cs {
		w, _ := measure(c.Name, 13*u, i == len(cs)-1)
		widths[i] = w + 12*u
	}
	first, used := len(cs), 0.0
	for i := len(cs) - 1; i >= 0; i-- {
		need := widths[i]
		if i < len(cs)-1 {
			need += sepW
		}
		if used+need > avail-20*u && first != len(cs) {
			break
		}
		used += need
		first = i
	}
	cx := x
	if first > 0 {
		cx += drawText(dst, "…", cx, cy, 13*u, colMute, false, alignLeft) + 8*u
	}
	for i := first; i < len(cs); i++ {
		if i > first {
			drawText(dst, "›", cx+sepW/2, cy, 13*u, withA(colMute, 0.7), false, alignCenter)
			cx += sepW
		}
		last := i == len(cs)-1
		c, w := cs[i], widths[i]
		name := c.Name
		if w > avail {
			name = ellipsize(name, avail-12*u, 13*u, last)
			w = avail
		}
		col := colMute
		if last {
			col = colFg
		}
		if hot := g.mx >= cx && g.mx <= cx+w && g.my >= by && g.my <= by+bh && g.modal == nil; hot && !last {
			col = colFg
		}
		drawText(dst, name, cx+6*u, cy, 13*u, col, last, alignLeft)
		path := c.Path
		if !last {
			g.addRegion(cx, by, w, bh, func() { g.navigate(path, "", false) })
		}
		cx += w
	}
}

// ---------- stats line, hint, toast, modal ----------

func (g *Game) statsLine() string {
	if g.list == nil {
		return ""
	}
	var dirs, files, here int64
	real := 0
	fin := 0
	for _, e := range g.entries {
		if e.Dir {
			dirs++
			if !e.Link {
				real++
				if st, ok := g.stats[e.Path]; ok && !st.Partial {
					fin++
				}
			}
		} else {
			files++
			here += e.Size
		}
	}
	if g.flat {
		return "Flattened · " + fmtN(files) + " files from all subfolders · " + fmtBytes(here) + " in total" + g.selectionNote()
	}
	t := fmtN(dirs) + " folders · " + fmtN(files) + " files · " + fmtBytes(here) + " here"
	note := g.selectionNote()
	if real == 0 {
		return t + note
	}
	if !g.statsDone {
		return t + " · counting subfolders " + fmtN(int64(fin)) + "/" + fmtN(int64(real)) + "…" + note
	}
	if g.own != nil {
		t += " · " + fmtBytes(g.own.Bytes) + " with subfolders"
		if g.own.Apparent != g.own.Bytes {
			t += " (" + fmtBytes(g.own.Apparent) + " counting each hard link)"
		}
	}
	return t + note
}

func (g *Game) drawInfo(dst *ebiten.Image) {
	u := g.sc
	sl := g.statsLine()
	slw := drawText(dst, sl, 16*u, 56*u+18*u, 12.5*u, colMute, false, alignLeft)
	if g.working() && g.spinVisible(time.Now()) { // busy ring after the summary
		g.drawSpinner(dst, 16*u+slw+18*u, 56*u+18*u, 7.5*u)
	}
	g.drawLimit(dst)
	fh := footH(u)
	y := float64(g.H) - fh
	rect(dst, 0, y, float64(g.W), fh, color.NRGBA{4, 16, 31, 224})
	rect(dst, 0, y, float64(g.W), 1, withA(colAccent, 0.22))
	const credit = "Built with Claude by csTechnologies"
	cw, _ := measure(credit, 12*u, false)
	drawText(dst, credit, float64(g.W)-16*u-cw, float64(g.H)-fh/2, 12*u, withA(colMute, 0.8), false, alignLeft)
	hx := g.drawAboutButton(dst, fh)
	hx = g.drawSettingsButton(dst, fh, hx)
	hint := ellipsize("Scroll or ↑↓ to move · click: bring to front, click again: open · Shift-click: add to Select list · right-click: actions · Backspace: up · ~ home · / filter", math.Max(60*u, float64(g.W)-cw-hx-32*u), 12*u, false)
	drawText(dst, hint, hx, float64(g.H)-fh/2, 12*u, withA(colMute, 0.8), false, alignLeft)
}

// footH is the height of the bar along the bottom edge.
func footH(u float64) float64 { return 26 * u }

func (g *Game) drawToast(dst *ebiten.Image) {
	if !g.toastUntil.After(time.Now()) || g.toastMsg == "" {
		return
	}
	u := g.sc
	s := ellipsize(g.toastMsg, float64(g.W)*0.7, 13.5*u, false)
	w, _ := measure(s, 13.5*u, false)
	x, y := (float64(g.W)-w)/2-14*u, float64(g.H)-70*u
	fillRRect(dst, x, y, w+28*u, 34*u, 8*u, colAccent)
	fillRRect(dst, x+u, y+u, w+26*u, 32*u, 7*u, hex("#0b2a52"))
	drawText(dst, s, x+14*u, y+17*u, 13.5*u, colFg, false, alignLeft)
}

func (g *Game) drawModal(dst *ebiten.Image) {
	u := g.sc
	rect(dst, 0, 0, float64(g.W), float64(g.H), color.NRGBA{0, 0, 0, 150})
	m := g.modal
	bw := math.Min(460*u, float64(g.W)-40*u)
	lines := []string{}
	for _, para := range splitLines(m.body) {
		lines = append(lines, wrap(para, bw-40*u, 14*u)...)
	}
	bh := 100*u + float64(len(lines))*20*u
	x, y := (float64(g.W)-bw)/2, (float64(g.H)-bh)/2
	fillRRect(dst, x, y, bw, bh, 10*u, colAccent)
	fillRRect(dst, x+u, y+u, bw-2*u, bh-2*u, 9*u, hex("#0a2147"))
	tc := colFg
	if m.danger {
		tc = hex("#ff8a80")
	}
	drawText(dst, m.title, x+20*u, y+26*u, 16*u, tc, true, alignLeft)
	for i, l := range lines {
		drawText(dst, l, x+20*u, y+54*u+float64(i)*20*u, 14*u, colFg, false, alignLeft)
	}
	by := y + bh - 46*u
	okw, _ := measure(m.ok, 13*u, true)
	okw += 28 * u
	fn := m.fn
	g.btn(dst, x+bw-20*u-okw, by, okw, 32*u, m.ok, false, true, false, func() { g.modal = nil; fn() })
	cancel := m.cancel
	if cancel == "" {
		cancel = "Cancel"
	}
	if cancel != "-" {
		g.btn(dst, x+bw-20*u-okw-10*u-90*u, by, 90*u, 32*u, cancel, false, false, false, func() { g.modal = nil })
	}
	if m.alt != "" {
		aw, _ := measure(m.alt, 13*u, false)
		aw += 28 * u
		altFn := m.altFn
		g.btn(dst, x+20*u, by, aw, 32*u, m.alt, false, false, false, func() { g.modal = nil; altFn() })
	}
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(r)
	}
	return append(out, cur)
}

// ---------- helix ----------

type proj struct {
	x, y, z, s, side, t float64 // t: the item position relative to the focus
}

type geom struct {
	R, F, pitch, cx, cy, panelW, top float64
	step                             float64 // angle between neighbouring items (radians)
	fill                             bool    // a short list on a tall window: spread it over the whole height
}

func (g *Game) geom() geom {
	u := g.sc
	top := 56 * u
	panelW := 0.0
	if float64(g.W)/u >= 900 {
		panelW = (300 + 24) * u
	}
	usable := float64(g.W) - panelW
	// While the preview drawer is open the helix makes room for it: it narrows and moves left as the drawer slides in,
	// and widens again as it slides out. It keeps a sensible minimum on a narrow window.
	if g.pv.anim > 0.001 {
		dx, _, _, _, _, _ := g.pvGeom()
		if room := math.Max(dx-16*u, math.Min(usable, 320*u)); room < usable {
			usable -= (usable - room) * easeOut(g.pv.anim)
		}
	}
	R := clamp(usable/u*0.22, 100, 300) * u
	m := geom{R: R, F: 3.2 * R, pitch: g.pitch(), cx: usable / 2, cy: top + (float64(g.H)-top)/2, panelW: panelW, top: top, step: 0.5}
	// A short list in a tall window (a monitor turned on its side) would leave most of the height empty. Then the
	// helix gets more room per item and winds more times: the items are spread from top to bottom, the coil's
	// tightness stays the same (the angle step grows with the spacing). The front item stays at the centre.
	if n := len(g.view); n >= 3 {
		margin := 52 * u
		avail := float64(g.H) - footH(u) - top - 2*margin
		if need := float64(n-1) * m.pitch; need < avail {
			pitch := math.Min(avail/float64(n-1), 5*m.pitch)
			m.step = math.Min(0.5*pitch/m.pitch, 1.3)
			m.pitch, m.fill = pitch, true
		}
	}
	return m
}

func (g *Game) project(t float64, m geom) proj {
	th := t*m.step + g.spin
	x, z := m.R*math.Sin(th), m.R*math.Cos(th)
	s := m.F / (m.F + m.R - z)
	if m.fill { // exact spacing down the page, so the list always fits; only the sideways swing gets perspective
		return proj{m.cx + x*s, m.cy + t*m.pitch + (z-m.R)*0.24*s, z, s, x, t}
	}
	return proj{m.cx + x*s, m.cy + (t*m.pitch+(z-m.R)*0.24)*s, z, s, x, t}
}

func (g *Game) subLabel(e *entry) string {
	if g.flat && !e.Dir && e.Rel != "" {
		return e.Rel + " · " + g.subLabelPlain(e)
	}
	return g.subLabelPlain(e)
}

func (g *Game) subLabelPlain(e *entry) string {
	if !e.Dir {
		s := fmtBytes(e.Size)
		if e.Mod != 0 {
			s += " · " + rel(e.Mod)
		}
		return s
	}
	if e.Link {
		return "Folder (link, not counted)"
	}
	st, ok := g.stats[e.Path]
	if !ok {
		if g.statsDone {
			return ""
		}
		return "counting…"
	}
	if st.Partial {
		return "~" + fmtBytes(st.Apparent) + " · counting…"
	}
	if g.mode == "age" {
		if st.Newest != 0 {
			return "Newest file " + rel(st.Newest)
		}
		return "No files"
	}
	return fmtBytes(st.Bytes) + " · " + fmtN(st.Files) + " files"
}

func (g *Game) statOf(e *entry) (dirStats, bool) {
	if !e.Dir || e.Link {
		return dirStats{}, false
	}
	st, ok := g.stats[e.Path]
	return st, ok
}

func statBytes(st dirStats) int64 {
	if st.Partial {
		return st.Apparent
	}
	return st.Bytes
}

func (g *Game) colorOf(e *entry) color.NRGBA {
	switch g.mode {
	case "size":
		if !e.Dir {
			return bandOf(sizeBands, float64(e.Size)).Col
		}
		st, ok := g.statOf(e)
		if !ok || st.Files == 0 {
			return colNeut
		}
		return bandOf(sizeBands, float64(statBytes(st))).Col
	case "age":
		if !e.Dir {
			return bandOf(ageBands, ageDays(e.Mod)).Col
		}
		st, ok := g.statOf(e)
		if !ok || st.Newest == 0 {
			return colNeut
		}
		return bandOf(ageBands, ageDays(st.Newest)).Col
	}
	return catByKey[catOf(e)].Col
}

func (g *Game) sizeScale(e *entry) float64 {
	if g.mode != "size" {
		return 1
	}
	if !e.Dir {
		return iconScale(e.Size)
	}
	if st, ok := g.statOf(e); ok {
		return iconScale(statBytes(st))
	}
	return 0.75
}

func (g *Game) drawHelix(dst *ebiten.Image) {
	u := g.sc
	m := g.geom()
	g.boxes = g.boxes[:0]
	n := len(g.view)
	// trunk, far side of the coil and the branches go into one batch (one draw call)
	var cur batch
	botEdge := float64(g.H) - footH(u)
	edgeFade := func(y float64) float64 { return clamp((math.Min(y-m.top, botEdge-y)-6*u)/(46*u), 0, 1) }
	for i := 0; i < 40; i++ {
		t0 := float64(i) / 40
		a := math.Sin(t0*math.Pi) * 0.6
		y0 := m.top + (float64(g.H)-m.top)*t0
		cur.line(m.cx, y0, m.cx, y0+(float64(g.H)-m.top)/40+1, 3*u, withA(colAccent, a*g.fade))
	}
	if n == 0 {
		msg := "Empty folder"
		if g.filter != "" {
			msg = "No matches"
		}
		drawText(dst, msg, m.cx, m.cy, 16*u, withA(colFg, 0.6), false, alignCenter)
		cur.flush(dst)
		return
	}
	K := ((float64(g.H)-m.top)/2+40*u)/(m.pitch*0.6) + 1
	lo := int(math.Max(0, math.Floor(g.scroll-K)))
	hi := int(math.Min(float64(n-1), math.Ceil(g.scroll+K)))
	if m.fill {
		lo, hi = 0, n-1
	}

	var pts []proj
	for t := float64(lo) - g.scroll; t <= float64(hi)-g.scroll+1e-6; t += 0.2 {
		p := g.project(t, m)
		p.y += 16 * u * p.s
		pts = append(pts, p)
	}
	type item struct {
		i int
		t float64
		p proj
	}
	var items []item
	for i := lo; i <= hi; i++ {
		t := float64(i) - g.scroll
		p := g.project(t, m)
		if edgeFade(p.y) <= 0 {
			continue
		}
		items = append(items, item{i, t, p})
	}
	// The coil is cut into short segments that are drawn in depth order together with the icons,
	// so nearer icons sit on top of it. It is 75% opaque, thick, and glows (three strokes, widest faintest).
	type layer struct {
		z          float64
		item       *item
		a, b       proj
		capA, capB bool // the true ends of the strand are rounded
	}
	layers := make([]layer, 0, len(items)+len(pts))
	for i := range items {
		layers = append(layers, layer{z: items[i].p.z, item: &items[i]})
	}
	for i := 1; i < len(pts); i++ {
		layers = append(layers, layer{z: (pts[i-1].z + pts[i].z) / 2, a: pts[i-1], b: pts[i], capA: i == 1 && lo == 0, capB: i == len(pts)-1 && hi == n-1})
	}
	sort.SliceStable(layers, func(x, y int) bool { return layers[x].z < layers[y].z })
	seg := func(a, b proj, capA, capB bool) {
		z := (a.z + b.z) / 2
		d := (z + m.R) / (2 * m.R)
		al, c := (0.12+0.35*d)*0.75, colBack
		if z >= 0 {
			al, c = (0.25+0.5*d)*0.75, colAccent
		}
		al *= g.fade * edgeFade((a.y+b.y)/2) * endFade(g.scroll+(a.t+b.t)/2, (a.t+b.t)/2, n)
		w := math.Max(2.4*u, 7.2*u*(a.s+b.s)/2)
		cur.line(a.x, a.y, b.x, b.y, w*3.6, withA(c, al*0.09))
		cur.line(a.x, a.y, b.x, b.y, w*2.2, withA(c, al*0.2))
		cur.line(a.x, a.y, b.x, b.y, w, withA(c, al))
		th := math.Atan2(b.y-a.y, b.x-a.x)
		for _, k := range [3]struct{ k, f float64 }{{3.6, 0.09}, {2.2, 0.2}, {1, 1}} {
			if capA {
				cur.halfDisc(a.x, a.y, th+math.Pi/2, w*k.k/2, withA(c, al*k.f))
			}
			if capB {
				cur.halfDisc(b.x, b.y, th-math.Pi/2, w*k.k/2, withA(c, al*k.f))
			}
		}
	}
	drawNode := func(it item) {
		e := &g.view[it.i]
		p := it.p
		d := (p.z + m.R) / (2 * m.R)
		foc := math.Max(0, 1-math.Abs(it.t))
		hov := g.hover == it.i
		hv := 1.0
		if hov {
			hv = 1.2
		}
		sc := p.s * (1 + 0.45*foc) * hv * g.sizeScale(e) * u
		a := (0.35 + 0.65*d) * g.fade * edgeFade(p.y) * endFade(float64(it.i), it.t, n)
		cur.line(m.cx, p.y, p.x, p.y, math.Max(1, u), withA(colAccent, a*0.5))
		cur.flush(dst)
		col := g.colorOf(e)
		g.knockBehind(dst, e, p.x, p.y, sc)
		hw, hh := drawIcon(dst, e, p.x, p.y, sc, withA(col, a), foc > 0.6)
		if b := g.bedrockOf(e); b.kind != brNone {
			k := 1.0
			if b.kind == brInherited {
				k = 0.55 // protected from a folder above or a pattern: a fainter mark
			}
			drawBedrockMark(dst, p.x-hw, p.x+hw, p.y-hh, clamp(hw*0.95, 12*u, 22*u), a*k, p.side >= 0)
		}
		picked := g.isPicked(e)
		if picked {
			g.drawPickRing(dst, p.x, p.y, hw, hh, a)
		}
		x0, x1, y0, y1 := p.x-hw, p.x+hw, p.y-hh, p.y+hh
		if p.z > -0.4*m.R {
			right := p.side >= 0
			fs := clamp(12.5*p.s*(1+0.2*foc)*u, 9*u, 20*u)
			lx := p.x - hw - 8*u
			if right {
				lx = p.x + hw + 8*u
			}
			avail := lx - 8*u
			if right {
				avail = float64(g.W) - m.panelW - lx - 8*u
			}
			name := ellipsize(e.Name, math.Max(60*u, math.Min(avail, 280*u)), fs, foc > 0.5 || hov)
			la := a * clamp((d-0.3)/0.4, 0.3, 1)
			two := foc > 0.5
			ty := p.y
			if two {
				ty -= fs * 0.6
			}
			al := alignRight
			if right {
				al = alignLeft
			}
			labelCol := colFg
			if picked {
				labelCol = hex("#ffe3a3")
			}
			tw := drawText(dst, name, lx, ty, fs, withA(labelCol, la), foc > 0.5 || hov, al)
			if two {
				sub := ellipsize(g.subLabel(e), math.Max(60*u, math.Min(avail, 280*u)), fs*0.85, false)
				sw := drawText(dst, sub, lx, p.y+fs*0.75, fs*0.85, withA(colMute, la), false, al)
				tw = math.Max(tw, sw)
				y1, y0 = math.Max(y1, p.y+fs*1.4), math.Min(y0, p.y-fs*1.3)
			}
			if right {
				x1 = math.Max(x1, lx+tw)
			} else {
				x0 = math.Min(x0, lx-tw)
			}
		}
		g.boxes = append(g.boxes, box{it.i, p.z, x0 - 3*u, y0 - 3*u, x1 + 3*u, y1 + 3*u})
	}
	for _, L := range layers {
		if L.item != nil {
			drawNode(*L.item)
		} else {
			seg(L.a, L.b, L.capA, L.capB)
		}
	}
	cur.flush(dst)
}

// knockBehind restores the background under an icon, so the trunk, spoke and coil pass behind it
// instead of showing through its translucent depth fade.
func (g *Game) knockBehind(dst *ebiten.Image, e *entry, x, y, sc float64) {
	if g.bg == nil {
		return
	}
	hw, top, bot := 13*sc, 16*sc, 16*sc
	if e.Dir {
		hw, top, bot = 18*sc, 16*sc, 15*sc
	}
	r := image.Rect(int(x-hw)-1, int(y-top)-1, int(x+hw)+2, int(y+bot)+2).Intersect(g.bg.Bounds())
	if r.Empty() {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	dst.DrawImage(g.bg.SubImage(r).(*ebiten.Image), op)
}

// endFade dims the last few items at each end of the list (and the coil between them), so the helix dissolves
// instead of stopping short. Items near the focus are never dimmed, so the front item stays fully visible even
// when it is the first or the last one.
func endFade(idx, t float64, n int) float64 {
	const span = 7.0 // how many items from the end are affected
	de := math.Max(0, math.Min(idx, float64(n-1)-idx))
	w := clamp(1-de/span, 0, 1)
	near := clamp((math.Abs(t)-2)/4, 0, 1) // 0 within two items of the focus, 1 from six items away
	return 1 - 0.88*w*near
}

// drawTip draws the hover text set during this frame (a small label by the pointer).
func (g *Game) drawTip(dst *ebiten.Image) {
	if g.tip == "" {
		return
	}
	u := g.sc
	w := measureW(g.tip, 12*u) + 16*u
	x := math.Min(g.tipX-w/2, float64(g.W)-w-6*u)
	y := g.tipY - 34*u
	if y < 4*u {
		y = g.tipY + 18*u
	}
	fillRRect(dst, x, y, w, 24*u, 6*u, color.NRGBA{4, 16, 31, 245})
	outline(dst, x, y, w, 24*u, u, withA(colAccent, 0.6))
	drawText(dst, g.tip, x+w/2, y+12*u, 12*u, colFg, false, alignCenter)
}

// drawLimit draws the fixed notice under the summary line: the progress of a long Flatten (with Cancel), or the
// message that the list was cut at the limit or had unreadable items.
func (g *Game) drawLimit(dst *ebiten.Image) {
	u := g.sc
	text := g.limitMsg
	scan := g.scanVisible()
	if scan {
		text = "Scanning subfolders… " + fmtN(g.scanN.Load()) + " files so far"
	}
	if text == "" {
		return
	}
	bw := math.Min(640*u, float64(g.W)-400*u)
	if bw < 260*u {
		bw = math.Max(200*u, float64(g.W)-32*u)
	}
	btnW := 0.0
	if scan {
		btnW = 82 * u
	}
	lines := wrap(text, bw-24*u-btnW, 12.5*u)
	bh := 14*u + float64(len(lines))*18*u
	x, y := 16*u, 142*u
	fillRRect(dst, x, y, bw, bh, 8*u, color.NRGBA{255, 210, 63, 150})
	fillRRect(dst, x+u, y+u, bw-2*u, bh-2*u, 7*u, color.NRGBA{40, 33, 8, 235})
	for i, l := range lines {
		drawText(dst, l, x+12*u, y+7*u+9*u+float64(i)*18*u, 12.5*u, hex("#ffe38a"), false, alignLeft)
	}
	if scan {
		g.btn(dst, x+bw-btnW-8*u, y+(bh-26*u)/2, btnW-0*u, 26*u, "Cancel", false, false, false, g.cancelScan)
	}
}
