package main

import (
	"image/color"
	"math"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
)

// The help slide-out: a tab at the left edge under the File actions tab (F1 toggles it). When open, the panel sits
// beside a ghosted tab left at the original spot (it closes the panel, so the pointer need not move) and the live
// tab travels with the panel's right edge. The text matches the browser build.

type helpRow struct{ what, key string }
type helpGroup struct {
	title string
	rows  []helpRow
}

func helpGroups(bedrock bool) []helpGroup {
	mod := "Ctrl+"
	if runtime.GOOS == "darwin" {
		mod = "Cmd+"
	}
	act := []helpRow{{"Copy, Cut, Paste", mod + "C / X / V"}, {"Rename, Delete", "F2, Delete"}, {"New folder", "F10"}, {"Actions menu", "Right-click, Menu key"}, {"File actions bar", "F9"}}
	if bedrock { // only when csCairn is installed and set up
		act = append(act, helpRow{"Bedrock on or off (csCairn)", mod + "B"})
	}
	return []helpGroup{
		{"Move", []helpRow{{"Scroll or arrow keys", "Up / down"}, {"Jump to a name", "type a letter"}, {"Up a folder", "Backspace, Alt+Up"}, {"Home folder", "~"}, {"Filter", "/"}, {"Refresh this folder", "F5"}}},
		{"Open and select", []helpRow{{"Bring forward, then open", "Click"}, {"Run a script (asks first)", "Shift+Enter"}, {"Select or unselect", "Space, Shift-click"}, {"Play or pause music", "Shift+Space"}, {"Next or previous track", "Shift+→, Shift+←"}, {"Select all", mod + "A"}, {"Preview on or off", mod + "P"}}},
		{"Act", act},
		{"Other", []helpRow{{"Servers (SFTP, FTPS)", mod + "S"}, {"Settings", ","}, {"About", "?"}, {"Full screen", "F11"}, {"This help", "F1"}}},
	}
}

func (g *Game) toggleHelp() {
	g.help = !g.help
	ebiten.ScheduleFrame()
}

const helpSite = "https://cstevens.ca"

func (g *Game) drawHelp(dst *ebiten.Image) {
	u := g.sc
	_, oy, _, oh, tabW, _ := g.opsGeom() // the help tabs are the same size as the File actions tab
	tabH := oh
	ty := oy + oh + 10*u // just below the File actions slide-out
	if !g.help {
		g.helpTab(dst, -12*u, tabW, 0, ty, tabH, tabW/2, 1, 1)
		return
	}
	groups := helpGroups(g.cairnOn())
	ph := 14*u + 24*u + 30*u + 16*u // top padding, heading, the link line, bottom padding
	for _, gr := range groups {
		ph += 17*u + float64(len(gr.rows))*20*u + 8*u
	}
	pw := math.Min(330*u, float64(g.W)-tabW-8*u)
	ph = math.Min(ph, float64(g.H)-ty-40*u)
	g.helpTab(dst, pw-24*u, pw+tabW, pw, ty, tabH, pw+tabW/2, -1, 1) // tucked well under the panel's right edge, top level with the panel; travels with it
	fillRRect(dst, 0, ty, pw, ph, 10*u, colAccent)
	fillRRect(dst, 0, ty+u, pw-u, ph-2*u, 9*u, hex("#0a2147"))
	rect(dst, 0, ty+u, 12*u, ph-2*u, hex("#0a2147")) // square off the left edge: it sits flush with the window
	g.addRegion(0, ty, pw, ph, func() {})            // clicks stop on the panel
	x, y := 34*u, ty+14*u+9*u
	drawText(dst, "Help and shortcuts", x, y, 15*u, colFg, true, alignLeft)
	y += 24 * u
	for _, gr := range groups {
		if y+16*u > ty+ph-30*u {
			break
		}
		drawText(dst, gr.title, x, y, 11.5*u, colMute, false, alignLeft)
		y += 17 * u
		for _, r := range gr.rows {
			drawText(dst, r.what, x, y, 12.5*u, colFg, false, alignLeft)
			drawText(dst, r.key, pw-18*u, y, 12.5*u, colMute, false, alignRight)
			y += 20 * u
		}
		y += 8 * u
	}
	// the website, bottom right, quiet until you point at it
	lw, _ := measure(helpSite, 11.5*u, false)
	lx, ly := pw-18*u, ty+ph-20*u
	hot := g.mx >= lx-lw-4*u && g.mx <= lx+4*u && g.my >= ly-10*u && g.my <= ly+10*u
	lc := withA(colMute, 0.8)
	if hot {
		lc = colFg
		rect(dst, lx-lw, ly+8*u, lw, u, lc)
	}
	drawText(dst, helpSite, lx, ly, 11.5*u, lc, false, alignRight)
	drawText(dst, "Version "+version, 34*u, ly, 11.5*u, withA(colMute, 0.8), false, alignLeft) // the version, bottom left, quiet
	g.addRegion(lx-lw-4*u, ly-10*u, lw+8*u, 20*u, func() {
		if err := shellOpen(helpSite); err != nil {
			g.toast("Could not open " + helpSite)
		}
	})
	g.helpTab(dst, -12*u, tabW, 0, ty, tabH, tabW/2, -1, 0.4) // the ghost: same spot as when closed, on top of the panel
}

// helpTab draws one tab spanning x0..x1 with a chevron at cx pointing dir (1 = right), and makes the part from rx
// onward a click target that toggles the panel.
func (g *Game) helpTab(dst *ebiten.Image, x0, x1, rx, y, h, cx, dir, alpha float64) {
	u := g.sc
	fillRRect(dst, x0, y, x1-x0, h, 10*u, withA(colAccent, 0.4*alpha))
	fillRRect(dst, x0+u, y+u, x1-x0-2*u, h-2*u, 9*u, color.NRGBA{4, 16, 31, 235})
	var b batch
	cy := y + h/2
	b.line(cx-2.5*u*dir, cy-6*u, cx+2.5*u*dir, cy, 1.8*u, withA(colFg, 0.85*alpha))
	b.line(cx+2.5*u*dir, cy, cx-2.5*u*dir, cy+6*u, 1.8*u, withA(colFg, 0.85*alpha))
	b.flush(dst)
	g.addRegion(math.Max(rx, 0), y, x1-math.Max(rx, 0), h, g.toggleHelp)
}
