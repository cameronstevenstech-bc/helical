package main

// Match my desktop theme (Settings): the soft gradient behind the helix takes the hue of the system accent colour and
// follows it when it changes. Buttons, focus rings, selection and the helix stay blue. The three stops are never
// lighter than today's blue ones, so every text colour keeps at least the contrast it has now. The colour maths is
// the browser build's (app.js themeStops), so both builds give the same result.
//
// Where the accent colour comes from:
//   - Linux, KDE Plasma: AccentColor=r,g,b in [General] of ~/.config/kdeglobals
//   - Linux, GNOME 47 and later: gsettings org.gnome.desktop.interface accent-color (a name: blue, teal, …)
//   - Windows: HKCU\Software\Microsoft\Windows\DWM AccentColor
//   - macOS: defaults read -g AppleAccentColor
// It is read again every few seconds while the switch is on (a file read, or one small command).

import (
	"bufio"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

var bgStops = [3]color.NRGBA{hex("#0d3a73"), hex("#07254d"), hex("#040f1f")}

func relLum(c color.NRGBA) float64 {
	f := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}

func toHSL(c color.NRGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	d := mx - mn
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return math.Mod(h*60+360, 360), s, l
}

func fromHSL(h, s, l float64) color.NRGBA {
	k := func(n float64) float64 { return math.Mod(n+h/30, 12) }
	a := s * math.Min(l, 1-l)
	f := func(n float64) uint8 {
		v := l - a*math.Max(-1, math.Min(k(n)-3, math.Min(9-k(n), 1)))
		return uint8(math.Round(v * 255))
	}
	return color.NRGBA{f(0), f(8), f(4), 255}
}

// themeStops turns an accent colour into the three gradient colours, as the browser build does.
func themeStops(accent color.NRGBA) [3]color.NRGBA {
	h, sa, _ := toHSL(accent)
	var out [3]color.NRGBA
	for i, base := range bgStops {
		_, bs, bl := toHSL(base)
		limit := relLum(base)
		s := math.Min(math.Max(sa, 0.25), bs)
		if sa < 0.08 { // a grey accent (no hue) gives a neutral grey, not a red
			s = 0
		}
		l := bl
		c := fromHSL(h, s, l)
		for relLum(c) > limit && l > 0.01 {
			l -= 0.005
			c = fromHSL(h, s, l)
		}
		out[i] = c
	}
	return out
}

// gnomeAccents are GNOME's accent colours by name (libadwaita 1.6).
var gnomeAccents = map[string]string{"blue": "#3584e4", "teal": "#2190a4", "green": "#3a944a", "yellow": "#c88800",
	"orange": "#ed5b00", "red": "#e62d42", "pink": "#d56199", "purple": "#9141ac", "slate": "#6f8396"}

// kdeAccent reads AccentColor from KDE's kdeglobals ([General], "r,g,b" or "#rrggbb").
func kdeAccent() (color.NRGBA, bool) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return color.NRGBA{}, false
		}
		dir = filepath.Join(h, ".config")
	}
	f, err := os.Open(filepath.Join(dir, "kdeglobals"))
	if err != nil {
		return color.NRGBA{}, false
	}
	defer f.Close()
	sec := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			sec = line
			continue
		}
		if sec != "[General]" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "AccentColor" {
			continue
		}
		return parseColor(strings.TrimSpace(v))
	}
	return color.NRGBA{}, false
}

// parseColor reads "r,g,b", "r,g,b,a" or "#rrggbb".
func parseColor(v string) (color.NRGBA, bool) {
	if strings.HasPrefix(v, "#") && len(v) == 7 {
		if _, err := strconv.ParseUint(v[1:], 16, 32); err == nil {
			return hex(v), true
		}
		return color.NRGBA{}, false
	}
	parts := strings.Split(v, ",")
	if len(parts) < 3 {
		return color.NRGBA{}, false
	}
	var c [3]uint8
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil || n < 0 || n > 255 {
			return color.NRGBA{}, false
		}
		c[i] = uint8(n)
	}
	return color.NRGBA{c[0], c[1], c[2], 255}, true
}

// themeState is what the background currently uses.
type themeState struct {
	accent   color.NRGBA
	ok       bool      // an accent colour was found
	checked  time.Time // when it was last read
	checking bool
}

// bgWanted are the gradient colours to draw now: the theme's when the switch is on and an accent colour was found,
// else today's blue. High contrast always uses today's blue.
func (g *Game) bgWanted() [3]color.NRGBA {
	if g.prefs.ThemeMatch && !g.prefs.HighContrast && g.theme.ok {
		return themeStops(g.theme.accent)
	}
	return bgStops
}

// pollTheme reads the accent colour again every few seconds while the switch is on (in the background).
func (g *Game) pollTheme(now time.Time) {
	if !g.prefs.ThemeMatch || g.theme.checking || now.Sub(g.theme.checked) < 3*time.Second {
		return
	}
	g.theme.checking, g.theme.checked = true, now
	go func() {
		c, ok := systemAccent()
		g.onUI(func() {
			g.theme.checking = false
			if ok != g.theme.ok || c != g.theme.accent {
				g.theme.accent, g.theme.ok = c, ok
				g.bg = nil // redraw the background with the new colours
				ebiten.ScheduleFrame()
			}
		})
	}()
}
