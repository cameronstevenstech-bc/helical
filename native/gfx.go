package main

import (
	"bytes"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type faceKey struct {
	size int // tenths of a pixel
	bold bool
}

type measKey struct {
	s string
	faceKey
}

var (
	srcReg, srcBold *text.GoTextFaceSource
	srcMono         *text.GoTextFaceSource // Go Mono, for code and plain text in the preview
	monoFaces       = map[int]*text.GoTextFace{}
	faces           = map[faceKey]*text.GoTextFace{}
	measured        = map[measKey][2]float64{}
	white           *ebiten.Image
)

func init() {
	srcReg, _ = text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	srcBold, _ = text.NewGoTextFaceSource(bytes.NewReader(gobold.TTF))
	srcMono, _ = text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	white = ebiten.NewImage(3, 3)
	white.Fill(color.White)
}

func face(size float64, bold bool) *text.GoTextFace {
	k := faceKey{int(math.Round(size * 10)), bold}
	if f, ok := faces[k]; ok {
		return f
	}
	src := srcReg
	if bold {
		src = srcBold
	}
	f := &text.GoTextFace{Source: src, Size: float64(k.size) / 10}
	faces[k] = f
	return f
}

func faceMono(size float64) *text.GoTextFace {
	k := int(math.Round(size * 10))
	if f, ok := monoFaces[k]; ok {
		return f
	}
	f := &text.GoTextFace{Source: srcMono, Size: float64(k) / 10}
	monoFaces[k] = f
	return f
}

// monoAdvance is the width of one character of Go Mono at size.
func monoAdvance(size float64) float64 {
	w, _ := text.Measure("MMMMMMMMMM", faceMono(size), 0)
	return w / 10
}

// drawTextMono draws s left-aligned in Go Mono, vertically centred on y.
func drawTextMono(dst *ebiten.Image, s string, x, y, size float64, c color.Color) {
	if s == "" {
		return
	}
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y-size*0.62)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(dst, s, faceMono(size), op)
}

// wrapMono breaks text into lines of at most maxW for Go Mono at size: tabs become four spaces and long lines are
// cut at the width (code keeps its spaces, so it is not wrapped at words).
func wrapMono(s string, maxW, size float64) []string {
	cols := max(8, int(maxW/monoAdvance(size)))
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\t", "    "), "\n") {
		rs := []rune(l)
		if len(rs) == 0 {
			out = append(out, "")
			continue
		}
		for len(rs) > cols {
			out = append(out, string(rs[:cols]))
			rs = rs[cols:]
		}
		out = append(out, string(rs))
	}
	return out
}

func measure(s string, size float64, bold bool) (w, h float64) {
	k := measKey{s, faceKey{int(math.Round(size * 10)), bold}}
	if m, ok := measured[k]; ok {
		return m[0], m[1]
	}
	if len(measured) > 6000 {
		measured = map[measKey][2]float64{}
	}
	w, h = text.Measure(s, face(size, bold), 0)
	measured[k] = [2]float64{w, h}
	return
}

const (
	alignLeft = iota
	alignRight
	alignCenter
)

// drawText draws s with its vertical centre at y.
func drawText(dst *ebiten.Image, s string, x, y, size float64, c color.Color, bold bool, align int) float64 {
	if s == "" {
		return 0
	}
	w, h := measure(s, size, bold)
	switch align {
	case alignRight:
		x -= w
	case alignCenter:
		x -= w / 2
	}
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y-h/2)
	op.ColorScale.ScaleWithColor(c)
	text.Draw(dst, s, face(size, bold), op)
	return w
}

// drawLabel draws a control's label, which may mark its keyboard letter with "&" ("&Servers" for Ctrl+S): the "&"
// is not shown, and the letter after it is underlined. Only for fixed labels; names of files go through drawText.
func drawLabel(dst *ebiten.Image, s string, x, y, size float64, c color.Color, bold bool, align int) float64 {
	i := strings.IndexByte(s, '&')
	if i < 0 || i == len(s)-1 {
		return drawText(dst, s, x, y, size, c, bold, align)
	}
	plain := s[:i] + s[i+1:]
	w := drawText(dst, plain, x, y, size, c, bold, align)
	switch align {
	case alignRight:
		x -= w
	case alignCenter:
		x -= w / 2
	}
	_, n := utf8.DecodeRuneInString(s[i+1:])
	pre, _ := measure(s[:i], size, bold)
	cw, _ := measure(s[i+1:i+1+n], size, bold)
	t := math.Max(1, size/13)
	rect(dst, math.Round(x+pre), math.Round(y+size*0.56), math.Max(cw, t*2), t, c)
	return w
}

// labelText is a label without its "&" marker (for measuring).
func labelText(s string) string { return strings.Replace(s, "&", "", 1) }

// ellipsize shortens s with … so that it fits in maxW.
func ellipsize(s string, maxW, size float64, bold bool) string {
	if w, _ := measure(s, size, bold); w <= maxW {
		return s
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if w, _ := measure(string(r[:mid])+"…", size, bold); w <= maxW {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(r[:lo]) + "…"
}

// wrap splits s into lines no wider than maxW, breaking at spaces when possible and anywhere otherwise.
func wrap(s string, maxW, size float64) []string {
	var lines []string
	cur := ""
	for _, r := range []rune(s) {
		next := cur + string(r)
		if w, _ := measure(next, size, false); w > maxW && cur != "" {
			if i := lastSpace(cur); i > 0 && r != ' ' {
				lines = append(lines, cur[:i])
				cur = cur[i+1:] + string(r)
			} else {
				lines = append(lines, cur)
				cur = string(r)
			}
			continue
		}
		cur = next
	}
	if cur != "" || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

func lastSpace(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == ' ' {
			return i
		}
	}
	return -1
}

func fillPath(dst *ebiten.Image, p *vector.Path, c color.Color) {
	var vs []ebiten.Vertex
	var is []uint16
	vs, is = p.AppendVerticesAndIndicesForFilling(vs, is)
	r, g, b, a := c.RGBA()
	for i := range vs {
		vs[i].SrcX, vs[i].SrcY = 1, 1
		vs[i].ColorR, vs[i].ColorG, vs[i].ColorB, vs[i].ColorA = float32(r)/65535, float32(g)/65535, float32(b)/65535, float32(a)/65535
	}
	dst.DrawTriangles(vs, is, white, &ebiten.DrawTrianglesOptions{AntiAlias: true, FillRule: ebiten.FillRuleNonZero})
}

func rrectPath(x, y, w, h, r float64) *vector.Path {
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	X, Y, W, H, R := float32(x), float32(y), float32(w), float32(h), float32(r)
	p := &vector.Path{}
	p.MoveTo(X+R, Y)
	p.LineTo(X+W-R, Y)
	p.QuadTo(X+W, Y, X+W, Y+R)
	p.LineTo(X+W, Y+H-R)
	p.QuadTo(X+W, Y+H, X+W-R, Y+H)
	p.LineTo(X+R, Y+H)
	p.QuadTo(X, Y+H, X, Y+H-R)
	p.LineTo(X, Y+R)
	p.QuadTo(X, Y, X+R, Y)
	p.Close()
	return p
}

// Rounded rectangles are drawn by a tiny shader (signed-distance field): one cheap pass, smooth edges,
// no offscreen anti-aliasing buffer.
const rrSrc = `//kage:unit pixels

package main

var Origin vec2
var Size vec2
var Radius float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	p := dst.xy - Origin - Size/2
	q := abs(p) - (Size/2 - vec2(Radius))
	d := length(max(q, vec2(0))) + min(max(q.x, q.y), 0) - Radius
	return color * clamp(0.5-d, 0, 1)
}
`

var rrShader *ebiten.Shader

func fillRRect(dst *ebiten.Image, x, y, w, h, r float64, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	if rrShader == nil {
		var err error
		if rrShader, err = ebiten.NewShader([]byte(rrSrc)); err != nil {
			panic(err)
		}
	}
	r = math.Min(r, math.Min(w, h)/2)
	ox, oy := math.Floor(x)-1, math.Floor(y)-1
	op := &ebiten.DrawRectShaderOptions{}
	op.GeoM.Translate(ox, oy)
	op.Uniforms = map[string]any{
		"Origin": []float32{float32(x), float32(y)},
		"Size":   []float32{float32(w), float32(h)},
		"Radius": float32(r),
	}
	op.ColorScale.ScaleWithColor(c)
	dst.DrawRectShader(int(math.Ceil(x+w-ox))+1, int(math.Ceil(y+h-oy))+1, rrShader, op)
}

// batch collects line quads so that many lines cost a single draw call.
type batch struct {
	vs []ebiten.Vertex
	is []uint16
}

func (b *batch) line(x0, y0, x1, y1, w float64, c color.Color) {
	dx, dy := x1-x0, y1-y0
	l := math.Hypot(dx, dy)
	if l == 0 || len(b.vs) > 60000 {
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	r, g, bl, a := c.RGBA()
	cr, cg, cb, ca := float32(r)/65535, float32(g)/65535, float32(bl)/65535, float32(a)/65535
	base := uint16(len(b.vs))
	for _, p := range [4][2]float64{{x0 + nx, y0 + ny}, {x0 - nx, y0 - ny}, {x1 + nx, y1 + ny}, {x1 - nx, y1 - ny}} {
		b.vs = append(b.vs, ebiten.Vertex{DstX: float32(p[0]), DstY: float32(p[1]), SrcX: 1, SrcY: 1, ColorR: cr, ColorG: cg, ColorB: cb, ColorA: ca})
	}
	b.is = append(b.is, base, base+1, base+2, base+1, base+3, base+2)
}

// halfDisc adds a half disc of radius r centred on (x, y): the half that faces start (an angle) through 180 degrees.
func (b *batch) halfDisc(x, y, start, r float64, c color.Color) {
	if r <= 0 || len(b.vs) > 60000 {
		return
	}
	cr, cg, cb, ca := c.RGBA()
	fr, fg, fb, fa := float32(cr)/65535, float32(cg)/65535, float32(cb)/65535, float32(ca)/65535
	const n = 12
	base := uint16(len(b.vs))
	b.vs = append(b.vs, ebiten.Vertex{DstX: float32(x), DstY: float32(y), SrcX: 1, SrcY: 1, ColorR: fr, ColorG: fg, ColorB: fb, ColorA: fa})
	for i := 0; i <= n; i++ {
		a := start + math.Pi*float64(i)/n
		b.vs = append(b.vs, ebiten.Vertex{DstX: float32(x + r*math.Cos(a)), DstY: float32(y + r*math.Sin(a)), SrcX: 1, SrcY: 1, ColorR: fr, ColorG: fg, ColorB: fb, ColorA: fa})
	}
	for i := 0; i < n; i++ {
		b.is = append(b.is, base, base+1+uint16(i), base+2+uint16(i))
	}
}

func (b *batch) flush(dst *ebiten.Image) {
	if len(b.is) > 0 {
		dst.DrawTriangles(b.vs, b.is, white, &ebiten.DrawTrianglesOptions{AntiAlias: true})
	}
	b.vs, b.is = b.vs[:0], b.is[:0]
}

// fillPoly fills a convex polygon without anti-aliasing (cheap; used for the page icon).
func fillPoly(dst *ebiten.Image, pts [][2]float64, c color.Color) {
	r, g, bl, a := c.RGBA()
	cr, cg, cb, ca := float32(r)/65535, float32(g)/65535, float32(bl)/65535, float32(a)/65535
	var vs []ebiten.Vertex
	var is []uint16
	for i, p := range pts {
		vs = append(vs, ebiten.Vertex{DstX: float32(p[0]), DstY: float32(p[1]), SrcX: 1, SrcY: 1, ColorR: cr, ColorG: cg, ColorB: cb, ColorA: ca})
		if i >= 2 {
			is = append(is, 0, uint16(i-1), uint16(i))
		}
	}
	dst.DrawTriangles(vs, is, white, nil)
}

func line(dst *ebiten.Image, x0, y0, x1, y1, w float64, c color.Color) {
	vector.StrokeLine(dst, float32(x0), float32(y0), float32(x1), float32(y1), float32(w), c, true)
}

func rect(dst *ebiten.Image, x, y, w, h float64, c color.Color) {
	vector.DrawFilledRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
}

// drawIcon draws a folder or file icon centred on (x, y) and returns its half width and half height.
func drawIcon(dst *ebiten.Image, e *entry, x, y, sc float64, c color.NRGBA, glow bool) (hw, hh float64) {
	dark := color.NRGBA{0, 0, 0, 90}
	if e.Dir {
		w, h, tab := 36*sc, 26*sc, 13*sc
		hw, hh = w/2, h/2+2*sc
		l, top := x-w/2, y-h/2
		if glow {
			for i := 3; i >= 1; i-- {
				g := float64(i) * 4 * sc
				fillRRect(dst, l-g, top-g, w+2*g, h+2*g, 6*sc+g, withA(c, 0.07))
			}
		}
		fillRRect(dst, l, top-3*sc, tab, 8*sc, 2*sc, withA(c, 0.7))
		fillRRect(dst, l-sc*0.6, top+0.4*sc, w+1.2*sc, h+1.2*sc, 4.5*sc, dark)
		fillRRect(dst, l, top+1*sc, w, h-1*sc, 4*sc, c)
		return
	}
	w, h, f := 26*sc, 32*sc, 8*sc
	hw, hh = w/2, h/2
	l, top := x-w/2, y-h/2
	if glow {
		for i := 3; i >= 1; i-- {
			g := float64(i) * 4 * sc
			fillRRect(dst, l-g, top-g, w+2*g, h+2*g, 4*sc+g, withA(c, 0.07))
		}
	}
	fillPoly(dst, [][2]float64{{l, top}, {l + w - f, top}, {l + w, top + f}, {l + w, top + h}, {l, top + h}}, c)
	fillPoly(dst, [][2]float64{{l + w - f, top}, {l + w - f, top + f}, {l + w, top + f}}, color.NRGBA{255, 255, 255, 140})
	txt := e.Ext
	if len(txt) > 4 {
		txt = txt[:4]
	}
	if txt != "" {
		fs := math.Min(9*sc, (w-4*sc)/math.Max(2, float64(len(txt)))*1.6)
		if fs >= 5 {
			drawText(dst, upper(txt), x, y+h*0.22, fs, color.NRGBA{3, 12, 26, 215}, true, alignCenter)
		}
	}
	return
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func lerpCol(a, b color.NRGBA, t float64) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

func clamp(v, a, b float64) float64 { return math.Min(b, math.Max(a, v)) }
