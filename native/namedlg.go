package main

// The name dialog: New folder, New file, Rename and Playlist share one. It has the name, (for a new file) the file
// type, a checkbox that adds today's date as _yyyy-MM-dd, a line showing exactly what the result will be called, and
// OK / Cancel. Tab moves between the parts, Esc cancels, Enter confirms. The browser build has the same dialog.

import (
	"image/color"
	"strings"
	"time"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// extChoices are the file types offered for a new file: the extension and what it is.
var extChoices = [][2]string{{"txt", "Plain text"}, {"md", "Markdown (formatted notes)"}, {"csv", "Comma-separated values (spreadsheet data)"},
	{"json", "JSON data"}, {"html", "Web page"}, {"xml", "XML data"}, {"yaml", "YAML settings"}, {"ini", "Settings file"}, {"log", "Log file"}, {"m3u", "Music playlist"}}

const (
	fName = iota // the parts of the dialog that can have the keyboard focus
	fType
	fDate
	fOK
	fCancel
)

type namePrompt struct {
	kind                          string // folder, file, rename or playlist
	title, label, okText          string
	lead, whereLead               string // "Will be created as", "In"
	parent                        string // the folder to create in (or the playlist's folder)
	target                        string // rename: the item
	isDir                         bool   // rename: it is a folder
	text, err                     string
	fresh                         bool // the suggested name is "selected": the first key replaces it
	cur                           int  // the text cursor, in runes
	stemLen                       int  // rename of a file: only the part before the extension is selected
	extIdx                        int  // index into extChoices; len(extChoices) means "other"
	extText                       string
	fixedExt                      string // playlist: m3u
	date                          bool
	focus                         int
	sources                       []string // playlist: what goes in it
	note                          string   // connect / password: a line of explanation instead of the date and result lines
	mask                          bool     // password: show dots, not the text
	conn                          string   // password: the server
	then                          func(home string)
	hist                          []string // connect: this box's history, newest first (connhistory.go)
	histOpen                      bool     // the drop-down is open
	histPos                       int      // 0: what was typed; n: the n-th match of histBase
	histBase                      string   // what was typed before ↑/↓
	histRects                     [][4]float64
	chipRects                     [][4]float64
	nameRect, otherRect, dateRect [4]float64
}

// selEnd is where the "selected" part of the suggested name ends: the stem of a file being renamed, else all of it.
func (np *namePrompt) selEnd() int {
	n := len([]rune(np.text))
	if np.stemLen > 0 && np.stemLen <= n {
		return np.stemLen
	}
	return n
}

// insert types one character: it replaces the selected part first, then goes in at the cursor.
func (np *namePrompt) insert(r rune) {
	rs := []rune(np.text)
	if np.fresh {
		rs, np.cur, np.fresh = rs[np.selEnd():], 0, false
	}
	np.cur = min(np.cur, len(rs))
	np.histPos = 0 // typing starts a new filter
	rs = append(rs[:np.cur], append([]rune{r}, rs[np.cur:]...)...)
	np.text, np.cur = string(rs), np.cur+1
}

const histRowH = 24 // the height of a history row, before scaling

const histRows = 6 // rows shown at once in the drop-down

// histShown is the part of the matching history in the open drop-down (at most histRows, keeping the one chosen
// with ↑/↓ in view) and the index of its first row.
func (np *namePrompt) histShown() ([]string, int) {
	if np.kind != "connect" || !np.histOpen {
		return nil, 0
	}
	m := np.histMatches()
	from := max(0, np.histPos-histRows)
	return m[from:min(len(m), from+histRows)], from
}

// drawHistory draws the open drop-down under the server field, over the rest of the dialog.
func (g *Game) drawHistory(dst *ebiten.Image, np *namePrompt) {
	rows, from := np.histShown()
	if !np.histOpen {
		return
	}
	u := g.sc
	fx, fy, fw, fh := np.nameRect[0], np.nameRect[1], np.nameRect[2], np.nameRect[3]
	y := fy + fh + 2*u
	n := max(len(rows), 1)
	h := float64(n)*histRowH*u + 8*u
	fillRRect(dst, fx, y, fw, h, 6*u, colAccent)
	fillRRect(dst, fx+u, y+u, fw-2*u, h-2*u, 5*u, hex("#0d2a57"))
	g.addRegion(fx, y, fw, h, func() {}) // clicks between rows do not fall through
	if len(rows) == 0 {
		drawText(dst, "No earlier server matches", fx+12*u, y+4*u+histRowH*u/2, 12.5*u, colMute, false, alignLeft)
		return
	}
	np.histRects = np.histRects[:0]
	for i, t := range rows {
		ry := y + 4*u + float64(i)*histRowH*u
		on := from+i+1 == np.histPos
		if on {
			fillRRect(dst, fx+4*u, ry, fw-8*u, histRowH*u, 4*u, withA(colAccent, 0.55))
		} else if g.mx >= fx && g.mx <= fx+fw && g.my >= ry && g.my < ry+histRowH*u {
			fillRRect(dst, fx+4*u, ry, fw-8*u, histRowH*u, 4*u, withA(colAccent, 0.25))
		}
		drawText(dst, ellipsize(t, fw-24*u, 13*u, false), fx+12*u, ry+histRowH*u/2, 13*u, colFg, false, alignLeft)
		t := t
		g.addRegion(fx, ry, fw, histRowH*u, func() { np.histPick(t) })
		np.histRects = append(np.histRects, [4]float64{fx, ry, fw, histRowH * u})
	}
}

// histMatches is the history that fits what was typed.
func (np *namePrompt) histMatches() []string {
	base := np.text
	if np.histPos > 0 {
		base = np.histBase
	}
	return historyFilter(np.hist, base)
}

// histStep moves through the matching history with ↑ (d = -1) and ↓ (d = 1); above the first entry is what was
// typed.
func (np *namePrompt) histStep(d int) {
	m := np.histMatches()
	if len(m) == 0 {
		return
	}
	if np.histPos == 0 {
		np.histBase = np.text
	}
	np.histPos = max(0, min(np.histPos+d, len(m)))
	if np.histPos == 0 {
		np.text = np.histBase
	} else {
		np.text = m[np.histPos-1]
	}
	np.cur, np.fresh, np.err = len([]rune(np.text)), false, ""
}

// histPick takes an entry from the drop-down and closes it.
func (np *namePrompt) histPick(t string) {
	np.text, np.cur, np.fresh, np.histPos, np.err = t, len([]rune(t)), false, 0, ""
	np.focus, np.histOpen = fName, false
}

// histForget removes the entry chosen with ↑/↓ from the history (Shift+Delete, as in web browsers).
func (np *namePrompt) histForget() {
	if np.histPos == 0 {
		return
	}
	historyRemove(historyConn(np.conn, np.text))
	np.hist = historyFor(np.conn)
	np.text, np.histPos = np.histBase, 0
	np.cur = len([]rune(np.text))
}

// paste types text from the clipboard: its first line, without control characters, up to the length limit.
func (np *namePrompt) paste(t string) {
	if i := strings.IndexAny(t, "\r\n"); i >= 0 {
		t = t[:i]
	}
	if np.kind == "connect" {
		t = strings.TrimSpace(t) // a copied server name often has a space or newline at an end
	}
	for _, r := range t {
		if r < 32 || r == 127 || !unicode.IsPrint(r) {
			continue
		}
		if len([]rune(np.text)) >= 300 && !np.fresh {
			break
		}
		np.insert(r)
	}
}

// pasteKey is Ctrl+V (Cmd+V on a Mac) or Shift+Insert.
func pasteKey() bool {
	mod := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	return (mod && inpututil.IsKeyJustPressed(ebiten.KeyV)) ||
		(ebiten.IsKeyPressed(ebiten.KeyShift) && inpututil.IsKeyJustPressed(ebiten.KeyInsert))
}

// del removes the selected part, or the character before the cursor (back) or at it (forward).
func (np *namePrompt) del(back bool) {
	rs := []rune(np.text)
	switch {
	case np.fresh:
		np.text, np.cur, np.fresh = string(rs[np.selEnd():]), 0, false
	case back && np.cur > 0:
		np.text, np.cur = string(append(rs[:np.cur-1], rs[np.cur:]...)), np.cur-1
	case !back && np.cur < len(rs):
		np.text = string(append(rs[:np.cur], rs[np.cur+1:]...))
	}
}

// moveTo puts the cursor at i (clamped); a selection ends.
func (np *namePrompt) moveTo(i int) {
	if np.fresh {
		np.fresh = false
	}
	np.cur = max(0, min(i, len([]rune(np.text))))
}

func (np *namePrompt) hasType() bool { return np.kind == "file" }

// isServer is the connect or password dialog: no file type, no date, no "will be called" line.
// It also serves the plain one-line boxes, such as Settings → "Also show as text".
func (np *namePrompt) isServer() bool {
	return np.kind == "connect" || np.kind == "password" || np.kind == "textexts"
}

func (np *namePrompt) ext() string {
	switch {
	case np.fixedExt != "":
		return np.fixedExt
	case np.kind != "file":
		return ""
	case np.extIdx >= len(extChoices):
		return strings.TrimPrefix(strings.TrimSpace(np.extText), ".")
	}
	return extChoices[np.extIdx][0]
}

// final is the name the result will get, as shown in the preview line.
func (np *namePrompt) final() string {
	stem, e := strings.TrimSpace(np.text), np.ext()
	if np.kind == "rename" {
		if np.isDir {
			e = ""
		} else {
			stem, e = splitExt(stem)
		}
	}
	return buildName(stem, e, np.date, time.Now())
}

func (np *namePrompt) order() []int {
	o := []int{fName}
	if np.hasType() {
		o = append(o, fType)
	}
	if np.isServer() {
		return append(o, fOK, fCancel)
	}
	return append(o, fDate, fOK, fCancel)
}

func (np *namePrompt) step(d int) {
	o := np.order()
	for i, f := range o {
		if f == np.focus {
			np.focus = o[(i+d+len(o))%len(o)]
			return
		}
	}
	np.focus = fName
}

func (g *Game) startNewFolder() {
	if g.list == nil || g.list.Path == "" {
		g.toast("Open a folder first")
		return
	}
	if !g.checkWritable(g.list.Path, "create a folder") {
		return
	}
	g.np = &namePrompt{kind: "folder", parent: g.list.Path, text: "New folder", fresh: true, title: "Create new folder", label: "Folder name",
		okText: "Create", lead: "Will be created as", whereLead: "In"}
	g.filterFocus = false
}

func (g *Game) startNewFile() {
	if g.list == nil || g.list.Path == "" {
		g.toast("Open a folder first")
		return
	}
	if !g.checkWritable(g.list.Path, "create a file") {
		return
	}
	g.np = &namePrompt{kind: "file", parent: g.list.Path, text: "New file", fresh: true, title: "Create new file", label: "File name",
		okText: "Create", lead: "Will be created as", whereLead: "In"}
	g.filterFocus = false
}

// renameTarget is the Select list's one item, or the front item when nothing is selected; nil when Rename does not apply.
func (g *Game) renameTarget() *entry {
	switch n := len(g.pickList); {
	case n > 1:
		return nil
	case n == 1:
		return &g.pickList[0]
	}
	return g.cur()
}

func (g *Game) startRename() {
	if g.flat {
		g.toast("Unflatten first: Rename works in the folder itself")
		return
	}
	if len(g.pickList) > 1 {
		g.toast("Rename works on one item: clear the Select list, or leave one selected")
		return
	}
	e := g.renameTarget()
	if e == nil {
		g.toast("Nothing to rename")
		return
	}
	if !g.checkWritable(dirOf(e.Path), "rename") {
		return
	}
	np := &namePrompt{kind: "rename", parent: dirOf(e.Path), target: e.Path, isDir: e.Dir, text: e.Name, fresh: true,
		title: "Rename", label: "New name", okText: "Rename", lead: "Will be renamed to", whereLead: "In"}
	if !e.Dir {
		stem, _ := splitExt(e.Name)
		np.stemLen = len([]rune(stem))
	}
	g.np = np
	g.filterFocus = false
}

// npSubmit does the job. A problem is shown in the dialog, which stays open.
func (g *Game) npSubmit() {
	np := g.np
	switch np.kind {
	case "textexts":
		g.np = nil
		p := g.prefs
		p.TextExts = np.text
		g.setPrefs(p)
		g.pvFailed = map[string]bool{} // files that had no preview may have one now
		return
	case "connect":
		if strings.TrimSpace(np.text) == "" || strings.ContainsAny(strings.TrimSpace(np.text), " \t") {
			np.err, np.focus = connectHint(np.conn), fName
			return
		}
		if _, hint := serverConn(np.text, np.conn); hint != "" {
			np.err, np.focus = hint, fName
			return
		}
		g.np = nil
		g.connectTo(np.text, np.conn)
		return
	case "password":
		if np.text == "" {
			np.err, np.focus = "Type the password first.", fName
			return
		}
		pw := np.text
		np.text = ""
		g.np = nil
		g.toast("Connecting…")
		g.connect(np.conn, pw, "", np.then)
		return
	}
	if strings.TrimSpace(np.text) == "" {
		np.err = "Type a name first."
		np.focus = fName
		return
	}
	if np.hasType() && np.extIdx >= len(extChoices) && np.ext() == "" {
		np.err = "Type the extension you want, or pick one from the list."
		np.focus = fType
		return
	}
	var p string
	var err error
	switch np.kind {
	case "folder":
		name := np.text
		if validName(name) == nil && np.date {
			name = buildName(name, "", true, time.Now())
		}
		p, err = makeDir(np.parent, name)
	case "file":
		p, err = makeFile(np.parent, np.text, np.ext(), np.date)
	case "rename":
		p, err = renameItem(np.target, np.text, np.date)
	case "playlist":
		g.np = nil
		g.makePlaylistNow(np.parent, np.sources, np.text, np.date)
		return
	}
	if err != nil {
		np.err = err.Error()
		return
	}
	g.np = nil
	switch np.kind {
	case "rename":
		if p != np.target {
			if g.picked[np.target] {
				g.unpick(np.target)
			}
			for i, c := range g.clip {
				if c == np.target {
					g.clip[i] = p
				}
			}
		}
		g.toast("Renamed “" + baseName(np.target) + "” to “" + baseName(p) + "”")
	default:
		g.toast("Created “" + baseName(p) + "”")
	}
	if g.list != nil && g.list.Path == np.parent {
		if np.kind != "rename" {
			g.pendingPick = []string{p}
		}
		g.navigate(np.parent, p, true)
	}
}

// npInput handles the keyboard and mouse while the dialog is open.
func (g *Game) npInput() {
	np := g.np
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.clickRegion(g.mx, g.my)
		if g.np == nil {
			return
		}
	}
	typing := np.focus == fName || (np.focus == fType && np.hasType() && np.extIdx >= len(extChoices))
	for _, r := range ebiten.AppendInputChars(nil) {
		if !typing || r < 32 || r == 127 || !unicode.IsPrint(r) {
			continue
		}
		if np.focus == fName {
			if len([]rune(np.text)) < 300 || np.fresh {
				np.insert(r)
			}
		} else if len(np.extText) < 16 {
			np.extText += string(r)
		}
		np.err = ""
	}
	if np.focus == fName {
		switch {
		case np.kind == "connect" && rep(ebiten.KeyArrowDown):
			if !np.histOpen && len(np.hist) > 0 { // the first ↓ opens the drop-down
				np.histOpen = true
				break
			}
			np.histStep(1)
		case np.kind == "connect" && rep(ebiten.KeyArrowUp):
			np.histStep(-1)
		case np.kind == "connect" && np.histPos > 0 && ebiten.IsKeyPressed(ebiten.KeyShift) && inpututil.IsKeyJustPressed(ebiten.KeyDelete):
			np.histForget()
		case rep(ebiten.KeyBackspace):
			np.del(true)
			np.histPos = 0
			np.err = ""
		case rep(ebiten.KeyDelete):
			np.del(false)
			np.histPos = 0
			np.err = ""
		case rep(ebiten.KeyArrowLeft):
			if np.fresh {
				np.moveTo(0)
			} else {
				np.moveTo(np.cur - 1)
			}
		case rep(ebiten.KeyArrowRight):
			if np.fresh {
				np.moveTo(np.selEnd())
			} else {
				np.moveTo(np.cur + 1)
			}
		case pasteKey():
			if t, err := pasteFromClipboard(); err != nil {
				np.err = "Could not paste: " + err.Error()
			} else {
				np.paste(t)
				np.err = ""
			}
		case inpututil.IsKeyJustPressed(ebiten.KeyHome):
			np.moveTo(0)
		case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
			np.moveTo(len([]rune(np.text)))
		}
	} else if np.focus == fType && np.hasType() && np.extIdx >= len(extChoices) && rep(ebiten.KeyBackspace) && np.extText != "" {
		np.extText = np.extText[:len(np.extText)-1]
		np.err = ""
	}
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape) && np.histOpen:
		np.histOpen = false // Escape closes the drop-down first, then the dialog
		if np.histPos > 0 {
			np.text, np.histPos = np.histBase, 0
			np.cur = len([]rune(np.text))
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		g.np = nil
	case inpututil.IsKeyJustPressed(ebiten.KeyTab):
		if shift {
			np.step(-1)
		} else {
			np.step(1)
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		if np.focus == fCancel {
			g.np = nil
		} else {
			g.npSubmit()
		}
	case inpututil.IsKeyJustPressed(ebiten.KeySpace) && np.focus == fDate:
		np.date = !np.date
	case inpututil.IsKeyJustPressed(ebiten.KeySpace) && np.focus == fOK:
		g.npSubmit()
	case inpututil.IsKeyJustPressed(ebiten.KeySpace) && np.focus == fCancel:
		g.np = nil
	case np.focus == fType && np.hasType() && (rep(ebiten.KeyArrowRight) || rep(ebiten.KeyArrowDown)):
		np.extIdx = min(np.extIdx+1, len(extChoices))
	case np.focus == fType && np.hasType() && (rep(ebiten.KeyArrowLeft) || rep(ebiten.KeyArrowUp)):
		np.extIdx = max(np.extIdx-1, 0)
	}
}

func (g *Game) drawNamePrompt(dst *ebiten.Image) {
	u := g.sc
	np := g.np
	rect(dst, 0, 0, float64(g.W), float64(g.H), color.NRGBA{0, 0, 0, 150})
	g.addRegion(0, 0, float64(g.W), float64(g.H), func() {}) // blocks everything underneath
	bw := min(480*u, float64(g.W)-24*u)
	fw := bw - 40*u
	// first pass: lay the chips out to know the height
	var rows int
	cw := make([]float64, len(extChoices)+1)
	if np.hasType() {
		rows, cw = 1, g.chipWidths(u)
		x := 0.0
		for _, w := range cw {
			if x+w > fw && x > 0 {
				rows++
				x = 0
			}
			x += w + 6*u
		}
	}
	bh := 20*u + 30*u + 22*u + 20*u + 34*u + 12*u + 24*u + 20*u + 4*u + 48*u
	if np.isServer() {
		bh -= 20*u + 16*u + 22*u // no date checkbox and no "will be called" line
		if np.note != "" {
			bh += 22 * u
		}
	}
	if np.hasType() {
		bh += 20*u + float64(rows)*30*u + 22*u
		if np.extIdx >= len(extChoices) {
			bh += 40 * u
		}
	}
	if np.err != "" {
		bh += 22 * u
	}
	x, y := (float64(g.W)-bw)/2, max((float64(g.H)-bh)/2, 8*u)
	fillRRect(dst, x, y, bw, bh, 10*u, colAccent)
	fillRRect(dst, x+u, y+u, bw-2*u, bh-2*u, 9*u, hex("#0a2147"))
	fx := x + 20*u
	cy := y + 28*u
	drawText(dst, np.title, fx, cy, 16*u, colFg, true, alignLeft)
	cy += 22 * u
	where := np.whereLead + ": " + np.parent
	drawText(dst, ellipsize(where, fw, 12*u, false), fx, cy, 12*u, colMute, false, alignLeft)
	cy += 22 * u
	drawText(dst, np.label, fx, cy, 12.5*u, colMute, false, alignLeft)
	cy += 8 * u
	// name field
	fh := 32 * u
	g.drawField(dst, fx, cy, fw, fh, np.focus == fName, func(inner float64) { g.drawNameText(dst, fx, cy, fh, inner) })
	np.nameRect = [4]float64{fx, cy, fw, fh}
	g.addRegion(fx, cy, fw, fh, func() { np.focus = fName })
	if np.fixedExt != "" {
		drawText(dst, "."+np.fixedExt, fx+fw-10*u, cy+fh/2, 14*u, colMute, true, alignRight)
	}
	cy += fh + 14*u
	if np.kind == "connect" && len(np.hist) > 0 { // ▾ opens the history (drawn last, over the dialog)
		bx := fx + fw - 30*u
		hover := g.mx >= bx && g.mx <= fx+fw && g.my >= cy-fh-14*u && g.my <= cy-14*u
		col := colMute
		if hover || np.histOpen {
			col = colFg
		}
		mx, my := bx+15*u, cy-14*u-fh/2 // a small ▾
		fillPoly(dst, [][2]float64{{mx - 5*u, my - 2.5*u}, {mx + 5*u, my - 2.5*u}, {mx, my + 3.5*u}}, col)
		g.addRegion(bx, cy-fh-14*u, 30*u, fh, func() {
			np.histOpen, np.focus = !np.histOpen, fName
		})
	}
	if np.hasType() {
		drawText(dst, "File type", fx, cy, 12.5*u, colMute, false, alignLeft)
		cy += 8 * u
		cx, ry := fx, cy
		cwid := g.chipWidths(u)
		for i := 0; i <= len(extChoices); i++ {
			w := cwid[i]
			if cx+w > fx+fw && cx > fx {
				cx, ry = fx, ry+30*u
			}
			i := i
			label := "Other…"
			if i < len(extChoices) {
				label = "." + extChoices[i][0]
			}
			on := np.extIdx == i
			bg := color.NRGBA{255, 255, 255, 20}
			fg := colFg
			if on {
				bg, fg = colAccent, colInk
			} else if g.mx >= cx && g.mx <= cx+w && g.my >= ry && g.my <= ry+26*u {
				bg = withA(colAccent, 0.35)
			}
			fillRRect(dst, cx, ry, w, 26*u, 6*u, withA(colAccent, 0.35))
			fillRRect(dst, cx+u, ry+u, w-2*u, 24*u, 5*u, colNavy2)
			fillRRect(dst, cx+u, ry+u, w-2*u, 24*u, 5*u, bg)
			drawText(dst, label, cx+w/2, ry+13*u, 12.5*u, fg, on, alignCenter)
			g.addRegion(cx, ry, w, 26*u, func() { np.extIdx, np.focus = i, fType; np.err = "" })
			cx += w + 6*u
		}
		if np.focus == fType {
			outline(dst, fx-3*u, cy-3*u, fw+6*u, ry+26*u-cy+6*u, 1.5*u, color.NRGBA{255, 255, 255, 200})
		}
		cy = ry + 26*u + 8*u
		if np.extIdx < len(extChoices) {
			drawText(dst, ellipsize("."+extChoices[np.extIdx][0]+"  "+extChoices[np.extIdx][1], fw, 12*u, false), fx, cy+8*u, 12*u, colMute, false, alignLeft)
			cy += 22 * u
		} else {
			drawText(dst, "Type your own extension (with or without the dot)", fx, cy+8*u, 12*u, colMute, false, alignLeft)
			cy += 18 * u
			g.drawField(dst, fx, cy, fw, 28*u, np.focus == fType, func(inner float64) {
				t := np.extText
				if t == "" {
					drawText(dst, "e.g. rtf", fx+10*u, cy+14*u, 13*u, withA(colMute, 0.7), false, alignLeft)
				}
				w := drawText(dst, t, fx+10*u, cy+14*u, 13*u, colFg, false, alignLeft)
				if np.focus == fType && time.Now().UnixMilli()/500%2 == 0 {
					rect(dst, fx+11*u+w, cy+5*u, 1.5*u, 18*u, colFg)
				}
			})
			cy += 28*u + 12*u
		}
	}
	if np.isServer() {
		if np.note != "" {
			drawText(dst, ellipsize(np.note, fw, 12*u, false), fx, cy, 12*u, colMute, false, alignLeft)
			cy += 22 * u
		}
		if np.err != "" {
			drawText(dst, ellipsize(np.err, fw, 12.5*u, false), fx, cy, 12.5*u, hex("#ffb4a8"), false, alignLeft)
		}
		by := y + bh - 46*u
		okw, cnw := 120*u, 90*u
		g.dlgBtn(dst, x+bw-20*u-okw, by, okw, 32*u, np.okText, true, np.focus == fOK, g.npSubmit)
		g.dlgBtn(dst, x+bw-20*u-okw-10*u-cnw, by, cnw, 32*u, "Cancel", false, np.focus == fCancel, func() { g.np = nil })
		g.drawHistory(dst, np)
		return
	}
	// date checkbox
	bx, bsz := fx, 20*u
	np.dateRect = [4]float64{bx, cy, fw, bsz}
	fillRRect(dst, bx, cy, bsz, bsz, 4*u, colAccent)
	fillRRect(dst, bx+u, cy+u, bsz-2*u, bsz-2*u, 3*u, color.NRGBA{0, 0, 0, 120})
	if np.date {
		var b batch
		b.line(bx+4.5*u, cy+10.5*u, bx+8.5*u, cy+14.5*u, 2.2*u, colAccent)
		b.line(bx+8.5*u, cy+14.5*u, bx+15.5*u, cy+5.5*u, 2.2*u, colAccent)
		b.flush(dst)
	}
	drawText(dst, "Add today’s date to the name (_yyyy-MM-dd)", bx+bsz+10*u, cy+bsz/2, 13.5*u, colFg, false, alignLeft)
	if np.focus == fDate {
		outline(dst, fx-3*u, cy-3*u, fw+6*u, bsz+6*u, 1.5*u, color.NRGBA{255, 255, 255, 200})
	}
	g.addRegion(fx, cy, fw, bsz, func() { np.date, np.focus = !np.date, fDate })
	cy += bsz + 16*u
	if strings.TrimSpace(np.text) != "" {
		drawText(dst, ellipsize(np.lead+": "+np.final(), fw, 13*u, false), fx, cy, 13*u, colFg, false, alignLeft)
	}
	cy += 22 * u
	if np.err != "" {
		drawText(dst, ellipsize(np.err, fw, 12.5*u, false), fx, cy, 12.5*u, hex("#ffb4a8"), false, alignLeft)
		cy += 22 * u
	}
	by := y + bh - 46*u
	okw, cnw := 120*u, 90*u
	g.dlgBtn(dst, x+bw-20*u-okw, by, okw, 32*u, np.okText, true, np.focus == fOK, g.npSubmit)
	g.dlgBtn(dst, x+bw-20*u-okw-10*u-cnw, by, cnw, 32*u, "Cancel", false, np.focus == fCancel, func() { g.np = nil })
}

// chipWidths are the widths of the file-type chips: each extension, then "Other…".
func (g *Game) chipWidths(u float64) []float64 {
	w := make([]float64, len(extChoices)+1)
	for i := range w {
		l := "Other…"
		if i < len(extChoices) {
			l = "." + extChoices[i][0]
		}
		tw, _ := measure(l, 12.5*u, false)
		w[i] = tw + 18*u
	}
	return w
}

func (g *Game) drawField(dst *ebiten.Image, x, y, w, h float64, focused bool, inside func(inner float64)) {
	u := g.sc
	ring := colAccent
	if focused {
		ring = color.NRGBA{255, 255, 255, 255}
	}
	fillRRect(dst, x, y, w, h, 6*u, ring)
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, hex("#061832"))
	inside(w - 26*u)
}

func (g *Game) drawNameText(dst *ebiten.Image, fx, fy, fh, inner float64) {
	u := g.sc
	np := g.np
	reserve := 0.0
	if np.fixedExt != "" {
		reserve = 56 * u
	}
	rs := []rune(np.text)
	cur := np.cur
	if np.fresh {
		cur = np.selEnd()
	}
	off := 0 // runes cut from the front so the cursor stays in view
	for off < cur {
		if w, _ := measure(string(rs[off:]), 14*u, false); w <= inner-reserve {
			break
		}
		off++
	}
	s := string(rs[off:])
	if np.mask { // a password: dots only, and they are measured as dots
		rs = []rune(strings.Repeat("•", len(rs)))
		s = string(rs[off:])
	}
	if np.fresh {
		sw, _ := measure(string(rs[off:cur]), 14*u, false)
		fillRRect(dst, fx+9*u, fy+5*u, sw+2*u, fh-10*u, 3*u, withA(colAccent, 0.55))
	}
	drawText(dst, s, fx+10*u, fy+fh/2, 14*u, colFg, false, alignLeft)
	if np.focus == fName && !np.fresh && time.Now().UnixMilli()/500%2 == 0 {
		cw, _ := measure(string(rs[off:cur]), 14*u, false)
		rect(dst, fx+11*u+cw, fy+fh/2-9*u, 1.5*u, 18*u, colFg)
	}
}

// dlgBtn is a button for the dialog: it highlights under the pointer even though the dialog is open, and shows focus.
func (g *Game) dlgBtn(dst *ebiten.Image, x, y, w, h float64, label string, primary, focused bool, fn func()) {
	u := g.sc
	bg, fg := color.NRGBA{255, 255, 255, 20}, colFg
	switch {
	case primary:
		bg, fg = colAccent, colInk
	case g.mx >= x && g.mx <= x+w && g.my >= y && g.my <= y+h:
		bg = withA(colAccent, 0.35)
	}
	fillRRect(dst, x, y, w, h, 6*u, withA(colAccent, 0.35))
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, colNavy2)
	fillRRect(dst, x+u, y+u, w-2*u, h-2*u, 5*u, bg)
	drawText(dst, label, x+w/2, y+h/2, 13*u, fg, primary, alignCenter)
	if focused {
		outline(dst, x-2*u, y-2*u, w+4*u, h+4*u, 2*u, color.NRGBA{255, 255, 255, 230})
	}
	g.addRegion(x, y, w, h, fn)
}
