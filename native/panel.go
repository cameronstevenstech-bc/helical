package main

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
)

type breakdowns struct {
	typ, size, age, sub map[string]int64
	subTitle            string
	subBands            []band
}

var typeBands = func() []band {
	var out []band
	for _, c := range categories {
		if c.Key != "folder" {
			out = append(out, band{Key: c.Key, Label: c.Label, Col: c.Col})
		}
	}
	return out
}()

// computeBreakdowns summarises the files and subfolders of the current folder (cached until something changes).
func (g *Game) computeBreakdowns() *breakdowns {
	if g.bd != nil && g.bdRev == g.rev && g.bdMode == g.mode {
		return g.bd
	}
	b := &breakdowns{typ: map[string]int64{}, size: map[string]int64{}, age: map[string]int64{}, sub: map[string]int64{}}
	for i := range g.entries {
		e := &g.entries[i]
		if !e.Dir {
			b.typ[catOf(e)] += e.Size
			b.size[bandOf(sizeBands, float64(e.Size)).Key] += e.Size
			b.age[bandOf(ageBands, ageDays(e.Mod)).Key]++
			continue
		}
		st, ok := g.statOf(e)
		if !ok {
			continue
		}
		bytes := statBytes(st)
		if g.mode == "age" {
			if st.Newest != 0 {
				b.sub[bandOf(ageBands, ageDays(st.Newest)).Key] += bytes
			}
		} else {
			b.sub[bandOf(sizeBands, float64(bytes)).Key] += bytes
		}
	}
	if g.mode == "age" {
		b.subTitle, b.subBands = "Subfolders by newest file (weighted by bytes)", ageBands
	} else {
		b.subTitle, b.subBands = "Subfolders by total size (weighted by bytes)", sizeBands
	}
	g.bd, g.bdRev, g.bdMode = b, g.rev, g.mode
	return b
}

// rowsFor is the details list for an item, with a quiet Bedrock line when csCairn protects it.
func (g *Game) rowsFor(e *entry) [][2]string {
	rows := g.rowsForBasic(e)
	switch b := g.bedrockOf(e); b.kind {
	case brDirect:
		rows = append(rows, [2]string{"Bedrock", "csCairn never moves or removes it"})
	case brInherited:
		rows = append(rows, [2]string{"Bedrock", "through " + brShow(b.by) + " (csCairn)"})
	}
	return rows
}

func (g *Game) rowsForBasic(e *entry) [][2]string {
	var rows [][2]string
	add := func(k, v string) {
		if v != "" {
			rows = append(rows, [2]string{k, v})
		}
	}
	cat := catByKey[catOf(e)]
	loc := "This PC"
	if g.list != nil && g.list.Path != "" {
		loc = g.list.Path
		if g.flat && e.Rel != "" {
			loc = filepath.Join(loc, e.Rel)
		}
	}
	if !e.Dir {
		t := cat.Label
		if e.Ext != "" {
			t += " (." + e.Ext + ")"
		}
		add("Type", t)
		add("Size", fmtBytes(e.Size)+" ("+fmtN(e.Size)+" bytes)")
		add("Modified", fmtDate(e.Mod))
		add("Location", loc)
		return rows
	}
	if e.Link {
		add("Type", "Folder (link, not counted)")
		add("Size", "—")
		add("Modified", fmtDate(e.Mod))
		add("Location", loc)
		return rows
	}
	add("Type", "Folder")
	st, ok := g.statOf(e)
	switch {
	case !ok && g.statsDone:
		add("Size", "—")
	case !ok:
		add("Size", "counting…")
	case st.Partial:
		add("Size", "~"+fmtBytes(st.Apparent)+" · counting…")
	default:
		add("Size", fmtBytes(st.Bytes))
		if st.Apparent > st.Bytes {
			add("Hard links", "+"+fmtBytes(st.Apparent-st.Bytes)+" if counted per link")
		} else {
			add("Hard links", "None")
		}
	}
	add("Modified", fmtDate(e.Mod))
	add("Location", loc)
	if ok {
		suffix := ""
		if st.Partial {
			suffix = " so far"
		}
		add("Contents", fmtN(st.Files)+" files · "+fmtN(st.Dirs)+" folders"+suffix)
		if st.Newest != 0 {
			add("Newest file", fmtDate(st.Newest))
		} else if !st.Partial {
			add("Newest file", "No files")
		}
		if st.Denied > 0 {
			s := " folder"
			if st.Denied != 1 {
				s += "s"
			}
			add("Unreadable", fmtN(st.Denied)+s)
		}
	}
	return rows
}

func (g *Game) drawPanel(screen *ebiten.Image, px, py, pw, ph float64) {
	u := g.sc
	fillRRect(screen, px, py, pw, ph, 10*u, withA(colAccent, 0.28))
	fillRRect(screen, px+u, py+u, pw-2*u, ph-2*u, 9*u, color.NRGBA{4, 16, 31, 225})
	e := g.cur()
	x, w := px+14*u, pw-28*u
	pe, persist := g.playerFor()
	audH := g.audioReserve(pe, persist, w) // the audio player is pinned to the bottom of the panel
	cph := ph - audH                       // height of the scrolling part
	dst := screen.SubImage(image.Rect(int(px)+1, int(py)+1, int(px+pw)-1, int(py+ph-audH)-1)).(*ebiten.Image)
	y := py + 14*u - g.panelScroll
	start := y
	visible := func(top, h float64) bool { return top >= py && top+h <= py+cph }

	name, count, sw := "", "Empty", colNeut
	if g.list != nil && len(g.list.Crumbs) > 0 {
		name = g.list.Crumbs[len(g.list.Crumbs)-1].Name
	}
	if e != nil {
		name, count, sw = e.Name, fmtN(int64(g.sel()+1))+" of "+fmtN(int64(len(g.view))), g.colorOf(e)
	}
	fillRRect(dst, x, y+3*u, 14*u, 14*u, 4*u, sw)
	drawText(dst, ellipsize(name, w-24*u, 16*u, true), x+22*u, y+10*u, 16*u, colFg, true, alignLeft)
	y += 24 * u
	drawText(dst, count, x, y+4*u, 12*u, colMute, false, alignLeft)
	y += 20 * u

	if e != nil {
		ent := *e
		bh := 30 * u
		openLabel := "Open"
		if ent.Arc {
			openLabel = "Browse"
		}
		ow, _ := measure(openLabel, 13*u, true)
		var openFn, revFn func()
		if visible(y, bh) {
			openFn = func() { g.openEntry(&ent) }
			revFn = func() { g.reveal(&ent) }
		}
		g.btn(dst, x, y, ow+30*u, bh, openLabel, false, true, false, openFn)
		rw, _ := measure("Show in folder", 13*u, false)
		if isRemote(ent.Path) { // a file on a server has no folder on this computer to show
			rw = -26*u - 8*u
		} else {
			g.btn(dst, x+ow+30*u+8*u, y, rw+26*u, bh, "Show in folder", false, false, false, revFn)
		}
		selLabel := "Select"
		if g.picked[ent.Path] {
			selLabel = "Unselect"
		}
		sw, _ := measure(selLabel, 13*u, false)
		var selFn func()
		if visible(y, bh) {
			selFn = func() {
				if g.picked[ent.Path] {
					g.unpick(ent.Path)
				} else {
					g.pick(&ent)
				}
			}
		}
		g.btn(dst, x+ow+30*u+8*u+rw+26*u+8*u, y, sw+26*u, bh, selLabel, false, false, false, selFn)
		y += bh + 14*u
		if th := g.drawThumb(dst, e, x, y, w, visible(y, 20*u)); th > 0 {
			y += th
		}
		for _, r := range g.rowsFor(e) {
			lines := wrap(r[1], w-88*u, 12.5*u)
			drawText(dst, r[0], x, y+8*u, 12.5*u, colMute, false, alignLeft)
			for i, l := range lines {
				drawText(dst, l, x+88*u, y+8*u+float64(i)*17*u, 12.5*u, colFg, false, alignLeft)
			}
			y += float64(len(lines))*17*u + 5*u
		}
		if !e.Dir {
			y += 6*u + g.drawHash(dst, e, x, y+6*u, w, visible)
			if isM3UExt(e.Ext) && isRemote(e.Path) {
				drawText(dst, "Playlists on a server cannot be opened here yet.", x, y+18*u, 12.5*u, colMute, false, alignLeft)
				y += 30 * u
			} else if isM3UExt(e.Ext) {
				y = g.drawM3U(dst, e, x, y+10*u, w, py, cph, visible)
			}
		}
	}
	y += 8 * u
	if len(g.pickList) > 0 { // the Select list replaces the breakdowns
		y = g.drawPickList(dst, x, y, w, py, cph, visible)
	} else {
		b := g.computeBreakdowns()
		y = g.drawBreakdown(dst, x, y, w, "Files by type (ranked by bytes)", typeBands, b.typ, fmtBytes, true)
		y = g.drawBreakdown(dst, x, y, w, "Files by size (weighted by bytes)", sizeBands, b.size, fmtBytes, false)
		y = g.drawBreakdown(dst, x, y, w, "Files by age (weighted by count)", ageBands, b.age, fmtN, false)
		y = g.drawBreakdown(dst, x, y, w, b.subTitle, b.subBands, b.sub, fmtBytes, false)
	}
	g.panelH = y - start + 28*u
	if g.panelH > cph {
		g.panelScroll = clamp(g.panelScroll, 0, g.panelH-cph)
		bh := (cph - 8*u) * cph / g.panelH
		by := py + 4*u + (cph-8*u-bh)*g.panelScroll/(g.panelH-cph)
		fillRRect(dst, px+pw-6*u, by, 3*u, bh, 1.5*u, withA(colAccent, 0.5))
		if g.panelScroll > 12*u { // hidden details above: the same handle at the top
			mw, mh := 64*u, 20*u
			mx, my := px+pw/2-mw/2, py+1*u
			col := withA(colAccent, 0.38)
			if g.mx >= mx && g.mx <= mx+mw && g.my >= my && g.my <= my+mh {
				col = withA(colAccent, 0.6)
			}
			fillRRect(dst, mx, my-8*u, mw, mh+8*u, 8*u, col)
			drawArrowUp(dst, mx+mw/2, my+mh/2, 14*u, color.NRGBA{219, 234, 255, 255})
			g.addRegion(mx, my, mw, mh, func() { g.panelScroll = clamp(g.panelScroll-math.Max(120*u, cph*0.8), 0, g.panelH-cph) })
		}
		if g.panelScroll < g.panelH-cph-12*u { // more details below: a dim handle like the preview tab
			mw, mh := 64*u, 20*u
			mx, my := px+pw/2-mw/2, py+cph-mh
			col := withA(colAccent, 0.38)
			if g.mx >= mx && g.mx <= mx+mw && g.my >= my && g.my <= my+mh {
				col = withA(colAccent, 0.6)
			}
			fillRRect(dst, mx, my, mw, mh+8*u, 8*u, col)
			drawArrowDown(dst, mx+mw/2, my+mh/2, 14*u, color.NRGBA{219, 234, 255, 255})
			g.addRegion(mx, my, mw, mh, func() { g.panelScroll = clamp(g.panelScroll+math.Max(120*u, cph*0.8), 0, g.panelH-cph) })
		}
	} else {
		g.panelScroll = 0
	}
	if audH > 0 {
		ay := py + ph - audH
		rect(screen, px+u, ay, pw-2*u, u, withA(colAccent, 0.28))
		adst := screen.SubImage(image.Rect(int(px)+1, int(ay)+1, int(px+pw)-1, int(py+ph)-1)).(*ebiten.Image)
		g.drawAudio(adst, pe, persist, x, ay+12*u, w, func(top, h float64) bool { return true })
	}
}

// drawBreakdown draws a title, a stacked bar and a legend. Bands with no items are dimmed.
func (g *Game) drawBreakdown(dst *ebiten.Image, x, y, w float64, title string, bands []band, vals map[string]int64, f func(int64) string, rank bool) float64 {
	u := g.sc
	drawText(dst, title, x, y+8*u, 12*u, colMute, false, alignLeft)
	y += 20 * u
	var total int64
	for _, b := range bands {
		total += vals[b.Key]
	}
	fillRRect(dst, x, y, w, 10*u, 5*u, color.NRGBA{255, 255, 255, 18})
	if total > 0 {
		cx := x
		for _, b := range bands {
			if v := vals[b.Key]; v > 0 {
				sw := w * float64(v) / float64(total)
				rect(dst, cx, y, sw, 10*u, b.Col)
				cx += sw
			}
		}
	}
	y += 18 * u
	order := append([]band(nil), bands...)
	if rank {
		sort.SliceStable(order, func(i, j int) bool { return vals[order[i].Key] > vals[order[j].Key] })
	}
	for _, b := range order {
		v := vals[b.Key]
		a := 1.0
		if v == 0 {
			a = 0.35
		}
		fillRRect(dst, x, y+3*u, 10*u, 10*u, 3*u, withA(b.Col, a))
		drawText(dst, b.Label, x+16*u, y+8*u, 12*u, withA(colFg, a), false, alignLeft)
		val := "–"
		if v > 0 {
			val = f(v) + " · " + fmtN(int64(float64(v)/float64(total)*100+0.5)) + "%"
		}
		drawText(dst, val, x+w, y+8*u, 12*u, withA(colMute, a), false, alignRight)
		y += 18 * u
	}
	return y + 12*u
}
