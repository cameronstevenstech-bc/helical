package main

import (
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// filterPresets fill the filter with the usual file types of a kind. A fixed list (no editor): anything else can be
// typed, in the same form. Shift-click adds a preset to what is already there.
var filterPresets = []struct{ label, pattern string }{
	{"Pictures", "*.jpg;*.jpeg;*.png;*.gif;*.webp;*.bmp;*.tif;*.tiff;*.heic;*.avif"},
	{"Documents", "*.pdf;*.doc;*.docx;*.odt;*.rtf;*.txt;*.md;*.pages;*.epub"},
	{"Spreadsheets", "*.xls;*.xlsx;*.xlsm;*.ods;*.csv;*.tsv;*.numbers"},
	{"Presentations", "*.ppt;*.pptx;*.odp;*.key"},
	{"Audio", "*.mp3;*.wav;*.ogg;*.flac;*.m4a;*.aac;*.opus;*.wma;*.aiff"},
	{"Video", "*.mp4;*.mkv;*.mov;*.avi;*.webm;*.m4v;*.wmv;*.mpg;*.mpeg"},
	{"Drawings", "*.svg;*.ai;*.eps;*.dxf;*.dwg;*.odg;*.vsd;*.vsdx;*.drawio;*.psd;*.xcf;*.kra"},
	{"Archives", "*.zip;*.7z;*.rar;*.tar;*.gz;*.tgz;*.xz;*.bz2;*.iso"},
	{"Scripts and code", "*.sh;*.ps1;*.bat;*.cmd;*.py;*.js;*.ts;*.go;*.rs;*.c;*.cpp;*.h;*.java;*.cs"},
	{"Playlists", "*.m3u;*.m3u8"},
}

// pickPreset puts a preset in the filter, or adds it to what is there when add is set.
func (g *Game) pickPreset(pattern string, add bool) {
	cur := strings.Trim(g.filter, "; \t")
	if add && cur != "" {
		have := map[string]bool{}
		for _, t := range strings.Split(strings.ToLower(cur), ";") {
			have[strings.TrimSpace(t)] = true
		}
		for _, t := range strings.Split(pattern, ";") {
			if !have[t] {
				cur += ";" + t
			}
		}
		pattern = cur
	}
	g.setFilter(pattern)
	g.filterPin = true
	g.filterFocus = false
}

// drawFilterPresets draws the open preset list under the filter bar.
func (g *Game) drawFilterPresets(dst *ebiten.Image) {
	if !g.presetsOpen || g.filterT < 0.6 {
		return
	}
	u := g.sc
	bx, by, bw, bh := g.filterBar[0], g.filterBar[1], g.filterBar[2], g.filterBar[3]
	rowH := 30 * u
	w := math.Max(bw, 360*u)
	h := float64(len(filterPresets))*rowH + 34*u
	x := math.Max(8*u, bx+bw-w)
	y := by + bh + 4*u
	g.presetsAt = [4]float64{x, y, w, h}
	fillRRect(dst, x, y, w, h, 8*u, colAccent)
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 7*u, colNavy2)
	for i, p := range filterPresets {
		ry := y + 4*u + float64(i)*rowH
		hot := g.mx >= x && g.mx < x+w && g.my >= ry && g.my < ry+rowH
		if hot {
			fillRRect(dst, x+4*u, ry, w-8*u, rowH, 5*u, withA(colAccent, 0.25))
		}
		lw := drawText(dst, p.label, x+14*u, ry+rowH/2, 13*u, colFg, true, alignLeft)
		pat := strings.ReplaceAll(p.pattern, ";", "  ")
		drawText(dst, ellipsize(pat, w-lw-40*u, 11*u, false), x+26*u+lw, ry+rowH/2, 11*u, colMute, false, alignLeft)
		pp := p.pattern
		g.addRegion(x, ry, w, rowH, func() { g.pickPreset(pp, ebiten.IsKeyPressed(ebiten.KeyShift)) })
	}
	drawText(dst, "Shift-click adds to the filter · or type your own, e.g. *.jpg;*.gif", x+14*u, y+h-15*u, 11*u, colMute, false, alignLeft)
}

// filterPresetsInput: while the list is open, a click picks a preset (or closes the list when it lands outside it),
// and Esc closes it. Reports whether it used the input.
func (g *Game) filterPresetsInput() bool {
	if !g.presetsOpen {
		return false
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.presetsOpen = false
		return true
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		a := g.presetsAt
		g.presetsOpen = false
		if g.mx >= a[0] && g.mx < a[0]+a[2] && g.my >= a[1] && g.my < a[1]+a[3] {
			g.clickRegion(g.mx, g.my)
		}
		return true
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		g.presetsOpen = false
		return true
	}
	return false
}
