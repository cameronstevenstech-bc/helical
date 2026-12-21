package main

// Native window side of New Folder, Copy and Paste, and of multi-select. The copying itself is fileops.go.
//
// Plain click still opens an item. Ctrl-click adds or removes one item; Shift-click selects a range from the
// anchor; Shift+arrows grow the range; Ctrl+A selects all; Esc clears. Ctrl+C copies the selection (or the item at
// the front when nothing is selected), Ctrl+V pastes into the folder you are in, F10 or Ctrl+Shift+N makes a folder.

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

var colPick = color.NRGBA{255, 209, 102, 255}

type opMsg struct {
	dest      string
	res       *opResult
	err       error
	cancelled bool
	kind      string      // "paste", "move", "zip" or "movezip"
	sources   []string    // playlist: the music it was made from
	pv        *delPreview // "delpreview": what a delete would remove
	paths     []string    // "delpreview": the items asked about
}

func (g *Game) isPicked(e *entry) bool { return g.picked[e.Path] }

// The Select list is cumulative: it keeps what was picked in any folder, in the order it was added, until it is
// cleared. picked answers "is this path in the list?" quickly; pickList keeps the order and what the panel shows.
func (g *Game) pick(e *entry) {
	if e == nil || g.picked[e.Path] {
		return
	}
	g.picked[e.Path] = true
	g.pickList = append(g.pickList, *e)
}

func (g *Game) unpick(path string) {
	if !g.picked[path] {
		return
	}
	delete(g.picked, path)
	for i := range g.pickList {
		if g.pickList[i].Path == path {
			g.pickList = append(g.pickList[:i], g.pickList[i+1:]...)
			break
		}
	}
}

// addAt adds the item at index i to the list (Shift-click; it does not open the item).
func (g *Game) addAt(i int) {
	if i < 0 || i >= len(g.view) {
		return
	}
	g.pick(&g.view[i])
	g.anchor = g.view[i].Path
}

func (g *Game) toggleAt(i int) {
	if i < 0 || i >= len(g.view) {
		return
	}
	e := &g.view[i]
	if g.picked[e.Path] {
		g.unpick(e.Path)
	} else {
		g.pick(e)
	}
	g.anchor = e.Path
}

// pickSpan adds every item between two positions (Shift+arrows: the items you pass over).
func (g *Game) pickSpan(from, to int) {
	for k := min(from, to); k <= max(from, to); k++ {
		if k >= 0 && k < len(g.view) {
			g.pick(&g.view[k])
		}
	}
}

func (g *Game) selectAll() {
	for i := range g.view {
		g.pick(&g.view[i])
	}
}

func (g *Game) clearPicked() bool {
	if len(g.pickList) == 0 {
		return false
	}
	g.picked, g.pickList = map[string]bool{}, nil
	return true
}

// itemsForAction is the Select list or, with nothing selected, the item at the front of the helix.
func (g *Game) itemsForAction() []*entry {
	var out []*entry
	if len(g.pickList) > 0 {
		for i := range g.pickList {
			out = append(out, &g.pickList[i])
		}
		return out
	}
	if e := g.cur(); e != nil {
		out = append(out, e)
	}
	return out
}

func (g *Game) copySel() { g.setClip(false) }
func (g *Game) cutSel()  { g.setClip(true) }

// setClip remembers the Select list (or the front item) for Paste. With cut, Paste moves them; nothing moves before.
func (g *Game) setClip(cut bool) {
	it := g.itemsForAction()
	if len(it) == 0 {
		if cut {
			g.toast("Nothing to cut")
		} else {
			g.toast("Nothing to copy")
		}
		return
	}
	g.clip, g.cut = g.clip[:0], cut
	for _, e := range it {
		g.clip = append(g.clip, e.Path)
	}
	what := fmtN(int64(len(it))) + " items"
	if len(it) == 1 {
		what = "“" + it[0].Name + "”"
	}
	if cut {
		g.toast("Cut " + what + ": Paste moves them (nothing moves until then)")
	} else {
		g.toast("Copied " + what)
	}
}

// bigMove is how many items a move must reach before it asks first. Moving removes originals, so only moves ask.
const bigMove = 1000

func (g *Game) paste() { g.pasteC(false) }

func (g *Game) pasteC(confirmed bool) {
	if len(g.clip) == 0 || g.pasting != nil {
		return
	}
	if g.list == nil || g.list.Path == "" {
		g.toast("Open a folder to paste into")
		return
	}
	if !g.checkWritable(g.list.Path, "paste") {
		return
	}
	if g.cut && anyRemote(g.list.Path, g.clip) {
		g.toast("Moving to or from a server is not available yet: Copy, Paste, then delete the originals")
		return
	}
	if g.cut && !confirmed && len(g.clip) >= bigMove {
		g.modal = &modalState{title: "Move " + fmtN(int64(len(g.clip))) + " items?", ok: "Move",
			body: "Paste will move " + fmtN(int64(len(g.clip))) + " items here. Each original is removed once its copy is complete.",
			fn:   func() { g.pasteC(true) }}
		return
	}
	dest, src, mv := g.list.Path, append([]string(nil), g.clip...), g.cut
	ctx, cancel := context.WithCancel(context.Background())
	g.pasting = cancel
	kind, verb := "paste", "Copying"
	if mv {
		kind, verb = "move", "Moving"
	}
	g.toastMsg, g.toastUntil = verb+"… (Esc cancels)", time.Now().Add(10*time.Minute)
	go func() {
		var res *opResult
		var err error
		if mv {
			res, err = moveInto(ctx, dest, src)
		} else {
			res, err = copyInto(ctx, dest, src)
		}
		g.opCh <- opMsg{dest: dest, res: res, err: err, cancelled: ctx.Err() != nil, kind: kind}
		ebiten.ScheduleFrame()
	}()
}

// zipSel makes a zip of the Select list (or the front item) in the current folder. With move (Shift held) the
// originals are removed once the zip has been read back and checked.
func (g *Game) zipSel(move bool) { g.zipSelC(move, false) }

func (g *Game) zipSelC(move, confirmed bool) {
	if g.pasting != nil {
		return
	}
	if g.list == nil || g.list.Path == "" {
		g.toast("Open a folder to make the zip in")
		return
	}
	it := g.itemsForAction()
	if len(it) == 0 {
		g.toast("Nothing to zip")
		return
	}
	if !g.checkWritable(g.list.Path, "make a zip") {
		return
	}
	if move && !confirmed && len(it) >= bigMove {
		g.modal = &modalState{title: "Move " + fmtN(int64(len(it))) + " items to a zip?", ok: "Move to Zip",
			body: "Move to Zip will remove " + fmtN(int64(len(it))) + " original items once the zip has been read back and checked.",
			fn:   func() { g.zipSelC(true, true) }}
		return
	}
	src := make([]string, 0, len(it))
	for _, e := range it {
		src = append(src, e.Path)
	}
	dest := g.list.Path
	ctx, cancel := context.WithCancel(context.Background())
	g.pasting = cancel
	kind, msg := "zip", "Zipping"
	if move {
		kind, msg = "movezip", "Moving to a zip"
	}
	g.toastMsg, g.toastUntil = msg+"… (Esc cancels)", time.Now().Add(10*time.Minute)
	go func() {
		res, err := zipInto(ctx, dest, src, move)
		g.opCh <- opMsg{dest: dest, res: res, err: err, cancelled: ctx.Err() != nil, kind: kind}
		ebiten.ScheduleFrame()
	}()
}

func (g *Game) finishPaste(m opMsg) {
	g.pasting = nil
	if m.kind == "delpreview" {
		g.confirmDelete(m)
		return
	}
	if m.kind == "delete" {
		g.finishDelete(m)
		return
	}
	msg := ""
	switch {
	case m.res == nil && m.err != nil:
		msg = m.err.Error()
	default:
		r := m.res
		isZip := m.kind == "zip" || m.kind == "movezip"
		if m.kind == "m3ufix" && len(r.Created) > 0 {
			if g.list != nil && g.list.Path == m.dest {
				g.navigateOpt(m.dest, r.Created[0], true, g.flat)
			}
			g.toast(r.Skipped[0])
			g.toastUntil = time.Now().Add(12 * time.Second)
			return
		}
		if m.kind == "playlist" && len(r.Created) > 0 {
			msg = "Playlist “" + baseName(r.Created[0]) + "” saved in " + m.dest + " (" + fmtN(int64(r.Items)) + " tracks) and selected. To copy it with its music, open its details and press Select tracks"
			if len(r.Skipped) > 0 {
				msg += " · " + r.Skipped[0]
			}
			g.pasting = nil
			for _, p := range m.sources { // only the playlist stays selected, so a Copy does not drag the music along by accident
				g.unpick(p)
			}
			g.pendingPick, g.pickNew = r.Created, true
			if g.list != nil && g.list.Path == m.dest {
				g.navigateOpt(m.dest, r.Created[0], true, g.flat)
			}
			g.toast(msg)
			g.toastUntil = time.Now().Add(9 * time.Second)
			return
		}
		verb := "Pasted"
		if m.kind == "move" {
			verb = "Moved"
		}
		for _, p := range r.Removed { // the originals are gone: forget them
			g.unpick(p)
		}
		if m.kind == "move" {
			kept := g.clip[:0]
			gone := map[string]bool{}
			for _, p := range r.Removed {
				gone[p] = true
			}
			for _, p := range g.clip {
				if !gone[p] {
					kept = append(kept, p)
				}
			}
			g.clip = kept
			if len(g.clip) == 0 {
				g.cut = false
			}
		}
		switch {
		case m.cancelled && isZip:
			msg = "Zip cancelled. Nothing was removed."
		case m.cancelled && m.kind == "move":
			msg = "Move cancelled. Anything already moved stays moved."
		case m.cancelled:
			msg = "Paste cancelled. Anything already copied was kept."
		case isZip && len(r.Created) > 0 && m.kind == "movezip":
			msg = "Moved " + fmtN(int64(r.Moved)) + " into “" + baseName(r.Created[0]) + "”"
		case isZip && len(r.Created) > 0:
			msg = "Zipped into “" + baseName(r.Created[0]) + "”"
		case len(r.Created) == 0:
			msg = "Nothing was " + strings.ToLower(verb)
		case len(r.Created) == 1:
			msg = verb + " “" + baseName(r.Created[0]) + "”"
		default:
			msg = verb + " " + fmtN(int64(len(r.Created))) + " items"
		}
		if !m.cancelled {
			if r.Renamed > 0 {
				msg += fmt.Sprintf(" (%d renamed so nothing was overwritten)", r.Renamed)
			}
			if len(r.Skipped) > 0 {
				msg += fmt.Sprintf(" · %d skipped: %s", len(r.Skipped)+r.More, r.Skipped[0])
			}
		}
		if g.list != nil && g.list.Path == m.dest {
			g.pendingPick = r.Created
			focus := ""
			if len(r.Created) > 0 {
				focus = r.Created[0]
			}
			g.navigateOpt(m.dest, focus, true, g.flat)
		}
	}
	g.toast(msg)
	if m.res != nil && len(m.res.Skipped) > 0 {
		g.toastUntil = time.Now().Add(9 * time.Second)
	}
}

// applyPicks runs after a folder has loaded. The Select list carries over between folders; made or pasted items are
// not added to it.
func (g *Game) applyPicks() {
	g.anchor = ""
	if g.pickNew { // a playlist that was just made joins the Select list, ready to Copy with the music
		for _, p := range g.pendingPick {
			for i := range g.entries {
				if g.entries[i].Path == p {
					g.pick(&g.entries[i])
				}
			}
		}
		g.pickNew = false
	}
	g.pendingPick = nil
}

var musicExts = map[string]bool{"mp3": true, "m4a": true, "m4b": true, "aac": true, "ogg": true, "oga": true, "opus": true,
	"flac": true, "wav": true, "wma": true, "aif": true, "aiff": true, "mp2": true, "mpc": true, "ape": true, "wv": true}

func (g *Game) musicCount() int {
	n := 0
	for _, e := range g.itemsForAction() {
		if !e.Dir && musicExts[e.Ext] {
			n++
		}
	}
	return n
}

// playlistSel makes an M3U of the music among the Select list (or the front item) in the current folder, with bare
// file names so it works when copied to a player together with the music.
func (g *Game) playlistSel() {
	if g.pasting != nil {
		return
	}
	if g.list == nil || g.list.Path == "" {
		g.toast("Open a folder to make the playlist in")
		return
	}
	if g.musicCount() == 0 {
		g.toast("Select some music files first")
		return
	}
	var src []string
	for _, e := range g.itemsForAction() {
		src = append(src, e.Path)
	}
	stem := baseName(g.list.Path)
	if stem == "" || stem == "." || stem == string(filepath.Separator) {
		stem = "Playlist"
	}
	g.np = &namePrompt{kind: "playlist", parent: g.list.Path, sources: src, text: stem, fresh: true, fixedExt: "m3u",
		title: "Name the playlist", label: "Playlist name", okText: "Make playlist", lead: "Will be saved as", whereLead: "The playlist will be saved in"}
	g.filterFocus = false
}

// makePlaylistNow runs the playlist in the background once the name dialog is confirmed.
func (g *Game) makePlaylistNow(dest string, src []string, name string, date bool) {
	ctx, cancel := context.WithCancel(context.Background())
	g.pasting = cancel
	g.toastMsg, g.toastUntil = "Making the playlist…", time.Now().Add(time.Minute)
	go func() {
		res, err := makePlaylistNamed(ctx, dest, src, name, date)
		g.opCh <- opMsg{dest: dest, res: res, err: err, cancelled: ctx.Err() != nil, kind: "playlist", sources: src}
		ebiten.ScheduleFrame()
	}()
}

// ---------- toolbar ----------

func outline(dst *ebiten.Image, x, y, w, h, t float64, c color.Color) {
	rect(dst, x, y, w, t, c)
	rect(dst, x, y+h-t, w, t, c)
	rect(dst, x, y, t, h, c)
	rect(dst, x+w-t, y, t, h, c)
}

// opsGeom is the slide-out's position now: it hides to the left, leaving only its tab, and slides out when you
// hover the tab (or pin it open by clicking the tab). It sits just under the "14 folders · ..." line.
// hintGap is the height (in unscaled pixels) of the strip under the buttons where a button's description appears.
const hintGap = 21

func (g *Game) opsGeom() (off, y, full, h, tabW float64, bw [10]float64) {
	u := g.sc
	tabW = 18 * u
	labels := [10]string{"", "", "", "Delete", "Rename", "Paste", "Move to Zip", "Move", "Playlist", "Unflatten"} // the widest label, so the bar does not resize
	pad := 6 * u
	full = pad*2 + tabW + float64(len(labels)-1)*4*u + 4*u
	for i, l := range labels {
		w, _ := measure(labelText(l), 13*u, false)
		bw[i] = 38*u + w
		if l == "" {
			bw[i] = 36 * u // icon only
		}
		full += bw[i]
	}
	h = 30*u + 2*pad + hintGap*u
	y = 56*u + 36*u
	off = -(full - tabW) * (1 - g.opsT)
	return
}

// opsAnimate eases the slide-out open or closed. The bar opens and hides only when its tab is clicked.
func (g *Game) opsAnimate(dt float64, now time.Time) bool {
	target := 0.0
	if g.opsPin {
		target = 1
	}
	d := target - g.opsT
	if math.Abs(d) > 0.002 {
		g.opsT += d * (1 - math.Exp(-dt*18))
		return true
	}
	g.opsT = target
	return false
}

func (g *Game) drawOpsDrawer(dst *ebiten.Image) {
	u := g.sc
	off, y, full, h, tabW, bw := g.opsGeom()
	pad := 6 * u
	g.opsHint = ""
	fillRRect(dst, off-12*u, y, full+12*u, h, 10*u, withA(colAccent, 0.4))
	fillRRect(dst, off-12*u+u, y+u, full+12*u-2*u, h-2*u, 9*u, color.NRGBA{4, 16, 31, 235})
	// the tab: a chevron that points the way the bar will move
	tx := off + full - tabW
	var b batch
	cx, cy := tx+tabW/2, y+h/2
	dir := 1.0
	if g.opsT > 0.5 || g.opsPin {
		dir = -1
	}
	b.line(cx-2.5*u*dir, cy-6*u, cx+2.5*u*dir, cy, 1.8*u, withA(colFg, 0.85))
	b.line(cx+2.5*u*dir, cy, cx-2.5*u*dir, cy+6*u, 1.8*u, withA(colFg, 0.85))
	b.flush(dst)
	g.addRegion(max(tx, 0), y-8*u, tabW+2*u, h+16*u, func() { g.opsPin = !g.opsPin }) // a little taller than the bar: easy to hit
	if g.opsT < 0.05 {
		return
	}
	g.addRegion(off-12*u, y, full+12*u-tabW, h, func() {}) // the bar's own background: clicks stop here
	here := g.list != nil && g.list.Path != ""
	srv := g.onServer()
	x, by, bh := off+pad, y+pad, 30*u
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	for i, k := range []struct {
		kind, label string
		off         bool
		fn          func()
	}{
		{"folder", "", !here || g.flat, g.startNewFolder},
		{"file", "", !here || g.flat, g.startNewFile},
		{"rename", "", !here || g.flat || g.renameTarget() == nil || g.pasting != nil, g.startRename},
		{"cut", cutLabel(shift), len(g.entries) == 0, func() {
			if ebiten.IsKeyPressed(ebiten.KeyShift) {
				g.deleteSel()
			} else {
				g.cutSel()
			}
		}},
		{"copy", copyLabel(shift), len(g.entries) == 0 || shift && (!here || g.flat || g.renameTarget() == nil || g.pasting != nil), func() {
			if ebiten.IsKeyPressed(ebiten.KeyShift) {
				g.startRename()
			} else {
				g.copySel()
			}
		}},
		{"paste", "Paste", !here || g.flat || len(g.clip) == 0 || g.pasting != nil, g.paste},
		{"zip", zipLabel(g.moving()), !here || len(g.entries) == 0 || g.pasting != nil || srv, func() { g.zipSel(ebiten.IsKeyPressed(ebiten.KeyShift) || g.moveLatch) }},
		{"move", "Move", !here || len(g.entries) == 0 || g.pasting != nil || srv, func() { g.moveLatch = !g.moveLatch; ebiten.ScheduleFrame() }},
		{"playlist", "Playlist", !here || g.musicCount() == 0 || g.pasting != nil || srv, g.playlistSel},
		{"flatten", flatLabel(g.flat), !here || srv, g.toggleFlat},
	} {
		fn := k.fn
		if g.opsT < 0.6 {
			fn = nil // still sliding: do not catch clicks yet
		}
		g.opBtn(dst, x, by, bw[i], bh, k.kind, k.label, k.off, fn)
		if k.kind == "flatten" && g.opsT > 0.9 && !k.off && g.mx >= x && g.mx <= x+bw[i] && g.my >= by && g.my <= by+bh && g.modal == nil && g.np == nil {
			g.opsHint = flatTip(g.flat)
		}
		if g.opsT > 0.9 && !k.off && g.mx >= x && g.mx <= x+bw[i] && g.my >= by && g.my <= by+bh && g.modal == nil && g.np == nil {
			switch k.kind {
			case "folder":
				g.opsHint = "Create new folder"
			case "file":
				g.opsHint = "Create new file"
			case "rename":
				g.opsHint = "Rename (F2)"
			case "cut":
				g.opsHint = "Cut: Paste then moves the Select list (or the front item). Hold Shift to Delete (asks first; also the Delete key)"
				if shift {
					g.opsHint = "Delete the Select list (or the front item) for good. It asks first."
				}
			case "copy":
				g.opsHint = "Copy (Ctrl+C). Hold Shift to Rename (also F2)"
				if shift {
					g.opsHint = "Rename the selected item (also F2)"
				}
			case "zip":
				g.opsHint = zipTip(g.moving())
			case "move":
				g.opsHint = "Move mode: when on, Send to Zip removes the originals once the zip is verified (the same as holding Shift)"
			case "playlist":
				g.opsHint = "Playlist: an M3U of the selected music, made here and added to the Select list. Copy it with the music to a player"
			}
		}
		x += bw[i] + 4*u
	}
	if g.opsHint != "" { // what the hovered button does, shown in the strip under the buttons rather than over them
		drawText(dst, ellipsize(g.opsHint, full-tabW-2*pad-12*u, 11.5*u, false), off+pad, y+pad+bh+13*u, 11.5*u, colMute, false, alignLeft)
	}
}

// opBtn is a button with a drawn icon ("folder", "copy" or "paste") and a short label.
func (g *Game) opBtn(dst *ebiten.Image, x, y, w, h float64, kind, label string, disabled bool, fn func()) {
	u := g.sc
	g.btn(dst, x, y, w, h, "", false, false, disabled, fn)
	c := colFg
	if shift := ebiten.IsKeyPressed(ebiten.KeyShift); !disabled && shift && (kind == "cut" || kind == "copy") { // Shift: Cut is Delete (red), Copy is Rename (blue)
		fill := color.NRGBA{255, 82, 82, 255}
		if kind == "copy" {
			fill = color.NRGBA{79, 195, 247, 255}
		}
		fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, fill)
		c = color.NRGBA{20, 8, 8, 255}
	}
	if (kind == "zip" && g.moving() || kind == "move" && g.moveLatch) && !disabled { // Shift or Move mode turns Send to Zip into Move to Zip: yellow
		fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, color.NRGBA{255, 210, 63, 255})
		c = color.NRGBA{35, 26, 0, 255}
	}
	if disabled {
		c = withA(colFg, 0.4)
	}
	cx, cy, t := x+19*u, y+h/2, 1.6*u
	switch kind {
	case "folder":
		outline(dst, cx-8*u, cy-5*u, 16*u, 12*u, t, c)
		rect(dst, cx-8*u, cy-8*u, 6*u, 3*u+t, c)
		rect(dst, cx-t/2, cy-2.5*u, t, 8*u, c)
		rect(dst, cx-4*u, cy+1.5*u-t/2, 8*u, t, c)
	case "file": // a page with a folded corner and a plus
		var b batch
		b.line(cx-6*u, cy-8*u, cx+2*u, cy-8*u, t, c)
		b.line(cx+2*u, cy-8*u, cx+6*u, cy-4*u, t, c)
		b.line(cx+6*u, cy-4*u, cx+6*u, cy+8*u, t, c)
		b.line(cx+6*u, cy+8*u, cx-6*u, cy+8*u, t, c)
		b.line(cx-6*u, cy+8*u, cx-6*u, cy-8*u, t, c)
		b.line(cx+2*u, cy-8*u, cx+2*u, cy-4*u, t, c)
		b.line(cx+2*u, cy-4*u, cx+6*u, cy-4*u, t, c)
		b.line(cx, cy-1*u, cx, cy+5*u, t, c)
		b.line(cx-3*u, cy+2*u, cx+3*u, cy+2*u, t, c)
		b.flush(dst)
	case "rename": // a pencil over a line
		var b batch
		b.line(cx-6*u, cy+5*u, cx+5*u, cy-6*u, 2.6*u, c)
		b.line(cx-8*u, cy+8*u, cx-5*u, cy+4*u, t, c)
		b.line(cx-8*u, cy+8*u, cx+8*u, cy+8*u, t, c)
		b.flush(dst)
	case "playlist": // lines of a list and a note
		var b batch
		b.line(cx-8*u, cy-6*u, cx+1*u, cy-6*u, t, c)
		b.line(cx-8*u, cy-2*u, cx+1*u, cy-2*u, t, c)
		b.line(cx-8*u, cy+2*u, cx-2*u, cy+2*u, t, c)
		b.line(cx+6*u, cy+4*u, cx+6*u, cy-6*u, t, c)
		b.line(cx+6*u, cy-6*u, cx+9*u, cy-7*u, t, c)
		b.flush(dst)
		outline(dst, cx+2*u, cy+3*u, 5*u, 4*u, t, c)
	case "cut": // scissors: two rings on the left, two blades crossing towards the right
		var b batch
		b.line(cx-3*u, cy-4.2*u, cx+8*u, cy+5.2*u, t, c)
		b.line(cx-3*u, cy+4.2*u, cx+8*u, cy-5.2*u, t, c)
		ringLines(&b, cx-6.2*u, cy-5.4*u, 3*u, t, c)
		ringLines(&b, cx-6.2*u, cy+5.4*u, 3*u, t, c)
		b.flush(dst)
	case "zip": // a box with a zipper down the middle
		outline(dst, cx-6*u, cy-8*u, 12*u, 16*u, t, c)
		for k := 0; k < 4; k++ {
			rect(dst, cx-1.5*u+float64(k%2)*2*u, cy-8*u+float64(k)*3*u, 2*u, 2*u, c)
		}
		outline(dst, cx-2.5*u, cy+3*u, 5*u, 5*u, t, c)
	case "move": // an arrow into a wall
		var b batch
		b.line(cx-8*u, cy, cx+4*u, cy, t, c)
		b.line(cx, cy-4*u, cx+4*u, cy, t, c)
		b.line(cx, cy+4*u, cx+4*u, cy, t, c)
		b.line(cx+8*u, cy-7*u, cx+8*u, cy+7*u, t, c)
		b.flush(dst)
	case "copy":
		outline(dst, cx-1*u, cy-1*u, 9*u, 9*u, t, c)
		outline(dst, cx-8*u, cy-8*u, 9*u, 9*u, t, c)
	case "paste":
		outline(dst, cx-6*u, cy-6*u, 12*u, 14*u, t, c)
		rect(dst, cx-3*u, cy-8*u, 6*u, 4*u, c)
	case "flatten":
		// rows from many folders pouring down into one flat row: bars on top, a chevron, one bar below
		var b batch
		b.line(cx-8*u, cy-7*u, cx+8*u, cy-7*u, t, c)
		b.line(cx-5*u, cy-3*u, cx, cy+1.5*u, t, c)
		b.line(cx, cy+1.5*u, cx+5*u, cy-3*u, t, c)
		b.line(cx-8*u, cy+5*u, cx+8*u, cy+5*u, t, c)
		b.line(cx-8*u, cy+8*u, cx+8*u, cy+8*u, t, c)
		b.flush(dst)
	}
	drawLabel(dst, label, x+34*u, y+h/2, 13*u, c, false, alignLeft)
}

func (g *Game) drawPickRing(dst *ebiten.Image, x, y, hw, hh, a float64) {
	u := g.sc
	fillRRect(dst, x-hw-5*u, y-hh-5*u, 2*hw+10*u, 2*hh+10*u, 7*u, withA(colPick, 0.16*a))
	outline(dst, x-hw-5*u, y-hh-5*u, 2*hw+10*u, 2*hh+10*u, 2*u, withA(colPick, 0.9*a))
}

func (g *Game) selectionNote() string {
	t := ""
	if n := len(g.picked); n > 0 {
		t += " · " + fmtN(int64(n)) + " selected"
	}
	if n := len(g.clip); n > 0 && g.cut {
		t += " · " + fmtN(int64(n)) + " cut"
	} else if n > 0 {
		t += " · " + fmtN(int64(n)) + " copied"
	}
	return t
}

// opsKeys handles Ctrl shortcuts; it reports whether the key was used.
func (g *Game) opsKeys(ctrl, shift bool) bool {
	if !ctrl {
		return false
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyC) && !shift:
		g.copySel()
	case inpututil.IsKeyJustPressed(ebiten.KeyX) && !shift:
		g.cutSel()
	case inpututil.IsKeyJustPressed(ebiten.KeyV) && !shift:
		g.paste()
	case inpututil.IsKeyJustPressed(ebiten.KeyA) && !shift:
		g.selectAll()
	case inpututil.IsKeyJustPressed(ebiten.KeyN) && shift:
		g.startNewFolder()
	case inpututil.IsKeyJustPressed(ebiten.KeyP) && !shift: // preview on or off, whatever is in front
		g.pvWantToggle()
	case inpututil.IsKeyJustPressed(ebiten.KeyS) && !shift: // the Servers menu, under its button
		g.openServers(g.srvAt[0], g.srvAt[1], true)
	case inpututil.IsKeyJustPressed(ebiten.KeyB) && !shift: // bedrock on or off (csCairn)
		g.bedrockToggleFront()
	case inpututil.IsKeyJustPressed(ebiten.KeyHome): // Ctrl+Home: the home folder
		g.home()
	case rep(ebiten.KeyArrowDown): // Ctrl+arrows move without selecting; Ctrl+Space picks
		g.move(1)
	case rep(ebiten.KeyArrowUp):
		g.move(-1)
	default:
		return false
	}
	return true
}

// cleanAbs validates a path coming from outside the program (the browser build has the same helper).
func cleanAbs(p string) (string, error) {
	if strings.ContainsRune(p, 0) {
		return "", errors.New("invalid path")
	}
	if p == "" {
		return "", nil
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("path must be absolute")
	}
	return filepath.Clean(p), nil
}

func flatLabel(on bool) string {
	if on {
		return "Unflatten"
	}
	return "Flatten"
}

func flatTip(on bool) string {
	if on {
		return "Unflatten: back to the folder (opening folders is off until then)"
	}
	return "Flatten: every file from all subfolders as one helix (temporary)"
}

// toggleFlat flattens the current folder into one list of every file below it, or puts the folder back. The
// flattened list is temporary: any other navigation (up, home, a crumb) drops it.
func (g *Game) toggleFlat() {
	if g.list == nil || g.list.Path == "" {
		return
	}
	if g.flat {
		focus := ""
		if e := g.cur(); e != nil {
			focus = e.Path
		}
		g.navigateOpt(g.list.Path, focus, true, false)
		return
	}
	g.navigateOpt(g.list.Path, "", false, true)
}

// moving is true while Move to Zip is armed: Shift held, or Move mode switched on.
func (g *Game) moving() bool { return g.shiftHeld || g.moveLatch }

func zipLabel(shift bool) string {
	if shift {
		return "Move to Zip"
	}
	return "to Zip"
}

func zipTip(shift bool) string {
	if shift {
		return "Move to Zip: zips the Select list here, then removes the originals once the zip is verified"
	}
	return "Send to Zip: zips the Select list (or the front item) into a new zip here. Hold Shift to Move to Zip"
}

func cutLabel(shift bool) string {
	if shift {
		return "Delete"
	}
	return "Cut"
}

func copyLabel(shift bool) string {
	if shift {
		return "Rename"
	}
	return "&Copy"
}

// deleteSel asks "Are you sure?" about the Select list (or the front item) and deletes for good once confirmed.
func (g *Game) deleteSel() {
	if g.pasting != nil {
		return
	}
	it := g.itemsForAction()
	if len(it) == 0 {
		g.toast("Nothing to delete")
		return
	}
	paths := make([]string, 0, len(it))
	for _, e := range it {
		paths = append(paths, e.Path)
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.pasting = cancel
	g.toastMsg, g.toastUntil = "Counting what would be deleted… (Esc cancels)", time.Now().Add(10*time.Minute)
	go func() {
		pv := previewDelete(ctx, paths)
		g.opCh <- opMsg{kind: "delpreview", pv: pv, paths: paths, cancelled: ctx.Err() != nil}
		ebiten.ScheduleFrame()
	}()
}

// confirmDelete shows the question with exactly what goes; Cancel is what Enter does.
func (g *Game) confirmDelete(m opMsg) {
	g.toastUntil = time.Time{}
	if m.cancelled {
		return
	}
	pv, n := m.pv, len(m.paths)
	var parts []string
	if pv.Dirs > 0 {
		parts = append(parts, fmtN(int64(pv.Dirs))+" folder"+pl(pv.Dirs))
	}
	if pv.Files > 0 {
		parts = append(parts, fmtN(int64(pv.Files))+" file"+pl(pv.Files))
	}
	sum := strings.Join(parts, " and ")
	if pv.Capped {
		sum = "more than " + sum
	}
	if pv.Bytes > 0 {
		sum += " · " + fmtBytes(pv.Bytes)
	}
	what := fmtN(int64(n)) + " items"
	if n == 1 {
		what = "“" + baseName(m.paths[0]) + "”"
	}
	body := "Are you sure you want to delete " + map[bool]string{true: "this", false: "these"}[n == 1] + "? "
	if sum != "" {
		body += "That is " + sum + ". "
	}
	body += "They are deleted for good: there is no Trash or Recycle Bin, and this cannot be undone."
	for i, p := range m.paths {
		if i == 5 {
			body += "\n…and " + fmtN(int64(n-5)) + " more"
			break
		}
		body += "\n" + p
	}
	if len(pv.Refused) > 0 {
		body += "\nWill be left alone: " + strings.Join(pv.Refused, "; ")
	}
	paths := m.paths
	g.modal = &modalState{title: "Delete " + what + "?", ok: "Delete", danger: true, body: body, fn: func() { g.deleteNow(paths) }}
}

func pl(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (g *Game) deleteNow(paths []string) {
	ctx, cancel := context.WithCancel(context.Background())
	g.pasting = cancel
	dest := ""
	if g.list != nil {
		dest = g.list.Path
	}
	g.toastMsg, g.toastUntil = "Deleting…", time.Now().Add(10*time.Minute)
	go func() {
		res, err := deleteItems(ctx, paths)
		g.opCh <- opMsg{dest: dest, res: res, err: err, kind: "delete", cancelled: ctx.Err() != nil}
		ebiten.ScheduleFrame()
	}()
}

func (g *Game) finishDelete(m opMsg) {
	r := m.res
	if r == nil || len(r.Removed) == 0 {
		msg := "Nothing was deleted"
		if r != nil && len(r.Skipped) > 0 {
			msg = r.Skipped[0]
		} else if m.err != nil {
			msg = m.err.Error()
		}
		g.toast(msg)
		return
	}
	gone := map[string]bool{}
	for _, p := range r.Removed {
		gone[p] = true
		g.unpick(p)
	}
	kept := g.clip[:0]
	for _, p := range g.clip {
		if !gone[p] {
			kept = append(kept, p)
		}
	}
	g.clip = kept
	if len(g.clip) == 0 {
		g.cut = false
	}
	msg := "Deleted " + fmtN(int64(len(r.Removed))) + " item" + pl(len(r.Removed))
	if len(r.Removed) == 1 {
		msg = "Deleted “" + baseName(r.Removed[0]) + "”"
	}
	if len(r.Skipped) > 0 {
		msg += " · " + r.Skipped[0]
	}
	if g.list != nil && g.list.Path == m.dest {
		g.navigateOpt(m.dest, "", true, g.flat)
	}
	g.toast(msg)
	g.toastUntil = time.Now().Add(8 * time.Second)
}

// ringLines adds a round outline to a batch as a ring of short segments.
func ringLines(b *batch, cx, cy, r, t float64, c color.Color) {
	const n = 20
	px, py := cx+r, cy
	for i := 1; i <= n; i++ {
		a := float64(i) * 2 * math.Pi / n
		x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
		b.line(px, py, x, y, t, c)
		px, py = x, y
	}
}
