//go:build windows

package main

import (
	"image/color"

	"golang.org/x/sys/windows/registry"
)

// systemAccent is Windows' accent colour (the DWM AccentColor value, stored as 0xAABBGGRR).
func systemAccent() (color.NRGBA, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err != nil {
		return color.NRGBA{}, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AccentColor")
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{uint8(v), uint8(v >> 8), uint8(v >> 16), 255}, true
}
