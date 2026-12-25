package main

import (
	"context"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type region struct {
	x, y, w, h float64
	fn         func()
}

type box struct {
	i              int
	z              float64
	x0, y0, x1, y1 float64
}

type loadMsg struct {
	path   string // what was asked for (to retry after logging in to a server)
	seq    int
	resp   *listResp
	err    error
	focus  string
	noAnim bool
}

type statsMsg struct {
	seq  int
	rec  dirStats
	done bool
}

type modalState struct {
	title, body, ok string
	cancel          string // the other button; "" means Cancel, "-" none (a message with OK only)
	alt             string // a third choice, on the left (scripts: "Run it…"); "" for none
	fn, altFn       func()
	danger          bool // permanent action: Enter does not confirm it, only the button does
}

type options struct {
	max         int
	allowExec   bool
	mode        string
	shot        string
	shotFrames  int
	preview     bool // (testing) start with the document preview wanted open
	previewText bool // (testing) start in Text mode
	savePower   bool // Linux: switch to render-on-demand when idle (default is steady vsync)
	splash      bool // show the welcome card at the first start of the day
	forceSplash bool // (testing) show it now, whatever the day
	showAbout   bool // (testing) start with the About card open
	maxFixed    bool // -max was given explicitly, so it overrides the Settings choice
}

type Game struct {
	opt                options
	ix                 *index
	st                 *stateStore
	prefs              userPrefs // the Settings dialog's saved choices (a copy, refreshed when they change)
	set                *settingsDlg
	cm                 *ctxMenu // the right-click menu, when open
	lastCtxX, lastCtxY float64
	setGear            [4]float64
	sc                 float64 // device scale factor
	W                  int     // screen size in device pixels
	H                  int

	list          *listResp
	entries, view []entry
	filter        string
	filterFocus   bool
	filterPin     bool               // the slide-down filter bar was opened (button or /)
	filterT       float64            // 0 hidden .. 1 shown
	navPending    bool               // a folder listing is on its way
	navCancel     context.CancelFunc // stops a flattened walk that a newer navigation has replaced
	flat          bool               // the list is a flattened view of every file below the folder
	about         aboutState         // the welcome card / About
	scanFlat      bool               // a flattened walk is in progress
	scanN         *atomic.Int64      // files that walk has looked at so far
	scanSince     time.Time
	limitMsg      string // fixed notice: the list was cut at the limit, or some items could not be read
	workSince     time.Time
	spinT         float64
	scroll        float64
	target        float64
	spin, fade    float64
	entering      bool
	enterT0       time.Time
	mode          string
	showHidden    bool
	hover         int
	boxes         []box
	mem           map[string]int

	stats       map[string]dirStats
	own         *dirStats
	statsDone   bool
	statsCancel context.CancelFunc
	statsCh     chan statsMsg
	rev         int // bumped whenever anything the panel shows changes

	nav    int
	loadCh chan loadMsg

	mx, my                   float64
	pressed, moved, onCanvas bool
	dragging                 bool
	pressX, pressY, lastY    float64
	lastWheel                time.Time
	wheel                    wheelState
	snapPending              bool
	panelScroll, panelH      float64
	focusAsked               time.Time // last time the keyboard was asked for (focus.go)

	regions, nextRegions []region
	m3u                  m3uView
	rights, nextRights   []region // right-click regions (the checksum chiclets copy their value)
	modal                *modalState
	picked               map[string]bool // paths in the Select list
	pickList             []entry         // the Select list, in the order added
	anchor               string          // where Shift-click ranges start
	clip                 []string        // paths copied with Copy or Cut
	pickNew              bool            // pendingPick joins the Select list once the folder reloads
	cut                  bool            // the list was cut: Paste moves it
	shiftHeld            bool            // Shift is down (Send to Zip shows as Move to Zip)
	moveLatch            bool            // Move mode: the same as holding Shift, for people who cannot (one hand, sticky keys, a switch)
	pendingPick          []string        // made or pasted items to select once the folder reloads
	pasting              context.CancelFunc
	opCh                 chan opMsg
	uiCh                 chan func() // work finished in the background, to apply on the game's thread
	connecting           bool        // a server connection is being opened
	theme                themeState  // Match my desktop theme: the accent colour last read
	cairn                cairnState  // csCairn's bedrock, when csCairn is installed
	srvAt                [2]float64  // where the Servers menu opens (under its button), for Ctrl+S
	bgStopsNow           [3]color.NRGBA
	np                   *namePrompt // the name dialog (New folder, New file, Rename, Playlist), when open
	opsT                 float64     // 0 = the file-actions slide-out is hidden, 1 = out
	opsHint              string      // the hovered File actions button's description, drawn under the buttons
	help                 bool        // the help slide-out is open
	opsPin               bool
	opsLeave             time.Time
	toastMsg             string
	hu                   hashUI
	toastUntil           time.Time

	frame       int
	last        time.Time
	lastBusy    time.Time
	idle        bool
	colourInfo  bool       // the Colour caption box is open (colourinfo.go)
	presetsOpen bool       // the filter's preset list is open (filterpresets.go)
	presetsAt   [4]float64 // where the preset list is
	filterBar   [4]float64 // where the filter bar is
	colourAt    [4]float64 // where the Colour icon is
	drawNow     bool       // Draw paints this frame; false repeats the last picture (skipDraws)
	lastDraw    time.Time  // when Draw last painted
	drawW       int        // the size Draw last painted at
	drawH       int
	aud         *audioState // the track that was started; it keeps playing while you move around (nil until one is played)
	noFollowAud bool        // play-persist LED is off: scrolling to another song does not switch to it
	followPath  string      // song the focus is resting on, waiting to take over
	followSince time.Time
	noFollow    string // song the focus arrived on by navigating (never switched to)
	lastAudDir  string
	tip         string // hover text drawn on top of everything
	tipX, tipY  float64
	pv          pvState // document preview drawer
	pvCh        chan pvResult
	imgCh       chan imgResult
	pdfCh       chan pdfPageResult
	txtCh       chan txtResult
	msgCh       chan string
	img         imgState
	pvFailed    map[string]bool
	maximize    bool
	bg          *ebiten.Image
	bgW, bgH    int
	bd          *breakdowns
	bdRev       int
	bdMode      string
	quit        bool
	lastSave    time.Time
	outW, outH  int  // the window's real size, from Layout (winfit.go)
	sizeSynced  bool // Ebitengine was told the window's real size once after opening
	syncAt      time.Time
}

func newGame(opt options, st *stateStore, start, focus string, maximize bool) *Game {
	g := &Game{opt: opt, ix: newIndex(), st: st, sc: 1, mode: opt.mode, mem: map[string]int{}, hover: -1,
		stats: map[string]dirStats{}, statsDone: true, statsCh: make(chan statsMsg, 512), loadCh: make(chan loadMsg, 8),
		fade: 1, last: time.Now(), lastBusy: time.Now(), maximize: maximize, pvCh: make(chan pvResult, 4),
		imgCh: make(chan imgResult, 4), pdfCh: make(chan pdfPageResult, 8), txtCh: make(chan txtResult, 2), msgCh: make(chan string, 4), pvFailed: map[string]bool{},
		picked: map[string]bool{}, opCh: make(chan opMsg, 2), uiCh: make(chan func(), 16)}
	g.pv.want = st.snapshot().Preview || opt.preview
	g.applyPrefs(st.snapshot().Prefs)
	g.startAbout(opt, st)
	g.noFollowAud = st.snapshot().NoFollow
	g.pv.text = opt.previewText
	g.pv.fade = 1
	g.cairnInit()
	g.navigate(start, focus, false)
	return g
}

func (g *Game) toast(s string) { g.toastMsg, g.toastUntil = s, time.Now().Add(3500*time.Millisecond) }

func (g *Game) sel() int {
	if len(g.view) == 0 {
		return 0
	}
	return int(clamp(math.Round(g.target), 0, float64(len(g.view)-1)))
}

func (g *Game) cur() *entry {
	if len(g.view) == 0 {
		return nil
	}
	return &g.view[g.sel()]
}

// ---------- navigation ----------

func (g *Game) navigate(path, focus string, noAnim bool) { g.navigateOpt(path, focus, noAnim, false) }

// navigateOpt is navigate with the flattened view as an option. A flattened walk can take a while, so any newer
// navigation cancels it.
func (g *Game) navigateOpt(path, focus string, noAnim, flat bool) {
	g.nav++
	g.navPending = true
	g.stopStats() // moving on is immediate: stop counting the folder we are leaving
	g.statsDone = true
	if g.navCancel != nil {
		g.navCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.navCancel = cancel
	g.scanFlat = flat
	if flat {
		g.scanN, g.scanSince = new(atomic.Int64), time.Now()
		ctx = withProgress(ctx, g.scanN)
	}
	seq, hidden, max := g.nav, g.showHidden, g.limit()
	go func() {
		r, err := listDirOpt(ctx, path, hidden, max, flat)
		if ctx.Err() != nil {
			return
		}
		g.loadCh <- loadMsg{path, seq, r, err, focus, noAnim}
		ebiten.ScheduleFrame()
	}()
}

func (g *Game) up() {
	if g.list != nil && g.list.HasParent {
		g.navigate(g.list.Parent, g.list.Path, false)
	}
}

func (g *Game) home() {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		g.navigate(h, "", false)
	}
}

// working reports that something is in progress, so the busy ring is shown.
func (g *Game) working() bool {
	g.hu.mu.Lock()
	hb := g.hu.busyKey != ""
	g.hu.mu.Unlock()
	return g.navPending || !g.statsDone || g.pasting != nil || hb || g.connecting
}

func (g *Game) applyLoad(m loadMsg) {
	if m.seq != g.nav {
		return
	}
	g.navPending, g.scanFlat = false, false
	if m.err != nil {
		path, focus := m.path, m.focus
		if g.serverStep(m.err, "", func(string) { g.navigate(path, focus, false) }) {
			return // a server wants a password or a fingerprint check first; the folder opens after that
		}
		g.toast(m.err.Error())
		return
	}
	if g.list != nil {
		g.mem[g.list.Path] = g.sel()
	}
	g.stopStats()
	g.list, g.entries, g.view = m.resp, m.resp.Entries, m.resp.Entries
	g.flat = m.resp.Flat
	g.filter, g.filterFocus, g.filterPin = "", false, false
	idx := g.mem[m.resp.Path]
	if m.focus != "" {
		for i, e := range g.entries {
			if e.Path == m.focus {
				idx = i
			}
		}
	}
	g.target = clamp(float64(idx), 0, math.Max(0, float64(len(g.entries)-1)))
	g.scroll = g.target
	g.stats, g.own, g.hover = map[string]dirStats{}, nil, -1
	g.cairnFolderOpened(m.resp.Path)
	g.applyPicks()
	g.panelScroll = 0
	g.rev++
	if !m.noAnim {
		if g.reduced() {
			g.entering, g.fade, g.spin = false, 1, 0
		} else {
			g.entering, g.enterT0, g.fade, g.spin = true, time.Now(), 0, -2.4
		}
	}
	g.limitMsg = limitNotice(len(g.entries), m.resp.Truncated, m.resp.Flat, m.resp.Skipped)
	g.startStats(m.resp.Path)
}

// limitNotice is the fixed message shown when what is on screen is not everything. It is the same wording as the
// browser build.
func limitNotice(n int, truncated, flat bool, skipped int) string {
	var parts []string
	if truncated && flat {
		parts = append(parts, "Showing the first "+fmtN(int64(n))+" files. Flatten stopped here because the list is too long to show. Use the filter to narrow it, or unflatten and open a smaller folder.")
	} else if truncated {
		parts = append(parts, "Showing the first "+fmtN(int64(n))+" entries. This folder has more. Use the filter to find what you need.")
	}
	if skipped > 0 {
		who := "they are"
		item := "items"
		if skipped == 1 {
			who, item = "it is", "item"
		}
		parts = append(parts, fmtN(int64(skipped))+" "+item+" could not be read (permissions?), so "+who+" not listed.")
	}
	return strings.Join(parts, " ")
}

// scanVisible: a Flatten that has run for half a second shows its progress; quick ones never flash it.
func (g *Game) scanVisible() bool {
	return g.scanFlat && g.navPending && time.Since(g.scanSince) > 500*time.Millisecond
}

// cancelScan stops a running Flatten and leaves the folder as it was.
func (g *Game) cancelScan() {
	if g.navCancel != nil {
		g.navCancel()
	}
	g.nav++ // anything still in flight is ignored
	g.navPending, g.scanFlat = false, false
	if g.list != nil && !g.flat {
		g.startStats(g.list.Path)
	} else {
		g.statsDone = true
	}
	g.toast("Cancelled. The folder is unchanged.")
}

func (g *Game) stopStats() {
	if g.statsCancel != nil {
		g.statsCancel()
		g.statsCancel = nil
	}
}

func (g *Game) startStats(path string) {
	g.statsDone = true
	if g.flat {
		return
	}
	hasDirs := false
	for _, e := range g.entries {
		if e.Dir && !e.Link {
			hasDirs = true
		}
	}
	if path == "" || !hasDirs || isRemote(path) { // folder sizes on a server: not yet (they would walk the whole server)
		return
	}
	g.statsDone = false
	ctx, cancel := context.WithCancel(context.Background())
	g.statsCancel = cancel
	seq := g.nav
	go func() {
		runStats(ctx, g.ix, path, func(r dirStats) {
			select {
			case g.statsCh <- statsMsg{seq: seq, rec: r}:
				ebiten.ScheduleFrame()
			case <-ctx.Done():
			}
		})
		select {
		case g.statsCh <- statsMsg{seq: seq, done: true}:
			ebiten.ScheduleFrame()
		case <-ctx.Done():
		}
	}()
}

func (g *Game) drain() {
	for {
		select {
		case m := <-g.loadCh:
			g.applyLoad(m)
		case m := <-g.opCh:
			g.finishPaste(m)
		case fn := <-g.uiCh:
			fn()
		case m := <-g.statsCh:
			if m.seq != g.nav || g.list == nil {
				continue
			}
			if m.done {
				g.statsDone = true
			} else {
				g.stats[m.rec.Path] = m.rec
				if m.rec.Path == g.list.Path {
					r := m.rec
					g.own = &r
				}
			}
			g.rev++
		default:
			return
		}
	}
}

func (g *Game) setFilter(s string) {
	g.filter = s
	if strings.Trim(s, "; \t") == "" {
		g.view = g.entries
	} else {
		g.view = nil
		for _, e := range g.entries {
			if nameMatches(e.Name, s) {
				g.view = append(g.view, e)
			}
		}
	}
	g.target, g.scroll, g.hover = 0, 0, -1
	g.rev++
}

func (g *Game) setTarget(v float64) {
	g.target = clamp(v, 0, math.Max(0, float64(len(g.view)-1)))
	g.snapPending = false
}

func (g *Game) move(d int) { g.setTarget(math.Round(g.target) + float64(d)) }

// ---------- actions ----------

func (g *Game) openEntry(e *entry) {
	if e == nil {
		return
	}
	if (e.Dir || e.Arc) && g.flat {
		g.toast("Unflatten to open folders")
		return
	}
	if e.Dir || e.Arc { // folders and archive files (browsed like folders) are entered
		g.navigate(e.Path, "", false)
		return
	}
	cp := *e
	if isScriptEntry(&cp) { // Open asks before running a script (scripts.go); Shift+Open asks only "Run it?"
		g.openScript(&cp, ebiten.IsKeyPressed(ebiten.KeyShift))
		return
	}
	if !g.opt.allowExec && isProgramEntry(&cp) {
		g.modal = &modalState{title: "Not opened", ok: "Show in folder",
			body: "“" + cp.Name + "” is a program, so it is not started from here.\n\nShow it in its folder instead?",
			fn:   func() { g.reveal(&cp) }}
		return
	}
	if err := openPath(cp.Path, false, g.opt.allowExec); err != nil {
		if err == errBlocked {
			g.modal = &modalState{title: "Not opened", ok: "Show in folder",
				body: "“" + cp.Name + "” is a file type that can run code, so it is not opened from here.\n\nShow it in its folder instead?",
				fn:   func() { g.reveal(&cp) }}
			return
		}
		g.toast(err.Error())
	}
}

func (g *Game) reveal(e *entry) {
	if e == nil {
		return
	}
	if err := openPath(e.Path, true, g.opt.allowExec); err != nil {
		g.toast(err.Error())
	}
}

func (g *Game) setMode(m string) { g.mode, g.rev = m, g.rev+1 }

// refresh (F5) lists the open folder again and re-counts every folder below it from the disk, keeping the place.
func (g *Game) refresh() {
	if g.list == nil {
		return
	}
	g.ix.forgetUnder(g.list.Path)
	focus := ""
	if e := g.cur(); e != nil {
		focus = e.Path
	}
	g.navigateOpt(g.list.Path, focus, true, g.flat)
}

func (g *Game) toggleHidden() {
	g.showHidden = !g.showHidden
	if g.list != nil {
		focus := ""
		if e := g.cur(); e != nil {
			focus = e.Path
		}
		g.navigateOpt(g.list.Path, focus, true, g.flat)
	}
}

// ---------- state ----------

func (g *Game) persist() {
	if time.Since(g.lastSave) < 500*time.Millisecond {
		return
	}
	g.lastSave = time.Now()
	if !ebiten.IsWindowMinimized() {
		x, y := ebiten.WindowPosition()
		w, h := ebiten.WindowSize()
		if g.outW > 0 && g.outH > 0 { // what the window really is, not what was asked for
			w, h = g.outW, g.outH
		}
		ws := winState{X: x, Y: y, W: w, H: h, Max: ebiten.IsWindowMaximized()}
		if ws.valid() {
			g.st.setWindow(ws)
		}
	}
	if g.list != nil && g.list.Path != "" {
		f := ""
		if e := g.cur(); e != nil {
			f = e.Path
		}
		g.st.setLast(g.list.Path, f)
	}
}

// ---------- update ----------

func (g *Game) Update() error {
	g.frame++
	if ebiten.IsWindowBeingClosed() || g.quit {
		g.aud.close()
		g.persist2()
		g.stopStats()
		return ebiten.Termination
	}
	g.pollTheme(time.Now())
	if g.maximize && g.frame == 2 {
		ebiten.MaximizeWindow()
		g.maximize = false
	}
	now := time.Now()
	dt := math.Min(0.1, now.Sub(g.last).Seconds())
	g.last = now
	g.sc = ebiten.DeviceScaleFactor() * g.uiScale()
	cx, cy := ebiten.CursorPosition()
	// CursorPosition is already in the same (scaled) units that Layout returns, so it must not be scaled again
	moved := float64(cx) != g.mx || float64(cy) != g.my
	g.mx, g.my = float64(cx), float64(cy)
	if moved || inputActive() {
		g.lastBusy = now
	}
	dbg.update(g)
	g.focusOnUse(now)
	g.syncWindowSize()
	g.drain()
	g.input(now)
	g.audSync(now)
	g.pvSync(now)
	busy := g.animate(dt, now) || g.aud.playing() || g.pvAnimate(dt)
	g.persist()
	g.throttle(busy, now)
	g.drawNow = !g.skipDraws() || now.Sub(g.lastBusy) <= 600*time.Millisecond || now.Sub(g.lastDraw) >= time.Second ||
		g.np != nil || g.filterFocus // a text box: its cursor blinks
	return nil
}

// skipDraws: on Linux the window stays on steady vsync (throttle explains why), so while nothing moves Draw repeats
// the last picture instead of painting the helix again, which keeps an idle window cheap. Input and anything busy
// (see throttle) paint again for 600 ms, and one picture a second is painted anyway, in case something changed on
// its own.
func (g *Game) skipDraws() bool {
	return runtime.GOOS == "linux" && !g.opt.savePower && g.opt.shot == ""
}

// inputActive reports any key, mouse button, wheel or typed character this frame.
func inputActive() bool {
	if wx, wy := ebiten.Wheel(); wx != 0 || wy != 0 {
		return true
	}
	if len(inpututil.AppendPressedKeys(nil)) > 0 || len(ebiten.AppendInputChars(nil)) > 0 {
		return true
	}
	for _, b := range []ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight, ebiten.MouseButtonMiddle} {
		if ebiten.IsMouseButtonPressed(b) {
			return true
		}
	}
	return false
}

func (g *Game) persist2() {
	g.lastSave = time.Time{}
	g.persist()
}

// throttle switches between smooth 60 fps while something moves and "render only when needed" while
// idle (input, window events and ScheduleFrame wake it), so an idle window uses almost no CPU or GPU.
func (g *Game) throttle(busy bool, now time.Time) {
	if busy || g.working() || g.opt.shot != "" {
		g.lastBusy = now
	}
	idle := now.Sub(g.lastBusy) > 600*time.Millisecond
	if runtime.GOOS == "linux" && !g.opt.savePower {
		return // changing the swap mode on XWayland/KWin can flash the window; stay on steady vsync
	}
	if idle == g.idle {
		return
	}
	g.idle = idle
	if idle {
		ebiten.SetFPSMode(ebiten.FPSModeVsyncOffMinimum)
	} else {
		ebiten.SetFPSMode(ebiten.FPSModeVsyncOn)
	}
}

func (g *Game) animate(dt float64, now time.Time) bool {
	busy := g.dragging
	if g.filterAnimate(dt) {
		busy = true
	}
	if g.working() {
		if g.workSince.IsZero() {
			g.workSince = now
		}
		if g.spinVisible(now) {
			g.spinT += dt
			busy = true
		}
	} else {
		g.workSince = time.Time{}
	}
	if g.snapPending && now.Sub(g.lastWheel) > 160*time.Millisecond {
		g.target = math.Round(g.target)
		g.snapPending = false
	}
	if !g.dragging {
		d := g.target - g.scroll
		if g.reduced() {
			g.scroll = g.target
		} else if math.Abs(d) > 0.0005 {
			g.scroll += d * (1 - math.Exp(-dt*14))
			busy = true
		} else {
			g.scroll = g.target
		}
	}
	if g.entering {
		p := clamp(now.Sub(g.enterT0).Seconds()/0.45, 0, 1)
		e := 1 - math.Pow(1-p, 3)
		g.fade, g.spin = e, (1-e)*-2.4
		if p >= 1 {
			g.entering, g.fade, g.spin = false, 1, 0
		} else {
			busy = true
		}
	}
	if g.opsAnimate(dt, now) {
		busy = true
	}
	if g.snapPending || g.toastUntil.After(now) || g.filterFocus || g.np != nil || g.set != nil || g.cm != nil || g.pasting != nil || g.scanFlat || g.about.auto || g.colourInfo || g.presetsOpen {
		busy = true
	}
	return busy
}

func rep(k ebiten.Key) bool {
	d := inpututil.KeyPressDuration(k)
	return d == 1 || (d > 24 && d%3 == 0)
}

func (g *Game) clickRegion(mx, my float64) bool {
	for i := len(g.regions) - 1; i >= 0; i-- {
		r := g.regions[i]
		if mx >= r.x && mx <= r.x+r.w && my >= r.y && my <= r.y+r.h {
			r.fn()
			return true
		}
	}
	return false
}

func (g *Game) hit(mx, my float64) int {
	best, bz := -1, math.Inf(-1)
	for _, b := range g.boxes {
		if mx >= b.x0 && mx <= b.x1 && my >= b.y0 && my <= b.y1 && b.z > bz {
			best, bz = b.i, b.z
		}
	}
	return best
}

func (g *Game) panelRect() (x, y, w, h float64, ok bool) {
	if float64(g.W)/g.sc < 900 {
		return 0, 0, 0, 0, false
	}
	return float64(g.W) - (300+12)*g.sc, 68 * g.sc, 300 * g.sc, float64(g.H) - 68*g.sc - 34*g.sc, true
}

func (g *Game) input(now time.Time) {
	if g.np != nil && g.set != nil { // a box opened from Settings ("Also show as text")
		g.npInput()
		return
	}
	if g.set != nil {
		g.setInput()
		return
	}
	if g.aboutInput(now) {
		return
	}
	if g.colourInfoInput() || g.filterPresetsInput() {
		return
	}
	if g.cm != nil {
		g.ctxInput()
		return
	}
	if g.np != nil {
		g.npInput()
		return
	}
	if g.modal != nil {
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			g.clickRegion(g.mx, g.my)
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			g.modal = nil
		} else if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
			m := g.modal
			g.modal = nil
			if !m.danger { // Enter on a delete question means Cancel
				m.fn()
			}
		}
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyComma) && !g.filterFocus { // , or Ctrl+, opens Settings
		g.openSettings()
		g.set.kb = true // opened from the keyboard: show where the focus is
		return
	}
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if shift != g.shiftHeld {
		g.shiftHeld = shift
		ebiten.ScheduleFrame()
	}

	// mouse
	px, py, pw, ph, havePanel := g.panelRect()
	overPanel := havePanel && g.mx >= px && g.mx <= px+pw && g.my >= py && g.my <= py+ph
	overDrawer := g.overDrawer(g.mx, g.my)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.pressed, g.moved = true, false
		g.pressX, g.pressY, g.lastY = g.mx, g.my, g.my
		g.onCanvas = !overPanel && !overDrawer && g.my > 56*g.sc
	}
	if g.pressed && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if !g.moved && math.Hypot(g.mx-g.pressX, g.my-g.pressY) >= 4*g.sc {
			g.moved, g.lastY = true, g.my
			g.dragging = g.onCanvas
			g.snapPending = false
		}
		if g.moved && g.onCanvas {
			dy := g.my - g.lastY
			g.lastY = g.my
			g.scroll = clamp(g.scroll-dy/g.geom().pitch, 0, math.Max(0, float64(len(g.view)-1)))
			g.target = g.scroll
		}
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) && g.pressed {
		g.pressed, g.dragging = false, false
		if g.moved {
			g.setTarget(math.Round(g.target))
		} else {
			g.filterFocus = false
			if !g.clickRegion(g.mx, g.my) && !overDrawer {
				if i := g.hit(g.mx, g.my); i >= 0 {
					switch {
					case ctrl:
						g.toggleAt(i) // pick and choose
					case shift:
						g.addAt(i) // add to the Select list; does not open
					case i == g.sel():
						g.openEntry(&g.view[i]) // a click on the item at the front opens it
					default:
						g.setTarget(float64(i)) // any other item comes to the front first
					}
				}
			}
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		done := false
		for i := len(g.rights) - 1; i >= 0 && !done; i-- {
			if r := g.rights[i]; g.mx >= r.x && g.mx <= r.x+r.w && g.my >= r.y && g.my <= r.y+r.h {
				r.fn()
				done = true
			}
		}
		if done {
		} else if !overPanel && !overDrawer {
			i := g.hit(g.mx, g.my)
			if g.prefs.MenuToFront {
				if i >= 0 && i != g.sel() {
					g.setTarget(float64(i)) // the 1.0 way: the menu is about the front item
				}
				g.openCtx(g.mx, g.my, false)
			} else {
				g.openCtxAt(i, g.mx, g.my) // right there, about the item under the pointer
			}
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButton3) {
		g.up()
	}
	if !g.dragging {
		if i := g.hit(g.mx, g.my); i != g.hover && !g.pressed {
			g.hover = i
		}
	}
	if _, wy := ebiten.Wheel(); wy != 0 {
		// The drawer and the panel take the wheel only when they have something to scroll (a long document, a tall
		// panel); over a picture or a short page the wheel turns the helix, as it does everywhere else.
		panelMax := math.Max(0, g.panelH-g.panelViewH(ph))
		if overDrawer && g.pv.maxScr > 0 {
			g.pv.scroll = clamp(g.pv.scroll-wy*48*g.sc, 0, g.pv.maxScr)
		} else if overPanel && !overDrawer && panelMax > 0 {
			g.panelScroll = clamp(g.panelScroll-wy*40*g.sc, 0, panelMax)
		} else {
			from := g.sel()
			g.target = clamp(g.target-clamp(wy*1.25*g.wheel.gain(wy*100, now), -4, 4), 0, math.Max(0, float64(len(g.view)-1)))
			g.lastWheel, g.snapPending = now, true
			if ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta) {
				g.pickSpan(from, g.sel()) // Ctrl + scroll: every item the helix passes over joins the Select list
			}
		}
	}

	// keyboard
	chars := ebiten.AppendInputChars(nil)
	if g.filterFocus {
		changed := false
		for _, r := range chars {
			if r >= 32 && r != 127 {
				g.filter += string(r)
				changed = true
			}
		}
		if rep(ebiten.KeyBackspace) && g.filter != "" {
			rs := []rune(g.filter)
			g.filter = string(rs[:len(rs)-1])
			changed = true
		}
		if changed {
			g.setFilter(g.filter)
		}
		switch {
		case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
			g.closeFilter()
		case inpututil.IsKeyJustPressed(ebiten.KeyEnter):
			g.filterFocus = false
			if g.filter == "" {
				g.filterPin = false
			}
			g.openEntry(g.cur())
		case rep(ebiten.KeyArrowDown):
			g.move(1)
		case rep(ebiten.KeyArrowUp):
			g.move(-1)
		}
		return
	}
	if ctrl {
		g.opsKeys(ctrl, shift)
		return
	}
	if alt {
		if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) { // Alt+Left or Alt+Up: up a folder
			g.up()
		}
		return
	}
	n := len(g.view)
	if shift {
		d := 0
		switch {
		case rep(ebiten.KeyArrowDown):
			d = 1
		case rep(ebiten.KeyArrowUp):
			d = -1
		case rep(ebiten.KeyPageDown):
			d = 10
		case rep(ebiten.KeyPageUp):
			d = -10
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowRight): // music: next track (a playlist, or several songs selected)
			g.audNext()
			return
		case inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft): // music: back to the start, or the track before
			g.audBack()
			return
		}
		if d != 0 || inpututil.IsKeyJustPressed(ebiten.KeyHome) || inpututil.IsKeyJustPressed(ebiten.KeyEnd) {
			from := g.sel()
			switch {
			case d != 0:
				g.move(d)
			case inpututil.IsKeyJustPressed(ebiten.KeyHome):
				g.setTarget(0)
			default:
				g.setTarget(float64(n - 1))
			}
			g.pickSpan(from, g.sel())
			return
		}
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyContextMenu), inpututil.IsKeyJustPressed(ebiten.KeyF10) && shift: // the keyboard's right-click
		g.openCtx(float64(g.W)*0.4, float64(g.H)*0.45, true)
	case inpututil.IsKeyJustPressed(ebiten.KeyF2):
		g.startRename()
	case inpututil.IsKeyJustPressed(ebiten.KeyF5):
		g.refresh()
	case inpututil.IsKeyJustPressed(ebiten.KeyDelete):
		g.deleteSel()
	case inpututil.IsKeyJustPressed(ebiten.KeyF10):
		g.startNewFolder()
	case inpututil.IsKeyJustPressed(ebiten.KeyF1):
		g.toggleHelp()
	case inpututil.IsKeyJustPressed(ebiten.KeyF9): // show or hide the File actions slide-out
		g.opsPin = !g.opsPin
		ebiten.ScheduleFrame()
	case inpututil.IsKeyJustPressed(ebiten.KeyNumpadAdd): // keypad + selects, keypad - unselects: the Select button, one way each
		if i := g.sel(); i >= 0 && i < len(g.view) {
			g.pick(&g.view[i])
			g.anchor = g.view[i].Path
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyNumpadSubtract):
		if i := g.sel(); i >= 0 && i < len(g.view) {
			g.unpick(g.view[i].Path)
			g.anchor = g.view[i].Path
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyInsert): // select and move on, like a file manager
		g.toggleAt(g.sel())
		g.move(1)
	case rep(ebiten.KeyArrowDown), rep(ebiten.KeyJ):
		g.move(1)
	case rep(ebiten.KeyArrowUp), rep(ebiten.KeyK):
		g.move(-1)
	case rep(ebiten.KeyPageDown):
		g.move(10)
	case rep(ebiten.KeyPageUp):
		g.move(-10)
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		g.setTarget(0)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		g.setTarget(float64(n - 1))
	case inpututil.IsKeyJustPressed(ebiten.KeySpace) && shift: // music: the song in front, or the one playing or paused
		g.audToggleSelected()
	case inpututil.IsKeyJustPressed(ebiten.KeySpace): // select or unselect the front item, whatever it is
		if i := g.sel(); i >= 0 && i < len(g.view) {
			g.toggleAt(i)
			g.anchor = g.view[i].Path
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter):
		g.openEntry(g.cur()) // acts on the target item, not the one still animating
	case inpututil.IsKeyJustPressed(ebiten.KeyBackspace):
		g.up()
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		if g.help {
			g.toggleHelp()
		} else if g.scanVisible() {
			g.cancelScan()
		} else if g.pasting != nil {
			g.pasting()
		} else if g.clearPicked() {
		} else if g.pv.open {
			g.pvClose(true)
		} else if g.filter != "" || g.filterPin {
			g.closeFilter()
		}
	case inpututil.IsKeyJustPressed(ebiten.KeyP) && g.pvTabVisible():
		g.pvToggle()
	case inpututil.IsKeyJustPressed(ebiten.KeyF11): // full screen and back, as in most programs
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	for _, r := range chars {
		switch {
		case r == '/':
			g.filterFocus, g.filterPin = true, true
		case r == '~':
			g.home()
		case r == 'j' || r == 'k' || r == ' ' || !unicode.IsPrint(r) || ((r == 'p' || r == 'P') && g.pvTabVisible()):
		default:
			g.typeAhead(r)
		}
	}
}

func (g *Game) typeAhead(r rune) {
	n := len(g.view)
	if n == 0 {
		return
	}
	ch := strings.ToLower(string(r))
	cur := g.sel()
	for o := 1; o <= n; o++ {
		i := (cur + o) % n
		if strings.HasPrefix(strings.ToLower(g.view[i].Name), ch) {
			g.setTarget(float64(i))
			return
		}
	}
}

func (g *Game) pitch() float64 {
	return clamp((float64(g.H)-56*g.sc)/g.sc/17, 22, 42) * g.sc
}

func baseName(p string) string {
	if isRemote(p) {
		return remoteName(p)
	}
	return filepath.Base(p)
}

// dirOf is the folder an item is in, for paths on this computer and on a server alike.
func dirOf(p string) string {
	if isRemote(p) {
		return remoteParent(p)
	}
	return filepath.Dir(p)
}
