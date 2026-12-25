package main

import (
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// The Colour switch (Type, Size, Age) is labelled by a small palette icon: hovering names it, and a click opens a
// caption box that explains it. The box closes on any click or Esc.

const colourTip = "Colour: what the colours mean"

const colourInfoText = "Colour chooses what the colours on the helix mean.\n" +
	"• Type: each kind of file has its own colour (documents, pictures, music, code and so on).\n" +
	"• Size: from small files to the largest.\n" +
	"• Age: how long ago each file was last changed.\n" +
	"The details panel lists the colours under Files by type, Files by size and Files by age."

// drawColourIcon draws the palette icon with its right edge at r, centred on cy, and returns its width.
func (g *Game) drawColourIcon(dst *ebiten.Image, r, cy float64) float64 {
	u := g.sc
	s := 26 * u
	x, y := r-s, cy-s/2
	hot := g.mx >= x && g.mx < x+s && g.my >= y && g.my < y+s
	if hot || g.colourInfo {
		fillRRect(dst, x, y, s, s, 6*u, withA(colAccent, 0.18))
	}
	cx, ccy := x+s/2, cy
	fillCircle(dst, cx, ccy, 9*u, withA(colFg, 0.85))
	fillCircle(dst, cx, ccy, 7.6*u, colNavy2)
	dots := []int{1, 2, 3, 4} // folders, documents and the next kinds: four of the Type colours
	for i, k := range dots {
		a := -math.Pi/2 + float64(i)*math.Pi/2.4
		fillCircle(dst, cx+4.3*u*math.Cos(a)-u, ccy+4.3*u*math.Sin(a), 1.9*u, categories[k%len(categories)].Col)
	}
	fillCircle(dst, cx+3.6*u, ccy+3.2*u, 2.2*u, colNavy2) // the thumb hole
	if hot && !g.colourInfo {
		g.tip, g.tipX, g.tipY = colourTip, x+s/2, y
	}
	g.colourAt = [4]float64{x, y, s, s}
	g.addRegion(x, y, s, s, func() { g.colourInfo = !g.colourInfo })
	return s
}

// drawColourInfo draws the caption box under the icon.
func (g *Game) drawColourInfo(dst *ebiten.Image) {
	if !g.colourInfo {
		return
	}
	u := g.sc
	w := 330 * u
	var lines []string
	for _, para := range strings.Split(colourInfoText, "\n") {
		lines = append(lines, wrap(para, w-24*u, 13*u)...)
	}
	h := float64(len(lines))*19*u + 22*u
	ix, iy, is := g.colourAt[0], g.colourAt[1], g.colourAt[2]
	x := math.Min(ix+is/2-w/2, float64(g.W)-w-8*u)
	x = math.Max(x, 8*u)
	y := iy + is + 10*u
	// a small pointer up to the icon
	px := ix + is/2
	fillPoly(dst, [][2]float64{{px - 7*u, y + 1}, {px + 7*u, y + 1}, {px, y - 7*u}}, colAccent)
	fillRRect(dst, x, y, w, h, 8*u, colAccent)
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 7*u, colNavy2)
	for i, ln := range lines {
		drawText(dst, ln, x+12*u, y+11*u+float64(i)*19*u+9*u, 13*u, colFg, false, alignLeft)
	}
}

// colourInfoInput closes the caption box on any click (a click on the icon included) or Esc, and reports whether it
// used the input.
func (g *Game) colourInfoInput() bool {
	if !g.colourInfo {
		return false
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		g.colourInfo = false
		return true
	}
	return false
}
