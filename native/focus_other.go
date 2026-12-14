//go:build !linux

package main

// requestFocus does nothing outside Linux: Windows and macOS give a window the keyboard when it is clicked, and
// neither lets a program take it unasked.
func requestFocus() {}
