package main

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// focusOnUse asks for the keyboard when Helical is scrolled or clicked without having it, so the next keys reach
// Helical (Cameron, 13 Dec). At most twice a second, in case the window manager says no.
func (g *Game) focusOnUse(now time.Time) {
	if ebiten.IsFocused() || now.Sub(g.focusAsked) < 500*time.Millisecond {
		return
	}
	_, wy := ebiten.Wheel()
	wx, _ := ebiten.Wheel()
	used := wy != 0 || wx != 0
	for _, b := range []ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight, ebiten.MouseButtonMiddle} {
		used = used || inpututil.IsMouseButtonJustPressed(b)
	}
	if used {
		g.focusAsked = now
		requestFocus()
	}
}
