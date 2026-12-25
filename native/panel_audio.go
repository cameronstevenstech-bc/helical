package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

// drawCtlIcon draws a small play-control symbol centred in the box (x, y, s, s) using plain rectangles.
func drawCtlIcon(dst *ebiten.Image, kind string, x, y, s float64, c color.Color) {
	switch kind {
	case "play": // right-pointing triangle, built from 1px scan lines
		h := s * 0.72
		w := s * 0.62
		x0, y0 := x+(s-w)/2+s*0.04, y+(s-h)/2
		for i := 0.0; i < h; i++ {
			t := 1 - abs(2*(i+0.5)/h-1)
			rect(dst, x0, y0+i, w*t, 1, c)
		}
	case "pause":
		bw, bh := s*0.2, s*0.68
		rect(dst, x+s*0.24, y+(s-bh)/2, bw, bh, c)
		rect(dst, x+s*0.56, y+(s-bh)/2, bw, bh, c)
	case "stop":
		q := s * 0.5
		rect(dst, x+(s-q)/2, y+(s-q)/2, q, q, c)
	case "next": // right-pointing triangle + bar
		h := s * 0.64
		rect(dst, x+s*0.7, y+(s-h)/2, s*0.1, h, c)
		w := s * 0.46
		for i := 0.0; i < h; i++ {
			t := 1 - abs(2*(i+0.5)/h-1)
			rect(dst, x+s*0.2, y+(s-h)/2+i, w*t, 1, c)
		}
	case "start": // bar + left-pointing triangle
		h := s * 0.64
		rect(dst, x+s*0.2, y+(s-h)/2, s*0.1, h, c)
		w := s * 0.46
		for i := 0.0; i < h; i++ {
			t := 1 - abs(2*(i+0.5)/h-1)
			rect(dst, x+s*0.8-w*t, y+(s-h)/2+i, w*t, 1, c)
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// drawAudio draws the compact player (start / play-pause / stop, time, seek bar) and returns its height.
func (g *Game) drawAudio(dst *ebiten.Image, e *entry, persist bool, x, y, w float64, visible func(top, h float64) bool) float64 {
	u := g.sc
	if persist { // a track is playing while something else is in focus: say which one
		drawText(dst, ellipsize("♪ "+e.Name, w, 12*u, false), x, y+6*u, 12*u, colMute, false, alignLeft)
		y += 18 * u
	}
	bh, bw := 30*u, 38*u
	a := g.aud
	if a != nil && a.path != e.Path {
		a = nil
	}
	ent := *e
	playing := a.playing()
	var startFn, toggleFn, stopFn, nextFn, seekFn func()
	list := isM3UExt(e.Ext) || (a != nil && a.queue != nil)
	if !list && (a == nil || a.p == nil) {
		q, _ := g.selQueue(e.Path) // Play will play the Select list from here
		list = q != nil
	}
	if visible(y, bh+22*u) {
		startFn = func() { g.audFor(&ent).toStart() }
		toggleFn = func() { g.audToggle(&ent) }
		stopFn = func() { g.audFor(&ent).stop() }
		nextFn = func() { g.audFor(&ent).nextTrack() }
	}
	type bt struct {
		kind string
		fn   func()
		prim bool
	}
	mid := "play"
	if playing {
		mid = "pause"
	}
	bx := x
	btns := []bt{{"start", startFn, false}, {mid, toggleFn, true}, {"stop", stopFn, false}}
	if list {
		btns = []bt{{"start", startFn, false}, {mid, toggleFn, true}, {"next", nextFn, false}, {"stop", stopFn, false}}
	}
	for _, b := range btns {
		g.btn(dst, bx, y, bw, bh, "", false, b.prim, false, b.fn)
		ic := colFg
		if b.prim {
			ic = colInk
		}
		drawCtlIcon(dst, b.kind, bx+(bw-18*u)/2, y+(bh-18*u)/2, 18*u, ic)
		bx += bw + 6*u
	}
	cur, total := a.pos(), a.totalDur()
	clock := fmtClock(cur)
	if total > 0 {
		clock += " / " + fmtClock(total)
	}
	drawText(dst, clock, x+w, y+bh/2, 12.5*u, colMute, false, alignRight)
	g.drawPersistLED(dst, x+w-measureW(clock, 12.5*u)-16*u, y+bh/2, 5*u)

	by := y + bh + 10*u
	fillRRect(dst, x, by, w, 8*u, 4*u, color.NRGBA{255, 255, 255, 36})
	if total > 0 {
		f := clamp(float64(cur)/float64(total), 0, 1)
		if f > 0 {
			fillRRect(dst, x, by, max64(8*u, w*f), 8*u, 4*u, colAccent)
		}
	}
	if visible(by-6*u, 20*u) && total > 0 {
		bar := x
		seekFn = func() { g.audFor(&ent).seekFrac((g.mx - bar) / w) }
		g.addRegion(x, by-6*u, w, 20*u, seekFn)
	}
	h := bh + 10*u + 8*u
	if list {
		line := "Press play to start the playlist"
		if a != nil && a.queue != nil {
			line = "Track " + fmtN(int64(a.qi+1)) + " of " + fmtN(int64(len(a.queue))) + " · " + a.queue[a.qi].title
		}
		drawText(dst, ellipsize(line, w, 12*u, false), x, by+22*u, 12*u, colFg, false, alignLeft)
		by += 18 * u
		h += 18 * u
	}
	if note := g.audioNote(e); note != "" {
		lines := wrap(note, w, 12*u)
		for i, l := range lines {
			drawText(dst, l, x, by+22*u+float64(i)*16*u, 12*u, colMute, false, alignLeft)
		}
		h += 14*u + float64(len(lines))*16*u
	}
	return h
}

func max64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// audioNote is the message shown under the player (unsupported format, decode error, no output).
func (g *Game) audioNote(e *entry) string {
	if g.aud != nil && g.aud.path == e.Path && g.aud.err != "" {
		return g.aud.err
	}
	if g.aud != nil && g.aud.path == e.Path && g.aud.note != "" {
		return g.aud.note
	}
	if !canPlayExt(e.Ext) {
		return "Only MP3, WAV and OGG play here. Use Open for ." + e.Ext + " files."
	}
	return ""
}

// audioReserve is the height the details panel sets aside at its bottom for the player (0 when there is none).
func (g *Game) audioReserve(e *entry, persist bool, w float64) float64 {
	if !isAudio(e) {
		return 0
	}
	u := g.sc
	h := 30*u + 10*u + 8*u
	if persist {
		h += 18 * u
	}
	if isM3UExt(e.Ext) {
		h += 18 * u
	}
	if note := g.audioNote(e); note != "" {
		h += 14*u + float64(len(wrap(note, w, 12*u)))*16*u
	}
	return h + 26*u
}

// panelViewH is the height of the scrolling part of the details panel (the audio player is pinned below it).
func (g *Game) panelViewH(ph float64) float64 {
	pw := 300 * g.sc
	pe, persist := g.playerFor()
	return ph - g.audioReserve(pe, persist, pw-28*g.sc)
}

func measureW(s string, size float64) float64 { w, _ := measure(s, size, false); return w }

// drawPersistLED draws the little blue "play-persist" LED: lit, a song that is playing hands over to the next song you
// scroll to; dark, it does not. Hovering it shows its name; clicking it switches it.
func (g *Game) drawPersistLED(dst *ebiten.Image, cx, cy, r float64) {
	u := g.sc
	on := !g.noFollowAud
	if on {
		fillRRect(dst, cx-r-3*u, cy-r-3*u, 2*r+6*u, 2*r+6*u, r+3*u, color.NRGBA{61, 155, 255, 55})
		fillRRect(dst, cx-r, cy-r, 2*r, 2*r, r, color.NRGBA{61, 155, 255, 255})
		fillRRect(dst, cx-r*0.45, cy-r*0.6, r*0.8, r*0.8, r*0.4, color.NRGBA{200, 230, 255, 200})
	} else {
		fillRRect(dst, cx-r, cy-r, 2*r, 2*r, r, color.NRGBA{11, 42, 77, 255})
		outline(dst, cx-r, cy-r, 2*r, 2*r, u, color.NRGBA{42, 109, 181, 255})
	}
	hx, hy, hw := cx-r-8*u, cy-r-8*u, 2*r+16*u
	g.addRegion(hx, hy, hw, hw, func() {
		g.noFollowAud = !g.noFollowAud
		g.st.setNoFollow(g.noFollowAud)
	})
	if g.mx >= hx && g.mx < hx+hw && g.my >= hy && g.my < hy+hw {
		g.tip, g.tipX, g.tipY = "play-persist", g.mx, g.my
	}
}
