package main

import (
	"math"
	"runtime"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// The right-click menu: the actions that apply to one item (or the Select list), each with its key.
// With the mouse it is about the item under the pointer and the helix stays still until an action is chosen; on empty
// space it is about the folder. With "Right-click spins the item to the front" in Settings (the 1.0 way), or from the
// keyboard, it is about the front item. Arrow keys, Home/End, Enter or Space to choose, Esc to close.

type ctxItem struct {
	label, key string
	off, sep   bool
	plain      bool // the label holds a name: draw it as written (no "&" keyboard-letter marker)
	fn         func()
}

type ctxMenu struct {
	x, y  float64 // where it was asked for (pixels); drawing keeps it on screen
	head  string
	items []ctxItem
	focus int    // -1: nothing lit yet (opened with the mouse)
	on    string // path of the item the menu is about when that is not the front item; "" otherwise
}

func (g *Game) ctxItems(e *entry) []ctxItem {
	mod := "Ctrl+"
	if runtime.GOOS == "darwin" {
		mod = "Cmd+"
	}
	var rows []ctxItem
	sep := func() { rows = append(rows, ctxItem{sep: true}) }
	if e != nil {
		open := "Open"
		if e.Dir {
			open = "Open folder"
		}
		rows = append(rows, ctxItem{label: open, key: "Enter", fn: func() { g.openEntry(e) }})
		rows = append(rows, ctxItem{label: "Show in folder", fn: func() { g.reveal(e) }, off: isRemote(e.Path)})
		if g.pvTabVisible() {
			rows = append(rows, ctxItem{label: "&Preview", key: mod + "P", fn: g.pvToggle})
		}
		sep()
		lbl := "Add to Select list"
		for i := range g.pickList {
			if g.pickList[i].Path == e.Path {
				lbl = "Remove from Select list"
			}
		}
		key := "Space"
		if isAudio(e) {
			key = "" // on a song Space plays and pauses; Shift-click, Insert or keypad + select it
		}
		rows = append(rows, ctxItem{label: lbl, key: key, fn: func() { g.toggleAt(g.sel()) }})
		rows = append(rows, ctxItem{label: "Select &all", key: mod + "A", fn: g.selectAll})
		sep()
		rows = append(rows, ctxItem{label: "&Copy", key: mod + "C", fn: g.copySel})
		rows = append(rows, ctxItem{label: "Cut", key: mod + "X", fn: g.cutSel})
	}
	rows = append(rows, ctxItem{label: "Paste", key: mod + "V", fn: g.paste, off: len(g.clip) == 0 || g.list == nil || g.list.Path == ""})
	if e != nil {
		rows = append(rows, ctxItem{label: "Rename", key: "F2", fn: g.startRename, off: g.flat || len(g.pickList) > 1})
		rows = append(rows, ctxItem{label: "Delete", key: "Delete", fn: g.deleteSel})
		if g.cairnOn() { // csCairn's bedrock: never moved or removed by csCairn
			switch b := g.bedrockOf(e); b.kind {
			case brDirect:
				rows = append(rows, ctxItem{label: "No longer &bedrock", key: mod + "B", fn: g.bedrockToggleFront})
			case brInherited:
				rows = append(rows, ctxItem{label: "Bedrock through " + ellipsize(brShow(b.by), 220*g.sc, 13.5*g.sc, false), off: true, plain: true})
			default:
				rows = append(rows, ctxItem{label: "Make &bedrock", key: mod + "B", fn: g.bedrockToggleFront}) // where it can't be done, choosing it says why
			}
		}
	}
	sep()
	rows = append(rows, ctxItem{label: "New folder", key: "F10", fn: g.startNewFolder})
	rows = append(rows, ctxItem{label: "New file", fn: g.startNewFile})
	return rows
}

func (g *Game) openCtx(x, y float64, viaKey bool) { g.openCtxFor(g.cur(), x, y, viaKey) }

// openCtxAt opens the menu where the mouse was right-clicked, about the item under it (i), or the folder when i < 0.
func (g *Game) openCtxAt(i int, x, y float64) {
	if i < 0 || i >= len(g.view) {
		g.openCtxFor(nil, x, y, false)
		return
	}
	g.openCtxFor(&g.view[i], x, y, false)
	if i != g.sel() {
		g.cm.on = g.view[i].Path
	}
}

func (g *Game) openCtxFor(e *entry, x, y float64, viaKey bool) {
	head := "This folder"
	if e != nil {
		head = e.Name
		if n := len(g.pickList); n > 1 || (n == 1 && g.pickList[0].Path != e.Path) {
			head = fmtN(int64(n)) + " selected"
		}
	}
	m := &ctxMenu{x: x, y: y, head: head, items: g.ctxItems(e), focus: -1}
	if viaKey {
		m.focus = m.step(-1, 1)
	}
	g.cm = m
	g.filterFocus = false
	ebiten.ScheduleFrame()
}

func (g *Game) closeCtx() {
	g.cm = nil
	ebiten.ScheduleFrame()
}

// step finds the next item that is not a separator, starting after from.
func (m *ctxMenu) step(from, d int) int {
	n := len(m.items)
	for k := 1; k <= n; k++ {
		i := ((from+d*k)%n + n) % n
		if !m.items[i].sep {
			return i
		}
	}
	return -1
}

// ctxLayout works out where the panel and each row go, so drawing and clicking agree.
func (g *Game) ctxLayout() (x, y, w, h float64, rows [][4]float64) {
	u, m := g.sc, g.cm
	rowH, sepH, head := 28*u, 9*u, 30*u
	lw, kw := 0.0, 0.0
	for _, it := range m.items {
		if it.sep {
			continue
		}
		lab := it.label
		if !it.plain {
			lab = labelText(lab)
		}
		lw = math.Max(lw, measureW(lab, 13.5*u))
		kw = math.Max(kw, measureW(it.key, 12*u))
	}
	w = math.Min(lw+kw+64*u, float64(g.W)-8*u)
	w = math.Max(w, 230*u)
	h = head + 12*u
	for _, it := range m.items {
		if it.sep {
			h += sepH
		} else {
			h += rowH
		}
	}
	x = math.Max(4*u, math.Min(m.x, float64(g.W)-w-4*u))
	y = math.Max(4*u, math.Min(m.y, float64(g.H)-h-4*u))
	cy := y + 6*u + head
	for _, it := range m.items {
		if it.sep {
			rows = append(rows, [4]float64{})
			cy += sepH
			continue
		}
		rows = append(rows, [4]float64{x + 6*u, cy, w - 12*u, rowH})
		cy += rowH
	}
	return
}

func (g *Game) drawCtx(dst *ebiten.Image) {
	u, m := g.sc, g.cm
	x, y, w, h, rows := g.ctxLayout()
	fillRRect(dst, x-u, y-u, w+2*u, h+2*u, 11*u, colAccent)
	fillRRect(dst, x, y, w, h, 10*u, hex("#0a2147"))
	hd := m.head
	if rs := []rune(hd); measureW(hd, 12*u) > w-24*u {
		for len(rs) > 1 && measureW(string(rs)+"…", 12*u) > w-24*u {
			rs = rs[:len(rs)-1]
		}
		hd = string(rs) + "…"
	}
	drawText(dst, hd, x+14*u, y+6*u+14*u, 12*u, colMute, false, alignLeft)
	rect(dst, x+8*u, y+6*u+28*u, w-16*u, u, withA(colAccent, 0.35))
	for i, it := range m.items {
		r := rows[i]
		if it.sep {
			continue
		}
		hot := i == m.focus
		fg, kfg := colFg, colMute
		if hot && !it.off {
			fillRRect(dst, r[0], r[1], r[2], r[3], 6*u, colAccent)
			fg, kfg = colInk, colInk
		}
		if hot {
			outline(dst, r[0]+u, r[1]+u, r[2]-2*u, r[3]-2*u, 1.5*u, withA(hex("#ffffff"), 0.8))
		}
		if it.off {
			fg, kfg = withA(colFg, 0.45), withA(colMute, 0.45)
		}
		if it.plain {
			drawText(dst, it.label, r[0]+10*u, r[1]+r[3]/2, 13.5*u, fg, false, alignLeft)
		} else {
			drawLabel(dst, it.label, r[0]+10*u, r[1]+r[3]/2, 13.5*u, fg, false, alignLeft)
		}
		if it.key != "" {
			drawText(dst, it.key, r[0]+r[2]-10*u, r[1]+r[3]/2, 12*u, kfg, false, alignRight)
		}
	}
}

func (g *Game) ctxRun(i int) {
	if i < 0 || i >= len(g.cm.items) {
		return
	}
	it := g.cm.items[i]
	if it.off || it.sep {
		return
	}
	on := g.cm.on
	g.closeCtx()
	if on != "" { // the actions work on the front item, so bring this one forward first
		i := -1
		for k := range g.view {
			if g.view[k].Path == on {
				i = k
				break
			}
		}
		if i < 0 {
			g.toast("That item is no longer in this list.")
			return
		}
		g.setTarget(float64(i))
	}
	it.fn()
}

func (g *Game) ctxInput() {
	m := g.cm
	_, _, _, _, rows := g.ctxLayout()
	over := -1
	for i, r := range rows {
		if !m.items[i].sep && g.mx >= r[0] && g.mx <= r[0]+r[2] && g.my >= r[1] && g.my <= r[1]+r[3] {
			over = i
		}
	}
	if over >= 0 && (g.mx != g.lastCtxX || g.my != g.lastCtxY) {
		m.focus = over
	}
	g.lastCtxX, g.lastCtxY = g.mx, g.my
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		if over >= 0 && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			g.ctxRun(over)
		} else {
			g.closeCtx() // a click anywhere else only closes it
		}
		return
	}
	if _, wy := ebiten.Wheel(); wy != 0 {
		g.closeCtx()
		return
	}
	jp := inpututil.IsKeyJustPressed
	switch {
	case jp(ebiten.KeyEscape), jp(ebiten.KeyTab), jp(ebiten.KeyContextMenu), jp(ebiten.KeyF10) && ebiten.IsKeyPressed(ebiten.KeyShift):
		g.closeCtx()
	case rep(ebiten.KeyArrowDown):
		m.focus = m.step(m.focus, 1)
	case rep(ebiten.KeyArrowUp):
		if m.focus < 0 {
			m.focus = m.step(0, -1)
		} else {
			m.focus = m.step(m.focus, -1)
		}
	case jp(ebiten.KeyHome):
		m.focus = m.step(-1, 1)
	case jp(ebiten.KeyEnd):
		m.focus = m.step(0, -1)
	case jp(ebiten.KeyEnter), jp(ebiten.KeyNumpadEnter), jp(ebiten.KeySpace):
		g.ctxRun(m.focus)
	default:
		for _, r := range ebiten.AppendInputChars(nil) { // type the first letter of an item
			if !unicode.IsPrint(r) || unicode.IsSpace(r) {
				continue
			}
			c := strings.ToLower(string(r))
			for k := 1; k <= len(m.items); k++ {
				i := ((m.focus+k)%len(m.items) + len(m.items)) % len(m.items)
				if !m.items[i].sep && strings.HasPrefix(strings.ToLower(labelText(m.items[i].label)), c) {
					m.focus = i
					break
				}
			}
		}
	}
	ebiten.ScheduleFrame()
}
