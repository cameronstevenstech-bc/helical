//go:build !linux

package main

import "errors"

// x11Paste is Linux only; elsewhere the system's own clipboard tools are used (pvtools.go).
func x11Paste() (string, error) { return "", errors.New("not on X11") }
