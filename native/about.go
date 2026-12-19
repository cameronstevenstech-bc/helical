package main

import (
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// The welcome card and the About are one card. At the first start of each day it appears by itself and closes after
// seven seconds (the clock waits while the mouse is over it); the ? button in the bottom-left corner or the ? key opens
// it as the About, which stays until closed.

const splashFor = 7 * time.Second

type aboutState struct {
	open, auto bool
	left       time.Duration
	last       time.Time
	rect       [4]float64 // x, y, w, h as last drawn
	closeBtn   [4]float64
	btn        [4]float64 // the ? button in the footer
}

func inRect(x, y float64, r [4]float64) bool {
	return x >= r[0] && x <= r[0]+r[2] && y >= r[1] && y <= r[1]+r[3]
}

// today is the local calendar day, used to show the welcome card once a day.
func today() string { return time.Now().Format("2006-01-02") }

func (g *Game) startAbout(opt options, st *stateStore) {
	switch {
	case opt.showAbout:
		g.about = aboutState{open: true}
	case opt.forceSplash:
		g.about = aboutState{open: true, auto: true, left: splashFor, last: time.Now()}
	case opt.splash && st.snapshot().Splash != today():
		g.about = aboutState{open: true, auto: true, left: splashFor, last: time.Now()}
		st.setSplash(today())
	}
}

func (g *Game) openAbout(auto bool) {
	g.about.open, g.about.auto = true, auto
	if auto {
		g.about.left, g.about.last = splashFor, time.Now()
	}
	ebiten.ScheduleFrame()
}

func (g *Game) closeAbout() {
	g.about.open, g.about.auto = false, false
	ebiten.ScheduleFrame()
}

func (g *Game) toggleAbout() {
	if g.about.open {
		g.closeAbout()
	} else {
		g.openAbout(false)
	}
}

// aboutInput handles the ? key, Esc, the card's clicks and the seven-second clock. While the card is open it reports
// true, so nothing else reacts to a key, click or scroll; a click away from the card only dismisses it.
func (g *Game) aboutInput(now time.Time) bool {
	a := &g.about
	if !g.filterFocus && g.np == nil && g.modal == nil {
		for _, r := range ebiten.AppendInputChars(nil) {
			if r == '?' {
				g.toggleAbout()
				return true
			}
		}
	}
	if !a.open {
		return false
	}
	if a.auto {
		dt := now.Sub(a.last)
		a.last = now
		if !inRect(g.mx, g.my, a.rect) { // while the mouse is over the card the clock waits
			a.left -= dt
		}
		if a.left <= 0 {
			g.closeAbout()
			return false
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.closeAbout()
		return true
	}
	if g.modal != nil || g.np != nil { // a question or a name box above the card keeps its input
		return false
	}
	// While the card shows, the rest of the window is blocked: no scrolling, keys or clicks reach it. A click
	// away from the card (any button) only dismisses it.
	for _, b := range []ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight, ebiten.MouseButtonMiddle} {
		if !inpututil.IsMouseButtonJustPressed(b) {
			continue
		}
		if b == ebiten.MouseButtonLeft && inRect(g.mx, g.my, a.rect) && !inRect(g.mx, g.my, a.closeBtn) {
			return true // clicks on the card do nothing else
		}
		g.closeAbout() // the close button, the ? button, or anywhere else
		return true
	}
	return true
}

// drawLogo draws the three-coil logo centred on (cx, cy); k is the size of one unit.
func drawLogo(dst *ebiten.Image, cx, cy, k float64) {
	var lb batch
	lb.line(cx, cy-12*k, cx, cy+12*k, 2.2*k, color.White)
	for j := -1; j <= 1; j++ {
		yy := cy + float64(j)*7*k
		var px, py float64
		for i := 0; i <= 12; i++ {
			t := float64(i) / 12
			xx := cx - 11*k + 22*k*t
			y2 := yy + math.Sin(t*math.Pi*2)*2.5*k - 2*k
			if i > 0 {
				lb.line(px, py, xx, y2, 1.8*k, color.NRGBA{255, 255, 255, 230})
			}
			px, py = xx, y2
		}
	}
	lb.flush(dst)
}

func (g *Game) drawAbout(dst *ebiten.Image) {
	a := &g.about
	if !a.open {
		return
	}
	u := g.sc
	w := math.Min(380*u, float64(g.W)-32*u)
	inner := w - 56*u
	desc := wrap("A quick, visual, fun way to look through your files.", inner, 13*u)
	var note []string
	if a.auto {
		note = wrap("This closes by itself. Press ? or the ? button below to see it again.", inner, 11.5*u)
	}
	h := 26*u + 54*u + 28*u + 20*u + 6*u + float64(len(desc))*19*u + 8*u + 22*u + 12*u + 2*17*u + 20*u
	if a.auto {
		h += 10*u + float64(len(note))*16*u + 10*u
	}
	x, y := (float64(g.W)-w)/2, (float64(g.H)-h)/2
	a.rect = [4]float64{x, y, w, h}
	fillRRect(dst, x-3*u, y-2*u, w+6*u, h+10*u, 14*u, color.NRGBA{0, 0, 0, 90})
	fillRRect(dst, x, y, w, h, 12*u, colAccent)
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 11*u, hex("#0a2147"))
	cx := x + w/2
	cy := y + 26*u
	drawLogo(dst, cx, cy+24*u, 2*u)
	cy += 54 * u
	drawText(dst, appName, cx, cy+14*u, 19*u, colFg, true, alignCenter)
	cy += 28 * u
	ver := "Version " + version
	drawText(dst, ver, cx, cy+10*u, 12*u, withA(colMute, 0.9), false, alignCenter)
	cy += 20*u + 6*u
	for i, l := range desc {
		drawText(dst, l, cx, cy+9*u+float64(i)*19*u, 13*u, colFg, false, alignCenter)
	}
	cy += float64(len(desc))*19*u + 8*u
	drawText(dst, "Happy to help, any time.", cx, cy+11*u, 13*u, colAccent, true, alignCenter)
	cy += 22*u + 12*u
	drawText(dst, "Free to use. Built with Claude by csTechnologies.", cx, cy+8*u, 12*u, withA(colMute, 0.95), false, alignCenter)
	drawText(dst, "cstevens.ca · camerons@live.ca", cx, cy+25*u, 12*u, withA(colMute, 0.95), false, alignCenter)
	cy += 2*17*u + 20*u
	if a.auto {
		cy += 10 * u
		for i, l := range note {
			drawText(dst, l, cx, cy+8*u+float64(i)*16*u, 11.5*u, withA(colMute, 0.85), false, alignCenter)
		}
		frac := math.Max(0, math.Min(1, float64(a.left)/float64(splashFor)))
		rect(dst, x+u, y+h-4*u, (w-2*u)*frac, 3*u, colAccent)
	}
	// close button
	bx, by, bs := x+w-38*u, y+8*u, 30*u
	a.closeBtn = [4]float64{bx, by, bs, bs}
	if inRect(g.mx, g.my, a.closeBtn) {
		fillRRect(dst, bx, by, bs, bs, 6*u, color.NRGBA{255, 255, 255, 28})
	}
	drawText(dst, "×", bx+bs/2, by+bs/2-u, 20*u, colMute, false, alignCenter)
}

// drawAboutButton draws the discreet ? at the left end of the bottom bar and returns the width it uses.
func (g *Game) drawAboutButton(dst *ebiten.Image, fh float64) float64 {
	u := g.sc
	d := 24 * u
	x, y := 10*u, float64(g.H)-fh/2-d/2
	g.about.btn = [4]float64{x, y, d, d}
	hot := inRect(g.mx, g.my, g.about.btn) || g.about.open
	ring := withA(colAccent, 0.3)
	txt := withA(colMute, 0.8)
	if hot {
		ring, txt = colAccent, colFg
	}
	fillCircle(dst, x+d/2, y+d/2, d/2, ring)
	fillCircle(dst, x+d/2, y+d/2, d/2-u, hex("#04101f"))
	drawText(dst, "?", x+d/2, y+d/2, 12*u, txt, false, alignCenter)
	g.addRegion(x, y, d, d, g.toggleAbout)
	return x + d + 10*u
}
