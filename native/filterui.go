package main

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// The filter lives in a bar that slides down from under the banner. It opens with the Filter button or "/" and
// closes with Esc, the x, or the button again; closing clears the filter.

func (g *Game) filterOpen() bool { return g.filterPin || g.filterFocus || g.filter != "" }

func (g *Game) closeFilter() {
	g.presetsOpen = false
	g.setFilter("")
	g.filterFocus, g.filterPin = false, false
}

func (g *Game) toggleFilter() {
	if g.filterOpen() {
		g.closeFilter()
		return
	}
	g.filterPin, g.filterFocus = true, true
}

func (g *Game) filterAnimate(dt float64) bool {
	target := 0.0
	if g.filterOpen() {
		target = 1
	}
	d := target - g.filterT
	if math.Abs(d) > 0.002 {
		g.filterT += d * (1 - math.Exp(-dt*18))
		return true
	}
	g.filterT = target
	return false
}

func (g *Game) drawFilterBar(dst *ebiten.Image) {
	if g.filterT < 0.01 {
		return
	}
	u := g.sc
	panelW := 0.0
	if float64(g.W)/u >= 900 {
		panelW = (300 + 24) * u
	}
	bw := math.Min(330*u, float64(g.W)-panelW-24*u)
	bh := 42 * u
	right := float64(g.W) - panelW - 12*u
	x := right - bw
	y := 56*u - bh*(1-g.filterT)
	sub := dst.SubImage(image.Rect(0, int(56*u), g.W, g.H)).(*ebiten.Image)
	border := withA(colAccent, 0.4)
	if g.filterFocus {
		border = colAccent
	}
	fillRRect(sub, x, y-12*u, bw, bh+12*u, 10*u, withA(colAccent, 0.35))
	fillRRect(sub, x+u, y-12*u, bw-2*u, bh+12*u-u, 9*u, color.NRGBA{4, 16, 31, 240})
	fh := 28 * u
	fy := y + (bh-fh)/2
	xw := 28 * u
	fw := bw - 16*u - 2*xw - 10*u // the field, then ▾ (presets) and ×
	g.filterBar = [4]float64{x, y, bw, bh}
	fx := x + 8*u
	fillRRect(sub, fx, fy, fw, fh, 6*u, border)
	fillRRect(sub, fx+u, fy+u, fw-2*u, fh-2*u, 5*u, color.NRGBA{2, 10, 22, 255})
	cy := fy + fh/2
	if g.filter == "" && !g.filterFocus {
		drawText(sub, "Filter: text, *.mp3, IMG_20??, a;b", fx+10*u, cy, 13*u, withA(colMute, 0.8), false, alignLeft)
	} else {
		s := g.filter
		for { // show the tail so the caret stays visible
			w, _ := measure(s, 13*u, false)
			if w <= fw-24*u || len(s) == 0 {
				break
			}
			s = string([]rune(s)[1:])
		}
		w := drawText(sub, s, fx+10*u, cy, 13*u, colFg, false, alignLeft)
		if g.filterFocus && time.Now().UnixMilli()/500%2 == 0 {
			rect(sub, fx+11*u+w, cy-8*u, 1.5*u, 16*u, colFg)
		}
	}
	if g.filterT > 0.6 {
		g.addRegion(fx, fy, fw, fh, func() { g.filterFocus = true })
		px := x + bw - 8*u - 2*xw - 4*u
		g.btn(sub, px, fy, xw, fh, "", g.presetsOpen, false, false, func() { g.presetsOpen = !g.presetsOpen })
		tc, ty := px+xw/2, fy+fh/2
		fillPoly(sub, [][2]float64{{tc - 5*u, ty - 2.5*u}, {tc + 5*u, ty - 2.5*u}, {tc, ty + 3.5*u}}, colFg)
		if g.mx >= px && g.mx < px+xw && g.my >= fy && g.my < fy+fh && !g.presetsOpen {
			g.tip, g.tipX, g.tipY = "Presets: pictures, documents, audio…", px+xw/2, fy+fh+40*u
		}
		g.btn(sub, x+bw-8*u-xw, fy, xw, fh, "×", false, false, false, g.closeFilter)
	}
}

// spinVisible: the busy ring only shows once work has gone on for a moment, so quick loads do not make it flicker.
func (g *Game) spinVisible(now time.Time) bool {
	return !g.workSince.IsZero() && now.Sub(g.workSince) > 200*time.Millisecond
}

// drawSpinner draws a ring of eight dots with a fading tail that turns while the app is busy.
func (g *Game) drawSpinner(dst *ebiten.Image, cx, cy, r float64) {
	var b batch
	head := math.Mod(g.spinT*9, 8)
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		d := math.Mod(head-float64(i)+8, 8)
		al := 0.15 + 0.85*math.Max(0, 1-d/5)
		x, y := cx+math.Cos(a)*r, cy+math.Sin(a)*r
		b.line(x, y, x+math.Cos(a)*1.2, y+math.Sin(a)*1.2, 3.2*g.sc, withA(colAccent, al))
	}
	b.flush(dst)
}
