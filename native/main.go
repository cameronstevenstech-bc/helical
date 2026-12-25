// Helical Browser Desktop (native): the helix file browser drawn in its own window, with no web
// browser involved. See the README in the parent folder for the browser-window build.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
)

const appName = "Helical Browser Desktop"

// version is overridden with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var (
		startPath  = flag.String("path", "", "start folder (default: where you left off, else the home directory)")
		maxEnt     = flag.Int("max", 20000, "maximum entries per listing")
		allowExec  = flag.Bool("allow-exec", false, "allow opening executable/script file types")
		showVer    = flag.Bool("version", false, "print version and exit")
		noSplash   = flag.Bool("no-splash", false, "do not show the welcome card at the first start of the day")
		forceSplsh = flag.Bool("splash", false, "(testing) show the welcome card now, whatever the day")
		showAbout  = flag.Bool("about", false, "(testing) start with the About card open")
		showSet    = flag.Bool("settings", false, "(testing) start with the Settings dialog open")
		mode       = flag.String("mode", "type", "initial colour mode: type, size or age")
		shot       = flag.String("shot", "", "(testing) save a screenshot to this PNG file and exit")
		shotFrames = flag.Int("shot-frames", 45, "(testing) frames to wait before the screenshot")
		prevOpen   = flag.Bool("preview", false, "(testing) start with the document preview open")
		prevText   = flag.Bool("preview-text", false, "(testing) start the preview in Text mode")
		instDesk   = flag.Bool("install-desktop", false, "Linux: add the app-menu launcher and taskbar icon for this user, then exit")
		uninstDesk = flag.Bool("uninstall-desktop", false, "Linux: remove the launcher and icon, then exit")
		noLauncher = flag.Bool("no-launcher", false, "Linux: do not add or refresh the app-menu launcher and icon at start")
		debugFile  = flag.String("debug", "", "write a log of the screens, the window and the mouse to this file (for bug reports)")
		savePower  = flag.Bool("save-power", false, "Linux: drop to render-on-demand when idle (uses less power, but can flicker on some Wayland setups)")
	)
	flag.Parse()
	if *instDesk || *uninstDesk {
		os.Exit(runDesktopInstall(*uninstDesk, false))
	}
	if *showVer {
		fmt.Printf("%s %s (%s/%s)\n", appName, version, runtime.GOOS, runtime.GOARCH)
		return
	}
	if *mode != "type" && *mode != "size" && *mode != "age" {
		*mode = "type"
	}
	pathGiven := false
	flag.Visit(func(f *flag.Flag) { pathGiven = pathGiven || f.Name == "path" })

	if runtime.GOOS == "linux" && !*noLauncher && *shot == "" {
		runDesktopInstall(false, true) // quiet; keeps the taskbar icon working with no extra step
	}
	if *debugFile != "" {
		if err := openDebugLog(*debugFile); err != nil {
			fmt.Fprintln(os.Stderr, "debug log:", err)
		} else {
			fmt.Fprintln(os.Stderr, "debug log:", *debugFile)
		}
	}
	st := loadState()
	if *shot != "" {
		st = &stateStore{} // screenshots never read or write the saved state
	}
	saved := st.snapshot()
	start, focus := *startPath, ""
	if start == "" {
		if home, err := os.UserHomeDir(); err == nil {
			start = home
		}
		if !pathGiven && saved.Path != "" {
			if fi, err := os.Stat(saved.Path); err == nil && fi.IsDir() || isVirtualDir(saved.Path) {
				start, focus = saved.Path, saved.Focus
			}
		}
	} else if isRemote(start) {
		// a server folder (sftp://name/path): kept as given; opening it asks for what the server needs
	} else if abs, err := filepath.Abs(start); err == nil {
		start = abs
	}

	w, h, maximize := 1280, 820, false
	if ws := saved.Window; ws != nil && ws.valid() {
		w, h, maximize = ws.W, ws.H, ws.Max
		f := fittedStart(rectI{ws.X, ws.Y, ws.W, ws.H}) // wholly on one screen, never larger (winfit.go)
		if f != (rectI{ws.X, ws.Y, ws.W, ws.H}) {
			dbg.printf("saved window fitted to the screen: at %d,%d size %dx%d", f.X, f.Y, f.W, f.H)
		}
		w, h = f.W, f.H
		ebiten.SetWindowPosition(f.X, f.Y)
	}
	if p, err := statePath(); err == nil {
		dbg.printf("settings file %s", p)
	}
	if ws := saved.Window; ws != nil {
		dbg.printf("saved window: at %d,%d size %dx%d maximized %v", ws.X, ws.Y, ws.W, ws.H, ws.Max)
	}
	ebiten.SetWindowTitle(appName)
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowSizeLimits(640, 420, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)
	ebiten.SetWindowIcon([]image.Image{makeIcon(64), makeIcon(256)})

	maxSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "max" {
			maxSet = true
		}
	})
	g := newGame(options{maxFixed: maxSet, max: *maxEnt, allowExec: *allowExec, mode: *mode, shot: *shot, shotFrames: *shotFrames, preview: *prevOpen, previewText: *prevText, savePower: *savePower,
		splash: !*noSplash && *shot == "", forceSplash: *forceSplsh, showAbout: *showAbout}, st, start, focus, maximize)
	if *showSet {
		g.openSettings()
	}
	ebiten.SetScreenClearedEveryFrame(false) // Draw paints the whole window, and skips painting when nothing changed
	err := ebiten.RunGameWithOptions(g, &ebiten.RunGameOptions{X11ClassName: wmClass, X11InstanceName: wmClass})
	cleanupArchiveCache() // this run's temporary copies (archives, server files) go, and server connections close
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// makeIcon draws the window icon: a blue rounded square with a trunk and three coils.
func makeIcon(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	f := float64(n)
	r := f * 0.22
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := math.Max(r-px, math.Max(px-(f-r), 0))
			dy := math.Max(r-py, math.Max(py-(f-r), 0))
			if math.Hypot(dx, dy) > r {
				continue
			}
			c := lerpCol(colNavy, colAccent, py/f)
			if math.Abs(px-f/2) < f*0.028 && py > f*0.14 && py < f*0.86 {
				c = color.NRGBA{255, 255, 255, 255}
			}
			for k := 0; k < 3; k++ {
				yc := f*(0.3+0.2*float64(k)) + math.Sin(px/f*2*math.Pi)*f*0.05
				if px > f*0.2 && px < f*0.8 && math.Abs(py-yc) < f*0.026 {
					c = color.NRGBA{255, 255, 255, 255}
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
