package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// debugLog is the -debug FILE log: what the screen, the window and the mouse look like to Helical, so a problem
// that only shows on one machine (two monitors, mixed scales, Wayland) can be read afterwards. Off unless asked for.
type debugLog struct {
	mu       sync.Mutex
	f        *os.File
	start    time.Time
	lastBeat time.Time
	lastMove time.Time
	lastX    int
	lastY    int
	focused  bool
	outW     int // what Layout was last given (window size in screen units)
	outH     int
	keys     int
	frames   int
}

var dbg *debugLog

func openDebugLog(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	dbg = &debugLog{f: f, start: time.Now(), lastX: -1, lastY: -1}
	dbg.printf("%s %s (%s/%s), started %s", appName, version, runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339))
	for _, k := range []string{"XDG_SESSION_TYPE", "XDG_CURRENT_DESKTOP", "WAYLAND_DISPLAY", "DISPLAY", "GDK_SCALE", "GDK_DPI_SCALE", "QT_SCALE_FACTOR", "QT_SCREEN_SCALE_FACTORS"} {
		dbg.printf("env %s=%q", k, os.Getenv(k))
	}
	if runtime.GOOS == "linux" {
		if out, err := exec.Command("xrdb", "-query").Output(); err == nil {
			for _, ln := range strings.Split(string(out), "\n") {
				if strings.Contains(strings.ToLower(ln), "dpi") {
					dbg.printf("xrdb %s", strings.TrimSpace(ln))
				}
			}
		} else {
			dbg.printf("xrdb: %v", err)
		}
	}
	return nil
}

func (d *debugLog) printf(format string, a ...any) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	fmt.Fprintf(d.f, "%8.3f  %s\n", time.Since(d.start).Seconds(), fmt.Sprintf(format, a...))
	d.f.Sync()
}

func (d *debugLog) layout(ow, oh int) {
	if d == nil || (ow == d.outW && oh == d.outH) {
		return
	}
	d.outW, d.outH = ow, oh
	d.printf("layout: window %dx%d screen units, scale %.3f", ow, oh, ebiten.DeviceScaleFactor())
}

// where names the part of the window a point falls in, the way input() decides it.
func (g *Game) debugWhere(x, y float64) string {
	px, py, pw, ph, havePanel := g.panelRect()
	switch {
	case x < 0 || y < 0 || x > float64(g.W) || y > float64(g.H):
		return "outside the drawing area"
	case g.overDrawer(x, y):
		return "preview drawer"
	case havePanel && x >= px && x <= px+pw && y >= py && y <= py+ph:
		return "details panel"
	case y <= 56*g.sc:
		return "top bar"
	default:
		return "helix"
	}
}

// update runs once a frame, after the pointer position has been read.
func (d *debugLog) update(g *Game) {
	if d == nil {
		return
	}
	d.frames++
	now := time.Now()
	if now.Sub(d.lastBeat) >= 5*time.Second {
		d.lastBeat = now
		wx, wy := ebiten.WindowPosition()
		ww, wh := ebiten.WindowSize()
		m := ebiten.Monitor()
		mw, mh := m.Size()
		var mons []string
		for _, mm := range ebiten.AppendMonitors(nil) {
			w, h := mm.Size()
			mons = append(mons, fmt.Sprintf("%q %dx%d scale %.3f", mm.Name(), w, h, mm.DeviceScaleFactor()))
		}
		d.printf("status: window at %d,%d size %dx%d, on monitor %q %dx%d scale %.3f; drawing area %dx%d, ui scale %.3f; frames %d, keys %d, focused %v; monitors: %s",
			wx, wy, ww, wh, m.Name(), mw, mh, m.DeviceScaleFactor(), g.W, g.H, g.sc, d.frames, d.keys, ebiten.IsFocused(), strings.Join(mons, "; "))
	}
	if f := ebiten.IsFocused(); f != d.focused {
		d.focused = f
		d.printf("focus: %v", f)
	}
	cx, cy := ebiten.CursorPosition()
	if (cx != d.lastX || cy != d.lastY) && now.Sub(d.lastMove) >= 250*time.Millisecond {
		d.lastMove, d.lastX, d.lastY = now, cx, cy
		d.printf("pointer at %d,%d (%s)", cx, cy, g.debugWhere(float64(cx), float64(cy)))
	}
	for _, b := range []struct {
		btn  ebiten.MouseButton
		name string
	}{{ebiten.MouseButtonLeft, "left"}, {ebiten.MouseButtonRight, "right"}, {ebiten.MouseButtonMiddle, "middle"}} {
		if inpututil.IsMouseButtonJustPressed(b.btn) {
			d.printf("button %s down at %d,%d (%s)", b.name, cx, cy, g.debugWhere(float64(cx), float64(cy)))
		}
		if inpututil.IsMouseButtonJustReleased(b.btn) {
			d.printf("button %s up at %d,%d", b.name, cx, cy)
		}
	}
	if wx, wy := ebiten.Wheel(); wx != 0 || wy != 0 {
		d.printf("wheel %.2f,%.2f at %d,%d (%s)", wx, wy, cx, cy, g.debugWhere(float64(cx), float64(cy)))
	}
	if ks := inpututil.AppendJustPressedKeys(nil); len(ks) > 0 {
		d.keys += len(ks)
		var names []string
		typed := 0
		for _, k := range ks {
			if n := k.String(); len(n) == 1 || strings.HasPrefix(n, "Digit") {
				typed++ // letters and digits are counted, not named, so typed text stays out of the log
			} else {
				names = append(names, n)
			}
		}
		if typed > 0 {
			names = append(names, fmt.Sprintf("(%d letter or digit keys)", typed))
		}
		d.printf("keys %s", strings.Join(names, " "))
	}
	if g.set != nil || g.cm != nil || g.np != nil || g.modal != nil || g.about.open {
		if d.frames%60 == 0 {
			d.printf("open: settings %v, menu %v, name box %v, question %v, about %v", g.set != nil, g.cm != nil, g.np != nil, g.modal != nil, g.about.open)
		}
	}
}
