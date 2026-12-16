package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// Preview: a tab on the details panel's left edge slides a white-page preview (document, PDF or image) out from behind the panel.

var (
	pgPaper  = color.NRGBA{255, 255, 255, 255}
	pgInk    = color.NRGBA{28, 36, 48, 255}
	pgMute   = color.NRGBA{86, 98, 115, 255}
	pgCode   = color.NRGBA{242, 244, 247, 255}
	pgBorder = color.NRGBA{201, 209, 219, 255}
)

const maxPVLines = 6000 // the native preview is shortened beyond this many laid-out lines

// docLine is one laid-out piece of the page. y is the vertical centre, relative to the top of the page.
type docLine struct {
	kind       uint8 // 0 text, 1 filled rect, 2 outlined rect, 3 monospace text
	x, y, w, h float64
	size       float64
	text       string
	bold       bool
	col        color.NRGBA
	outside    bool // drawn on the dark backdrop below the page
}

type pvResult struct {
	seq   int
	path  string
	doc   *docResp
	msg   string
	pages int // PDF page count
}

type pdfPageResult struct {
	seq, page int
	img       image.Image
	err       error
}

type txtResult struct {
	seq   int
	text  string
	trunc bool
	msg   string
}

type pvState struct {
	want    bool    // the person wants the preview open (remembered)
	open    bool    // current target
	anim    float64 // 0 closed .. 1 open
	tab     float64 // tab visibility 0..1
	fade    float64 // content opacity (dips while a new file loads)
	path    string  // file the drawer currently shows or is loading
	kind    string  // doc, pdf or image
	text    bool    // Text mode (instead of Page)
	loading bool
	msg     string
	doc     *docResp
	tdoc    *docResp // plain-text rendering of doc or of the PDF's text layer
	plain   string   // the text offered by Copy text
	tstate  int      // PDF text: 0 not asked, 1 reading, 2 ready
	lines   []docLine
	pageH   float64 // laid-out page height (without padding) and total including notes
	totalH  float64
	laidW   float64
	laidU   float64
	scroll  float64
	seq     int
	dueAt   time.Time
	duePath string
	dueEnt  entry
	maxScr  float64
	entry   entry
	// PDF pages, rendered one at a time by pdftoppm as they scroll into view
	pdfN    int
	pdfAsp  float64
	pdfW    int
	pdfImgs map[int]*ebiten.Image
	pdfBusy map[int]bool
}

func previewKindOf(e *entry) string {
	if e == nil || e.Dir {
		return ""
	}
	if e.Ext == "pdf" {
		return "pdf"
	}
	if isPicture(e) {
		return "image"
	}
	if _, ok := docKinds[e.Ext]; ok {
		return "doc"
	}
	if plainTextFile(e) { // scripts, code, settings files, and text with no extension (textkinds.go)
		return "doc"
	}
	return ""
}

// pvKind is the preview kind for an entry, or "" when no preview will be offered for it (unsupported,
// too large, a needed helper program is missing, or an earlier attempt failed). The tab hides for those.
func (g *Game) pvKind(e *entry) string {
	k := previewKindOf(e)
	if k == "" || g.pvFailed[e.Path] {
		return ""
	}
	switch k {
	case "pdf":
		if !havePDFRender() || e.Size > maxPDFBytes {
			return ""
		}
	case "doc":
		if e.Size > maxDocBytes {
			return ""
		}
	case "image":
		if e.Size > maxImageBytes {
			return ""
		}
	}
	return k
}

func (g *Game) pvFail(path, msg string) {
	if g.pvFailed == nil {
		g.pvFailed = map[string]bool{}
	}
	g.pvFailed[path] = true
	if msg != "" {
		g.toast(msg)
	}
}

func (g *Game) pvTextable() bool {
	return g.pv.kind == "doc" || (g.pv.kind == "pdf" && havePDFText())
}
func (g *Game) pvAsText() bool { return g.pv.text && g.pvTextable() }

// pvDoc is the document the page layout draws.
func (g *Game) pvDoc() *docResp {
	if g.pvAsText() {
		return g.pv.tdoc
	}
	return g.pv.doc
}

// pvGeom returns the drawer rectangle when fully open, the x where the panel edge is, and the right clip.
func (g *Game) pvGeom() (dx, dy, dw, dh, edge float64, havePanel bool) {
	u := g.sc
	px, _, _, _, ok := g.panelRect()
	edge = float64(g.W)
	right := float64(g.W)
	if ok {
		edge = px
		right = px - 12*u
	}
	// Up to 680 wide, but on a smaller window it leaves the helix about 420 to the left of it (it never goes below
	// 480 for that, so a page stays readable).
	dw = math.Min(680*u, right-420*u)
	if dw < 480*u {
		dw = math.Min(480*u, right-36*u)
	}
	if dw < 160*u {
		dw = math.Min(160*u, float64(g.W))
	}
	_, oy, _, oh, _, _ := g.opsGeom()
	dy = oy + oh + 10*u // below the File actions slide-out (F9), so the two never overlap
	dh = float64(g.H) - dy - 34*u
	return right - dw, dy, dw, dh, edge, ok
}

// pvRect is the drawer's current on-screen rectangle (sliding), used for hit tests.
func (g *Game) pvRect() (x, y, w, h float64, ok bool) {
	if g.pv.anim <= 0.001 {
		return 0, 0, 0, 0, false
	}
	dx, dy, dw, dh, edge, _ := g.pvGeom()
	e := easeOut(g.pv.anim)
	shift := (1 - e) * (edge - dx)
	left := dx + shift
	right := math.Min(left+dw, edge)
	if right <= left {
		return 0, 0, 0, 0, false
	}
	return left, dy, right - left, dh, true
}

func easeOut(p float64) float64 { return 1 - math.Pow(1-clamp(p, 0, 1), 3) }

func (g *Game) overDrawer(mx, my float64) bool {
	x, y, w, h, ok := g.pvRect()
	return ok && mx >= x && mx <= x+w && my >= y && my <= y+h
}

func (g *Game) pvTabVisible() bool { return g.pvKind(g.cur()) != "" }

func (g *Game) pvToggle() {
	if !g.pvTabVisible() {
		return
	}
	g.pvWantToggle()
}

// pvWantToggle switches preview on or off, whatever is in front: the document switch, Ctrl+P, and P on a file that can
// be previewed. With it on, the drawer opens by itself whenever a file that can be previewed comes to the front.
func (g *Game) pvWantToggle() {
	if g.pv.want {
		g.pvClose(true)
		return
	}
	g.pvSetWant(true)
	if g.pvTabVisible() {
		g.pv.open = true
		g.pvQueue(g.cur(), time.Time{})
	} else {
		g.toast("Preview on: it opens when a file that can be previewed is in front")
	}
}

func (g *Game) pvClose(byUser bool) {
	if byUser {
		g.pvSetWant(false)
	}
	g.pv.open = false
	g.pv.duePath = ""
}

func (g *Game) pvSetWant(v bool) {
	g.pv.want = v
	g.st.setPreview(v)
}

// pvQueue schedules loading the entry's preview (a short delay lets you flick through files without loading each).
func (g *Game) pvQueue(e *entry, at time.Time) {
	if e == nil || g.pv.path == e.Path && g.pv.duePath == "" {
		return
	}
	g.pv.duePath, g.pv.dueEnt, g.pv.dueAt = e.Path, *e, at
}

func (g *Game) pvSetText(on bool) {
	if g.pv.text == on {
		return
	}
	g.pv.text = on
	g.pv.lines, g.pv.scroll = nil, 0
}

// pvEnsureText starts reading a PDF's text layer the first time Text mode is shown.
func (g *Game) pvEnsureText() {
	if g.pv.kind != "pdf" || g.pv.tstate != 0 || !g.pvAsText() {
		return
	}
	g.pv.tstate = 1
	seq, path := g.pv.seq, g.pv.path
	go func() {
		t, trunc, msg := pdfPlainText(path)
		g.txtCh <- txtResult{seq, t, trunc, msg}
		ebiten.ScheduleFrame()
	}()
}

// textDoc turns plain text into blocks of up to 30 lines (so very long text can be cut at a block boundary).
func textDoc(s string, trunc bool) *docResp {
	d := &docResp{Truncated: trunc}
	ls := strings.Split(s, "\n")
	for i := 0; i < len(ls); i += 30 {
		d.Blocks = append(d.Blocks, block{K: "pre", Text: strings.ReplaceAll(strings.Join(ls[i:min(i+30, len(ls))], "\n"), "\t", "    ")})
	}
	return d
}

func (g *Game) pvCopy() {
	t := g.pv.plain
	if t == "" {
		g.toast("There is no text to copy yet.")
		return
	}
	go func() {
		if err := copyToClipboard(t); err != nil {
			g.msgCh <- "Copy failed: " + err.Error()
		} else {
			g.msgCh <- "Text copied"
		}
		ebiten.ScheduleFrame()
	}()
}

// pvSync runs every frame: it keeps the tab, the drawer and the loaded document in step with the selection.
func (g *Game) pvSync(now time.Time) {
	e := g.cur()
	g.imgSync(e, now)
	kind := g.pvKind(e)
	if kind == "" || !g.pv.want {
		g.pv.open = false
		g.pv.duePath = ""
	} else {
		g.pv.open = true
		if e.Path != g.pv.path && e.Path != g.pv.duePath {
			delay := time.Duration(0)
			if g.pv.anim > 0.5 {
				delay = 140 * time.Millisecond
			}
			g.pvQueue(e, now.Add(delay))
		}
	}
	if g.pv.duePath != "" && !now.Before(g.pv.dueAt) {
		g.pvStart(g.pv.dueEnt)
		g.pv.duePath = ""
	}
	for {
		select {
		case m := <-g.msgCh:
			g.toast(m)
		case r := <-g.pvCh:
			if r.seq != g.pv.seq {
				break
			}
			g.pv.loading = false
			if r.msg != "" {
				g.pvFail(r.path, r.msg)
				break
			}
			g.pv.doc, g.pv.pdfN = r.doc, r.pages
			if r.doc != nil {
				g.pv.plain = plainTextOf(r.doc)
				g.pv.tdoc = textDoc(g.pv.plain, r.doc.Truncated)
			}
			g.pv.lines, g.pv.laidW, g.pv.scroll = nil, 0, 0
		case r := <-g.txtCh:
			if r.seq != g.pv.seq {
				break
			}
			if r.msg != "" {
				g.pv.tstate = 0
				g.pv.text = false
				g.toast(r.msg)
				break
			}
			g.pv.tstate, g.pv.plain = 2, r.text
			g.pv.tdoc = textDoc(r.text, r.trunc)
			g.pv.lines, g.pv.laidW, g.pv.scroll = nil, 0, 0
		case r := <-g.pdfCh:
			if r.seq != g.pv.seq {
				break
			}
			delete(g.pv.pdfBusy, r.page)
			if r.err != nil || r.img == nil {
				if len(g.pv.pdfImgs) == 0 && r.page == 1 {
					g.pvFail(g.pv.path, "This PDF could not be shown.")
				}
				break
			}
			im := shrinkImage(r.img, 4096)
			if g.pv.pdfAsp == 0 {
				b := im.Bounds()
				g.pv.pdfAsp = float64(b.Dy()) / float64(b.Dx())
			}
			g.pv.pdfImgs[r.page] = ebiten.NewImageFromImage(im)
		default:
			goto done
		}
	}
done:
	if kind == "image" && g.img.failed && e != nil && g.img.path == e.Path {
		g.pvFail(e.Path, pictureFailMsg(e.Path))
	}
	g.pvEnsureText()
	if !g.pv.open && g.pv.anim <= 0.001 && g.pv.path != "" {
		g.pv.path, g.pv.doc, g.pv.tdoc, g.pv.lines, g.pv.msg, g.pv.loading, g.pv.plain = "", nil, nil, nil, "", false, ""
		g.pv.pdfImgs, g.pv.pdfBusy, g.pv.pdfN, g.pv.kind = nil, nil, 0, ""
		g.pv.seq++
	}
}

func (g *Game) pvStart(e entry) {
	g.pv.seq++
	seq := g.pv.seq
	g.pv.path, g.pv.entry, g.pv.scroll = e.Path, e, 0
	g.pv.kind = previewKindOf(&e)
	g.pv.doc, g.pv.tdoc, g.pv.plain, g.pv.lines, g.pv.msg, g.pv.tstate = nil, nil, "", nil, "", 0
	g.pv.pdfImgs, g.pv.pdfBusy, g.pv.pdfN, g.pv.pdfAsp, g.pv.pdfW = map[int]*ebiten.Image{}, map[int]bool{}, 0, 0, 0
	if g.pv.kind == "image" {
		g.pv.loading = false
		return
	}
	g.pv.loading = true
	path, ext, kind := e.Path, e.Ext, g.pv.kind
	ch := g.pvCh
	go func() {
		if kind == "pdf" {
			n, msg := pdfPageCount(path)
			ch <- pvResult{seq: seq, path: path, msg: msg, pages: n}
		} else {
			d, msg := loadDoc(path, ext)
			ch <- pvResult{seq: seq, path: path, doc: d, msg: msg}
		}
		ebiten.ScheduleFrame()
	}()
}

// pdfRequest renders a PDF page in the background (at most two at a time).
func (g *Game) pdfRequest(page, width int) {
	if g.pv.pdfBusy[page] || len(g.pv.pdfBusy) >= 2 {
		return
	}
	g.pv.pdfBusy[page] = true
	seq, path := g.pv.seq, g.pv.path
	go func() {
		img, err := pdfRenderPage(path, page, width)
		g.pdfCh <- pdfPageResult{seq, page, img, err}
		ebiten.ScheduleFrame()
	}()
}

// pvAnimate advances the slide, tab fade and content fade; it returns true while something moves.
func (g *Game) pvAnimate(dt float64) bool {
	busy := false
	step := func(v *float64, target, speed float64) {
		if math.Abs(*v-target) < 0.002 {
			*v = target
			return
		}
		if *v < target {
			*v = math.Min(target, *v+dt*speed)
		} else {
			*v = math.Max(target, *v-dt*speed)
		}
		busy = true
	}
	tabT := 0.0
	if g.pvTabVisible() {
		tabT = 1
	}
	openT := 0.0
	if g.pv.open {
		openT = 1
	}
	fadeT := 1.0
	if g.pv.loading || g.pv.duePath != "" || g.img.loading && g.pv.kind == "image" {
		fadeT = 0.35
	}
	step(&g.pv.tab, tabT, 1/0.2)
	step(&g.pv.anim, openT, 1/0.22)
	step(&g.pv.fade, fadeT, 1/0.15)
	return busy || g.pv.loading || g.pv.duePath != "" || len(g.pv.pdfBusy) > 0 || g.img.loading
}

// ---------- layout ----------

func runsText(rs []run) string {
	var sb strings.Builder
	for _, r := range rs {
		sb.WriteString(r.T)
	}
	return sb.String()
}

func blocksText(bs []block) string {
	var parts []string
	for _, b := range bs {
		if t := strings.TrimSpace(runsText(b.Runs) + b.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// wrapWords wraps by words (and hard-breaks over-long words); newlines start new lines.
func wrapWords(s string, maxW, size float64, bold bool) []string {
	var out []string
	fits := func(t string) bool { w, _ := measure(t, size, bold); return w <= maxW }
	for _, para := range strings.Split(s, "\n") {
		cur := ""
		for _, w := range strings.Split(para, " ") {
			try := w
			if cur != "" {
				try = cur + " " + w
			}
			if cur != "" && !fits(try) {
				out = append(out, cur)
				cur = w
			} else {
				cur = try
			}
			for !fits(cur) && len([]rune(cur)) > 1 { // a single word wider than the line
				r := []rune(cur)
				lo, hi := 1, len(r)-1
				for lo < hi {
					mid := (lo + hi + 1) / 2
					if fits(string(r[:mid])) {
						lo = mid
					} else {
						hi = mid - 1
					}
				}
				out = append(out, string(r[:lo]))
				cur = string(r[lo:])
			}
		}
		out = append(out, cur)
	}
	return out
}

// layoutPV lays the document out for the current page width; it is cached until the width or scale changes.
func (g *Game) layoutPV(pageW, u float64) {
	if g.pv.lines != nil && g.pv.laidW == pageW && g.pv.laidU == u {
		return
	}
	g.pv.laidW, g.pv.laidU = pageW, u
	g.pv.lines = []docLine{}
	d := g.pvDoc()
	if d == nil {
		return
	}
	pad := 34 * u
	cw := pageW - 2*pad
	y := pad
	var ls []docLine
	extra := map[string]bool{}
	count := 0
	text := func(x, yy, size float64, s string, bold bool, col color.NRGBA) {
		ls = append(ls, docLine{kind: 0, x: x, y: yy, size: size, text: s, bold: bold, col: col})
		count++
	}
	short := false
	var counters []int
	for _, b := range d.Blocks {
		if b.K != "li" {
			counters = counters[:0]
		}
		if count > maxPVLines {
			short = true
			break
		}
		switch b.K {
		case "h":
			size := []float64{0, 24, 20, 17, 15, 14, 13}[int(clamp(float64(b.L), 1, 6))]
			size *= u
			y += 8 * u
			for _, l := range wrapWords(runsText(b.Runs), cw, size, true) {
				lh := size * 1.35
				text(pad, y+lh/2, size, l, true, pgInk)
				y += lh
			}
			y += 4 * u
		case "li":
			size := 13.5 * u
			ind := float64(b.L) * 18 * u
			mark := "•"
			lv := min(max(b.L, 0), 8)
			for len(counters) <= lv {
				counters = append(counters, 0)
			}
			counters = counters[:lv+1]
			if b.Ord {
				counters[lv]++
				mark = fmt.Sprintf("%d.", counters[lv])
			} else {
				counters[lv] = 0
			}
			lines := wrapWords(runsText(b.Runs), cw-ind-22*u, size, false)
			for i, l := range lines {
				lh := size * 1.45
				if i == 0 {
					text(pad+ind, y+lh/2, size, mark, false, pgMute)
				}
				text(pad+ind+22*u, y+lh/2, size, l, false, pgInk)
				y += lh
			}
			y += 3 * u
		case "quote":
			size := 13.5 * u
			lines := wrapWords(runsText(b.Runs), cw-14*u, size, false)
			top := y
			for _, l := range lines {
				lh := size * 1.5
				text(pad+14*u, y+lh/2, size, l, false, pgMute)
				y += lh
			}
			ls = append(ls, docLine{kind: 1, x: pad, y: top, w: 3 * u, h: y - top, col: colAccent})
			y += 10 * u
		case "code": // code, scripts and plain text, in Go Mono
			size := 12 * u
			lines := wrapMono(b.Text, cw-16*u, size)
			lh := size * 1.4
			ls = append(ls, docLine{kind: 1, x: pad, y: y, w: cw, h: float64(len(lines))*lh + 14*u, col: pgCode})
			y += 7 * u
			for _, l := range lines {
				ls = append(ls, docLine{kind: 3, x: pad + 8*u, y: y + lh/2, size: size, text: l, col: pgInk})
				count++
				y += lh
			}
			y += 7*u + 10*u
		case "table":
			ncols := 0
			for _, r := range b.Rows {
				ncols = max(ncols, len(r))
			}
			if ncols == 0 {
				break
			}
			size := 12.5 * u
			lh := size * 1.4
			// column widths follow the content (clamped), then shrink to fit the page;
			// columns that still do not fit are left out with a note
			want := make([]float64, ncols)
			for _, r := range b.Rows {
				for i, c := range r {
					w, _ := measure(blocksText(c), size, false)
					want[i] = max(want[i], w+14*u)
				}
			}
			minW, maxW := 56*u, 220*u
			for i := range want {
				want[i] = min(max(want[i], 48*u), maxW)
			}
			shown, total := 0, 0.0
			for shown < ncols && total+minW <= cw+0.5 {
				total += want[shown]
				shown++
			}
			if shown < ncols {
				// recompute with only the columns that can have at least the minimum width
				total = 0
				for i := 0; i < shown; i++ {
					total += want[i]
				}
			} else {
				total = 0
				for _, w := range want {
					total += w
				}
			}
			if total > cw {
				f := cw / total
				for i := 0; i < shown; i++ {
					want[i] = max(want[i]*f, minW)
				}
			}
			colX := make([]float64, shown+1)
			colX[0] = pad
			for i := 0; i < shown; i++ {
				colX[i+1] = colX[i] + want[i]
			}
			if shown < ncols {
				extra[fmt.Sprintf("Only the first %d of %d columns fit on the page.", shown, ncols)] = true
			}
			for _, r := range b.Rows {
				cells := make([][]string, min(len(r), shown))
				rows := 1
				for i := range cells {
					cells[i] = wrapWords(blocksText(r[i]), want[i]-12*u, size, false)
					rows = max(rows, len(cells[i]))
				}
				rh := float64(rows)*lh + 10*u
				for i := range cells {
					x, colW := colX[i], want[i]
					ls = append(ls, docLine{kind: 2, x: x, y: y, w: colW, h: rh, col: pgBorder})
					for j, l := range cells[i] {
						text(x+6*u, y+5*u+float64(j)*lh+lh/2, size, l, false, pgInk)
					}
				}
				y += rh
			}
			y += 10 * u
		case "pre":
			size := 12 * u
			for _, l := range wrapWords(b.Text, cw, size, false) {
				lh := size * 1.4
				text(pad, y+lh/2, size, l, false, pgInk)
				y += lh
			}
		default:
			size := 13.5 * u
			for _, l := range wrapWords(runsText(b.Runs), cw, size, false) {
				lh := size * 1.5
				text(pad, y+lh/2, size, l, false, pgInk)
				y += lh
			}
			y += 9 * u
		}
	}
	g.pv.pageH = y + pad
	g.pv.lines = ls
	// notes sit on the dark backdrop below the page
	notes := append([]string{}, d.Notes...)
	for n := range extra {
		notes = append(notes, n)
	}
	if d.Truncated {
		notes = append([]string{"Preview truncated: the document is very large."}, notes...)
	}
	if short {
		notes = append([]string{"Preview shortened in the native app; use Open for the full document."}, notes...)
	}
	ny := g.pv.pageH + 14*u
	for _, n := range notes {
		for _, l := range wrapWords(n, pageW, 12*u, false) {
			g.pv.lines = append(g.pv.lines, docLine{kind: 0, x: 0, y: ny + 8*u, size: 12 * u, text: l, col: colMute, outside: true})
			ny += 16 * u
		}
	}
	g.pv.totalH = ny + 8*u
	if g.pv.totalH < g.pv.pageH {
		g.pv.totalH = g.pv.pageH
	}
}

// ---------- drawing ----------

// drawImgFit draws img scaled (never above maxScale) to fit inside the box, centred.
func drawImgFit(dst *ebiten.Image, img *ebiten.Image, x, y, w, h, maxScale float64) {
	b := img.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	if iw == 0 || ih == 0 {
		return
	}
	s := math.Min(math.Min(w/iw, h/ih), maxScale)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(s, s)
	op.GeoM.Translate(x+(w-iw*s)/2, y+(h-ih*s)/2)
	dst.DrawImage(img, op)
}

// drawDrawer draws the sliding preview. It is drawn before the details panel so the panel covers its edge.
func (g *Game) drawDrawer(screen *ebiten.Image) {
	if g.pv.anim <= 0.001 {
		return
	}
	u := g.sc
	dx, dy, dw, dh, edge, _ := g.pvGeom()
	e := easeOut(g.pv.anim)
	left := dx + (1-e)*(edge-dx)
	clipR := int(edge)
	if clipR <= 0 {
		return
	}
	dst := screen.SubImage(image.Rect(0, int(dy), clipR, int(dy+dh)+1)).(*ebiten.Image)
	fillRRect(dst, left, dy, dw, dh, 10*u, withA(colAccent, 0.28))
	fillRRect(dst, left+u, dy+u, dw-2*u, dh-2*u, 9*u, color.NRGBA{6, 22, 43, 250})
	hh := 40 * u
	title := g.pv.entry.Name
	if g.pv.path == "" {
		title = ""
	}
	active := g.pv.open
	cb := 30 * u
	var closeFn func()
	if active {
		closeFn = func() { g.pvClose(true) }
	}
	cbx, cby, cbh := left+dw-cb-8*u, dy+(hh-cb*0.9)/2, cb*0.9
	g.btn(dst, cbx, cby, cb, cbh, "", false, false, false, closeFn)
	line(dst, cbx+cb/2-5*u, cby+cbh/2-5*u, cbx+cb/2+5*u, cby+cbh/2+5*u, 1.6*u, colFg)
	line(dst, cbx+cb/2-5*u, cby+cbh/2+5*u, cbx+cb/2+5*u, cby+cbh/2-5*u, 1.6*u, colFg)
	rx := cbx - 8*u // right edge of what is left of the close button
	asText := g.pvAsText()
	if g.pvTextable() && g.pv.path != "" {
		bh2 := 26 * u
		by2 := dy + (hh-bh2)/2
		if asText {
			cw, _ := measure("Copy text", 12.5*u, false)
			cw += 22 * u
			var fn func()
			if active {
				fn = g.pvCopy
			}
			g.btn(dst, rx-cw, by2, cw, bh2, "Copy text", false, false, g.pv.plain == "", fn)
			rx -= cw + 10*u
		}
		tw, _ := measure("Text", 12.5*u, false)
		pw, _ := measure("Page", 12.5*u, false)
		tw, pw = tw+20*u, pw+20*u
		var fText, fPage func()
		if active {
			fText, fPage = func() { g.pvSetText(true) }, func() { g.pvSetText(false) }
		}
		g.btn(dst, rx-tw, by2, tw, bh2, "Text", asText, false, false, fText)
		g.btn(dst, rx-tw-pw+u, by2, pw, bh2, "Page", !asText, false, false, fPage)
		rx -= tw + pw + 6*u
	}
	drawText(dst, ellipsize(title, math.Max(40*u, rx-(left+14*u)), 13.5*u, true), left+14*u, dy+hh/2, 13.5*u, colFg, true, alignLeft)
	rect(dst, left+u, dy+hh, dw-2*u, u, withA(colAccent, 0.28))

	bx, by, bw, bh := left+u, dy+hh+u, dw-2*u, dh-hh-2*u
	rect(dst, bx, by, bw, bh-4*u, color.NRGBA{2, 10, 22, 150})
	bodyClip := image.Rect(int(bx), int(by), int(math.Min(bx+bw, float64(clipR))), int(by+bh-4*u))
	if bodyClip.Dx() <= 0 {
		return
	}
	body := screen.SubImage(bodyClip).(*ebiten.Image)
	fade := g.pv.fade
	msgCol := withA(colMute, fade)
	centre := func(s string, dy2 float64) {
		for i, l := range wrapWords(s, bw-40*u, 13.5*u, false) {
			drawText(body, l, bx+bw/2, by+bh/2+dy2+float64(i)*20*u, 13.5*u, msgCol, false, alignCenter)
		}
	}
	pad := 18 * u
	pageW := bw - 2*pad
	shadowed := func(x, y, w, h float64) {
		for i := 3; i >= 1; i-- {
			fillRRect(body, x-float64(i)*u, y-float64(i)*u+2*u, w+2*float64(i)*u, h+2*float64(i)*u, 4*u, withA(color.NRGBA{0, 0, 0, 255}, 0.10*fade))
		}
		fillRRect(body, x, y, w, h, 3*u, withA(pgPaper, fade))
	}
	scrollbar := func(total float64) {
		if g.pv.maxScr > 0 {
			th := math.Max(24*u, (bh-4*u)*(bh-4*u)/(total+2*pad))
			ty := by + (bh-4*u-th)*g.pv.scroll/g.pv.maxScr
			fillRRect(body, bx+bw-6*u, ty, 3*u, th, 1.5*u, withA(colAccent, 0.5))
		}
	}
	switch {
	case g.pv.kind == "image":
		g.pv.maxScr = 0
		sy := by + pad
		sh := bh - 4*u - 2*pad
		shadowed(bx+pad, sy, pageW, sh)
		switch {
		case g.img.img != nil && g.img.path == g.pv.path:
			drawImgFit(body, g.img.img, bx+pad+14*u, sy+14*u, pageW-28*u, sh-28*u, u)
		case g.img.failed:
			centre(pictureFailMsg(g.pv.path), 0)
		default:
			drawText(body, "Loading…", bx+bw/2, sy+sh/2, 13.5*u, withA(pgMute, fade), false, alignCenter)
		}
		return
	case g.pv.loading || (g.pvAsText() && g.pv.tstate == 1):
		centre("Loading…", 0)
		return
	case g.pv.msg != "":
		centre(g.pv.msg, 0)
		return
	case g.pv.kind == "pdf" && !asText:
		if g.pv.pdfN == 0 {
			return
		}
		wpx := int(math.Min(pageW, 1600))
		if g.pv.pdfW == 0 || math.Abs(float64(wpx-g.pv.pdfW)) > 0.2*float64(g.pv.pdfW) {
			g.pv.pdfW, g.pv.pdfImgs = wpx, map[int]*ebiten.Image{}
		}
		asp := g.pv.pdfAsp
		if asp == 0 {
			asp = 1.414
		}
		ph, gap := pageW*asp, 14*u
		total := float64(g.pv.pdfN)*(ph+gap) - gap
		g.pv.maxScr = math.Max(0, total+2*pad-bh)
		g.pv.scroll = clamp(g.pv.scroll, 0, g.pv.maxScr)
		first := max(0, int(math.Floor((g.pv.scroll-pad)/(ph+gap))))
		mid := 0
		for i := first; i < g.pv.pdfN; i++ {
			top := by + pad - g.pv.scroll + float64(i)*(ph+gap)
			if top > by+bh {
				break
			}
			shadowed(bx+pad, top, pageW, ph)
			if im := g.pv.pdfImgs[i+1]; im != nil {
				op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
				b := im.Bounds()
				s := math.Min(pageW/float64(b.Dx()), ph/float64(b.Dy()))
				op.GeoM.Scale(s, s)
				op.GeoM.Translate(bx+pad+(pageW-float64(b.Dx())*s)/2, top)
				op.ColorScale.ScaleAlpha(float32(fade))
				body.DrawImage(im, op)
			} else {
				drawText(body, "Rendering page "+fmt.Sprint(i+1)+"…", bx+pad+pageW/2, top+math.Min(ph/2, 60*u), 12.5*u, withA(pgMute, fade), false, alignCenter)
				g.pdfRequest(i+1, g.pv.pdfW)
			}
			if top+ph/2 > by+bh/2 && mid == 0 {
				mid = i + 1
			}
		}
		// keep only a handful of rendered pages in memory, those nearest to the one in view
		for len(g.pv.pdfImgs) > 10 {
			far, fd := 0, -1
			for p := range g.pv.pdfImgs {
				if d := p - max(mid, 1); d < 0 && -d > fd || d >= 0 && d > fd {
					far, fd = p, d
				}
			}
			delete(g.pv.pdfImgs, far)
		}
		scrollbar(total)
		return
	case g.pvDoc() == nil:
		return
	}
	g.layoutPV(pageW, u)
	g.pv.maxScr = math.Max(0, g.pv.totalH+2*pad-bh)
	g.pv.scroll = clamp(g.pv.scroll, 0, g.pv.maxScr)
	px, py := bx+pad, by+pad-g.pv.scroll
	shadowed(px, py, pageW, g.pv.pageH)
	top, bottom := by-40*u, by+bh+40*u
	for _, l := range g.pv.lines {
		ly := py + l.y
		if ly+l.h < top || ly-l.size > bottom {
			continue
		}
		switch l.kind {
		case 1:
			rect(body, px+l.x, ly, l.w, l.h, withA(l.col, fade))
		case 2:
			c := withA(l.col, fade)
			rect(body, px+l.x, ly, l.w, u, c)
			rect(body, px+l.x, ly+l.h-u, l.w, u, c)
			rect(body, px+l.x, ly, u, l.h, c)
			rect(body, px+l.x+l.w-u, ly, u, l.h, c)
		case 3:
			drawTextMono(body, l.text, px+l.x, ly, l.size, withA(l.col, fade))
		default:
			drawText(body, l.text, px+l.x, ly, l.size, withA(l.col, fade), l.bold, alignLeft)
		}
	}
	scrollbar(g.pv.totalH)
}

// drawArrow draws a filled triangle (pointing left or right) of the given height centred on (cx, cy).
func drawArrow(dst *ebiten.Image, cx, cy, h float64, left bool, c color.Color) {
	w := h * 0.56
	for i := 0.0; i < h; i++ {
		t := 1 - math.Abs(2*(i+0.5)/h-1)
		if left { // tip on the left: rows are right-aligned
			rect(dst, cx+w/2-w*t, cy-h/2+i, w*t, 1, c)
		} else {
			rect(dst, cx-w/2, cy-h/2+i, w*t, 1, c)
		}
	}
}

// drawPVTab draws the tab on the panel's (or the preview's) outer edge. It is drawn after the panel.
func (g *Game) drawPVTab(dst *ebiten.Image) {
	if g.pv.tab <= 0.01 {
		return
	}
	u := g.sc
	// The tab never moves: it stays on the details panel's edge whether the preview is open or closed.
	_, _, _, _, right, _ := g.pvGeom()
	w, h := 20*u, 52*u
	slide := (1 - g.pv.tab) * 14 * u
	x := right - w + slide
	y := float64(g.H) - clamp(float64(g.H)*0.16, 48*u, 130*u) - h
	y = clamp(y, 60*u, float64(g.H)-h-8*u)
	a := g.pv.tab
	hot := g.mx >= x && g.mx <= x+w && g.my >= y && g.my <= y+h
	col := withA(colAccent, a)
	if hot {
		col = withA(lerpCol(colAccent, color.NRGBA{255, 255, 255, 255}, 0.18), a)
	}
	fillRRect(dst, x-3*u, y+3*u, w, h, 8*u, color.NRGBA{0, 0, 0, uint8(70 * a)})
	fillRRect(dst, x, y, w, h, 8*u, col)
	rect(dst, x+w-8*u, y, 8*u, h, col)
	drawArrow(dst, x+w/2-u, y+h/2, 14*u, !g.pv.open, withA(colInk, a))
	if g.pv.tab > 0.5 {
		g.addRegion(x, y, w, h, g.pvToggle)
	}
}

// drawPVSwitch draws the preview switch: a small tab tucked behind the top-left edge of the details panel (or the
// window's right edge when there is no panel) that shows whether preview is on, and switches it. It is drawn before
// the panel, so the panel hides its right end. The state is in the page itself, not only in its colour: off is a dim
// outlined page, on is a solid, bright page with a soft glow.
func (g *Game) drawPVSwitch(dst *ebiten.Image) {
	u := g.sc
	edge, top := float64(g.W), 68*u
	if px, py, _, _, ok := g.panelRect(); ok {
		edge, top = px, py
	}
	w, h := 26*u, 32*u // the part that shows
	x, y := edge-w, top+14*u
	on := g.pv.want
	hot := g.mx >= x && g.mx <= x+w && g.my >= y && g.my <= y+h && g.modal == nil && g.np == nil
	fill := color.NRGBA{8, 24, 46, 245}
	if hot {
		fill = lerpCol(fill, color.NRGBA{255, 255, 255, 255}, 0.12)
	}
	// Clip at the panel's edge: the panel is slightly see-through, so the hidden end must not be drawn at all.
	dst = dst.SubImage(image.Rect(int(x-8*u), int(y-8*u), int(math.Ceil(edge)), int(y+h+8*u))).(*ebiten.Image)
	// rounded like the other tabs; it runs on under the panel, which covers its right end
	fillRRect(dst, x-3*u, y+3*u, w+14*u, h, 8*u, color.NRGBA{0, 0, 0, 60})
	fillRRect(dst, x, y, w+14*u, h, 8*u, withA(colAccent, 0.45))
	fillRRect(dst, x+u, y+u, w+14*u-2*u, h-2*u, 7*u, fill)
	// the page: a folded corner and three lines of text
	cx, cy := x+w/2, y+h/2
	pw, ph, f := 12*u, 16*u, 4*u
	l, t := cx-pw/2, cy-ph/2
	pts := [][2]float64{{l, t}, {l + pw - f, t}, {l + pw, t + f}, {l + pw, t + ph}, {l, t + ph}}
	if on {
		glow := lerpCol(colAccent, color.NRGBA{255, 255, 255, 255}, 0.35)
		for r := 13.0; r >= 7; r -= 2 { // the soft glow behind the page
			fillCircle(dst, cx, cy, r*u, withA(glow, 0.10))
		}
		page := lerpCol(colAccent, color.NRGBA{255, 255, 255, 255}, 0.75)
		fillPoly(dst, pts, page)
		fillPoly(dst, [][2]float64{{l + pw - f, t}, {l + pw, t + f}, {l + pw - f, t + f}}, lerpCol(page, color.NRGBA{0, 0, 0, 255}, 0.25))
		for i := 0.0; i < 3; i++ {
			rect(dst, l+2.5*u, t+6*u+i*3.2*u, pw-5*u-boolF(i == 2)*3*u, 1.3*u, withA(colInk, 0.8))
		}
	} else {
		ink := withA(colFg, 0.45)
		if hot {
			ink = withA(colFg, 0.8)
		}
		for k := range pts { // the outline of the page
			a, b := pts[k], pts[(k+1)%len(pts)]
			line(dst, a[0], a[1], b[0], b[1], 1.3*u, ink)
		}
		line(dst, l+pw-f, t, l+pw-f, t+f, 1.1*u, ink)
		line(dst, l+pw-f, t+f, l+pw, t+f, 1.1*u, ink)
		for i := 0.0; i < 3; i++ {
			rect(dst, l+2.5*u, t+6*u+i*3.2*u, pw-5*u-boolF(i == 2)*3*u, 1.1*u, ink)
		}
	}
	if hot {
		tip := "Preview off · " + modName() + "P"
		if on {
			tip = "Preview on · " + modName() + "P"
		}
		g.tip, g.tipX, g.tipY = tip, x+w/2, y
	}
	g.addRegion(x, y, w, h, g.pvWantToggle)
}

// modName is how the shortcut key is written on this system: Cmd+ on a Mac, Ctrl+ elsewhere.
func modName() string {
	if runtime.GOOS == "darwin" {
		return "Cmd+"
	}
	return "Ctrl+"
}

func boolF(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// drawArrowDown draws a filled downward triangle of the given width centred on (cx, cy).
func drawArrowDown(dst *ebiten.Image, cx, cy, w float64, c color.Color) {
	h := w * 0.56
	for i := 0.0; i < h; i++ {
		t := 1 - (i+0.5)/h
		rect(dst, cx-w*t/2, cy-h/2+i, w*t, 1, c)
	}
}

// drawArrowUp draws a filled upward triangle of the given width centred on (cx, cy).
func drawArrowUp(dst *ebiten.Image, cx, cy, w float64, c color.Color) {
	h := w * 0.56
	for i := 0.0; i < h; i++ {
		t := (i + 0.5) / h
		rect(dst, cx-w*t/2, cy-h/2+i, w*t, 1, c)
	}
}
