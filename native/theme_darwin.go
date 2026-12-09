//go:build darwin

package main

import (
	"context"
	"image/color"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// macAccents are macOS's accent colours by their AppleAccentColor number (-1 graphite … 6 pink). With no value set,
// the accent is the multicolour default, which is blue.
var macAccents = map[int]color.NRGBA{-1: {142, 142, 147, 255}, 0: {255, 59, 48, 255}, 1: {255, 149, 0, 255}, 2: {255, 204, 0, 255},
	3: {40, 205, 65, 255}, 4: {0, 122, 255, 255}, 5: {175, 82, 222, 255}, 6: {255, 45, 85, 255}}

func systemAccent() (color.NRGBA, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleAccentColor").Output()
	if err != nil {
		return macAccents[4], true // not set: the default blue
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if c, ok := macAccents[n]; err == nil && ok {
		return c, true
	}
	return color.NRGBA{}, false
}
