package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// TestThemeStops checks the native gradient against the browser build's themeStops (values from app.js run in Node),
// so both builds give the same colours, and that no stop is lighter than today's blue one.
func TestThemeStops(t *testing.T) {
	cases := []struct {
		accent color.NRGBA
		want   [3]color.NRGBA
	}{
		{color.NRGBA{61, 174, 233, 255}, [3]color.NRGBA{{10, 62, 90, 255}, {6, 40, 57, 255}, {3, 15, 22, 255}}},    // KDE Breeze blue
		{color.NRGBA{233, 84, 32, 255}, [3]color.NRGBA{{104, 35, 12, 255}, {69, 23, 7, 255}, {26, 9, 3, 255}}},     // orange
		{color.NRGBA{58, 148, 74, 255}, [3]color.NRGBA{{26, 66, 33, 255}, {16, 42, 21, 255}, {6, 16, 8, 255}}},     // GNOME green
		{color.NRGBA{230, 45, 66, 255}, [3]color.NRGBA{{114, 14, 25, 255}, {75, 9, 16, 255}, {31, 4, 7, 255}}},     // GNOME red
		{color.NRGBA{128, 128, 128, 255}, [3]color.NRGBA{{58, 58, 58, 255}, {37, 37, 37, 255}, {14, 14, 14, 255}}}, // grey: neutral, not red
		{color.NRGBA{142, 142, 147, 255}, [3]color.NRGBA{{58, 58, 58, 255}, {37, 37, 37, 255}, {14, 14, 14, 255}}}, // macOS graphite
		{color.NRGBA{255, 204, 0, 255}, [3]color.NRGBA{{69, 57, 8, 255}, {44, 36, 4, 255}, {17, 14, 2, 255}}},      // yellow
		{color.NRGBA{53, 132, 228, 255}, [3]color.NRGBA{{15, 58, 111, 255}, {9, 37, 70, 255}, {4, 15, 29, 255}}},   // GNOME blue
	}
	for _, c := range cases {
		got := themeStops(c.accent)
		if got != c.want {
			t.Errorf("%v: got %v, want %v", c.accent, got, c.want)
		}
		for i := range got {
			if relLum(got[i]) > relLum(bgStops[i])+1e-9 {
				t.Errorf("%v: stop %d is lighter than today's blue", c.accent, i)
			}
		}
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]color.NRGBA{"61,174,233": {61, 174, 233, 255}, " 1, 2 ,3,255": {1, 2, 3, 255}, "#3584e4": {0x35, 0x84, 0xe4, 255}} {
		if got, ok := parseColor(in); !ok || got != want {
			t.Errorf("%q: %v %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "1,2", "1,2,300", "#12345", "#zzzzzz", "a,b,c"} {
		if _, ok := parseColor(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestKDEAccent(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	if _, ok := kdeAccent(); ok {
		t.Fatal("no file: nothing")
	}
	cfg := "[Colors:Selection]\nAccentColor=1,1,1\n\n[General]\nColorScheme=BreezeDark\nAccentColor=233,84,32\n"
	if err := os.WriteFile(filepath.Join(d, "kdeglobals"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, ok := kdeAccent(); !ok || c != (color.NRGBA{233, 84, 32, 255}) {
		t.Fatalf("got %v %v (the [General] value, not another section's)", c, ok)
	}
}

// TestBgWanted: off, High contrast, or no accent found all mean today's blue.
func TestBgWanted(t *testing.T) {
	g := &Game{}
	g.theme = themeState{accent: color.NRGBA{233, 84, 32, 255}, ok: true}
	if g.bgWanted() != bgStops {
		t.Fatal("switch off must be blue")
	}
	g.prefs.ThemeMatch = true
	if g.bgWanted() == bgStops {
		t.Fatal("switch on with an accent must follow it")
	}
	g.prefs.HighContrast = true
	if g.bgWanted() != bgStops {
		t.Fatal("High contrast must be blue")
	}
	g.prefs.HighContrast, g.theme.ok = false, false
	if g.bgWanted() != bgStops {
		t.Fatal("no accent must be blue")
	}
}
