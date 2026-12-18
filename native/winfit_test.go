package main

import "testing"

func TestFitWindow(t *testing.T) {
	// Cameron's desk: a portrait 1440x2560 screen on the left, 4K on the right
	screens := []rectI{{1440, 0, 3840, 2160}, {0, 0, 1440, 2560}}
	for _, c := range []struct{ in, want rectI }{
		{rectI{574, 467, 2083, 1038}, rectI{1456, 467, 2083, 1038}}, // his saved window: mostly on the 4K, so it goes there whole
		{rectI{100, 467, 2083, 1038}, rectI{16, 467, 1408, 1038}},   // mostly on the narrow screen: made to fit it
		{rectI{2000, 300, 1280, 820}, rectI{2000, 300, 1280, 820}},  // fits: unchanged
		{rectI{960, 325, 1280, 820}, rectI{1456, 325, 1280, 820}},   // straddling, mostly on the right: moved onto it
		{rectI{9000, 9000, 1280, 820}, rectI{2720, 670, 1280, 820}}, // on no screen: centred on the first
		{rectI{5000, 2000, 4000, 3000}, rectI{1456, 40, 3808, 2064}},
	} {
		if got := fitWindow(c.in, screens); got != c.want {
			t.Errorf("fit %+v = %+v, want %+v", c.in, got, c.want)
		}
	}
	if got := fitWindow(rectI{1, 2, 3, 4}, nil); got != (rectI{1, 2, 3, 4}) {
		t.Fatal("no screens: unchanged")
	}
}
