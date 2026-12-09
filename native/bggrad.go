package main

import (
	"image/color"
	"math"
)

// bgPixels renders the same background as the browser build's CSS:
//
//	radial-gradient(ellipse at 40% 45%, #0d3a73 0%, #07254d 45%, #040f1f 100%)   (farthest-corner)
//
// plus the header bar's 90deg linear gradient (navy -> navy2) over the top headerH pixels.
// It returns opaque RGBA bytes (W*H*4). A tiny ordered dither hides banding on dark gradients.
func bgPixels(w, h int, headerH float64) []byte { return bgPixelsStops(w, h, headerH, bgStops) }

// bgPixelsStops is bgPixels with other gradient colours (Match my desktop theme).
func bgPixelsStops(w, h int, headerH float64, stops [3]color.NRGBA) []byte {
	px := make([]byte, w*h*4)
	if w <= 0 || h <= 0 {
		return px
	}
	pos := [3]float64{0, 0.45, 1}
	cx, cy := float64(w)*0.4, float64(h)*0.45
	// CSS "ellipse farthest-corner": farthest-side radii scaled by sqrt2 so the ellipse reaches the far corner.
	rx := math.Max(cx, float64(w)-cx) * math.Sqrt2
	ry := math.Max(cy, float64(h)-cy) * math.Sqrt2
	bayer := [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	hh := int(headerH)
	for y := 0; y < h; y++ {
		dy := (float64(y) + 0.5 - cy) / ry
		row := y * w * 4
		for x := 0; x < w; x++ {
			var r, g, b float64
			if y < hh {
				t := float64(x) / float64(w)
				r = float64(colNavy.R) + (float64(colNavy2.R)-float64(colNavy.R))*t
				g = float64(colNavy.G) + (float64(colNavy2.G)-float64(colNavy.G))*t
				b = float64(colNavy.B) + (float64(colNavy2.B)-float64(colNavy.B))*t
			} else {
				dx := (float64(x) + 0.5 - cx) / rx
				d := math.Min(1, math.Sqrt(dx*dx+dy*dy))
				i := 0
				if d >= pos[1] {
					i = 1
				}
				t := (d - pos[i]) / (pos[i+1] - pos[i])
				a, c := stops[i], stops[i+1]
				r = float64(a.R) + (float64(c.R)-float64(a.R))*t
				g = float64(a.G) + (float64(c.G)-float64(a.G))*t
				b = float64(a.B) + (float64(c.B)-float64(a.B))*t
			}
			n := (bayer[y&3][x&3]+0.5)/16 - 0.5 // -0.5..0.5
			o := row + x*4
			px[o] = uint8(math.Max(0, math.Min(255, math.Floor(r+0.5+n))))
			px[o+1] = uint8(math.Max(0, math.Min(255, math.Floor(g+0.5+n))))
			px[o+2] = uint8(math.Max(0, math.Min(255, math.Floor(b+0.5+n))))
			px[o+3] = 255
		}
	}
	return px
}
