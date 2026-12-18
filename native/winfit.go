package main

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// Keeping the window on one screen (1.0 rc.3 / 1.1 beta.3; Cameron's report of 11 Dec). Helical remembers its
// window's place and size. Opened on a smaller screen than it was saved on (his: a 1440-wide portrait screen beside
// a 4K one, window saved 2083 wide), the window manager squeezes it, but Ebitengine still believes the old size:
// part of the window stays black and the bottom is cut off. So before opening, the saved window is fitted wholly
// inside the screen that holds most of it, and once open, Ebitengine is told the size the window really has.

type rectI struct{ X, Y, W, H int }

// fittedStart is the saved window fitted to the screens (Linux: their real places; elsewhere: the size of the
// screen it opens on).
func fittedStart(win rectI) rectI {
	if s := screenRects(); len(s) > 0 {
		return fitWindow(win, s)
	}
	if m := ebiten.Monitor(); m != nil {
		if mw, mh := m.Size(); mw > 0 && mh > 0 {
			win.W, win.H = min(win.W, mw-32), min(win.H, mh-96)
		}
	}
	return win
}

// syncWindowSize tells Ebitengine the window's real size once it is open, if the window manager changed it, so
// Ebitengine stops drawing for a size the window does not have.
func (g *Game) syncWindowSize() {
	if g.sizeSynced || g.outW <= 0 {
		return
	}
	if g.syncAt.IsZero() {
		g.syncAt = time.Now().Add(time.Second) // let the window manager settle first
		return
	}
	if time.Now().Before(g.syncAt) {
		return
	}
	g.sizeSynced = true
	if ebiten.IsWindowMaximized() || ebiten.IsFullscreen() || ebiten.IsWindowMinimized() {
		return
	}
	if w, h := ebiten.WindowSize(); absInt(w-g.outW) > 2 || absInt(h-g.outH) > 2 {
		dbg.printf("window: Ebitengine thought %dx%d, the window is %dx%d; told it", w, h, g.outW, g.outH)
		ebiten.SetWindowSize(g.outW, g.outH)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func overlap(a, b rectI) int {
	w := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
	h := min(a.Y+a.H, b.Y+b.H) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// fitWindow moves and shrinks a window rectangle so it lies inside one screen: the one it overlaps most, or the
// first (the primary) when it overlaps none. Room is left for the title bar and a panel.
func fitWindow(win rectI, screens []rectI) rectI {
	if len(screens) == 0 {
		return win
	}
	best, most := screens[0], 0
	for _, s := range screens {
		if o := overlap(win, s); o > most {
			best, most = s, o
		}
	}
	const side, top, bottom = 16, 40, 56
	win.W = min(win.W, best.W-2*side)
	win.H = min(win.H, best.H-top-bottom)
	if most == 0 { // on no screen at all: centre it on the primary one
		win.X = best.X + (best.W-win.W)/2
		win.Y = best.Y + (best.H-win.H)/2
	}
	win.X = max(best.X+side, min(win.X, best.X+best.W-side-win.W))
	win.Y = max(best.Y+top, min(win.Y, best.Y+best.H-bottom-win.H))
	return win
}
