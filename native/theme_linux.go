//go:build linux || freebsd || openbsd || netbsd

package main

import (
	"context"
	"image/color"
	"os/exec"
	"strings"
	"time"
)

// systemAccent is KDE's accent colour, else GNOME's.
func systemAccent() (color.NRGBA, bool) {
	if c, ok := kdeAccent(); ok {
		return c, true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "accent-color").Output()
	if err != nil {
		return color.NRGBA{}, false
	}
	name := strings.Trim(strings.TrimSpace(string(out)), "'\"")
	if h, ok := gnomeAccents[name]; ok {
		return hex(h), true
	}
	return color.NRGBA{}, false
}
