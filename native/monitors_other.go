//go:build !linux

package main

// screenRects is Linux only for now; elsewhere the window is only kept within the size of the screen it opens on.
func screenRects() []rectI { return nil }
