//go:build linux

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestX11Paste(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X display")
	}
	if _, err := exec.LookPath("xclip"); err != nil {
		t.Skip("xclip is needed to put something on the clipboard for this test")
	}
	cmd := exec.Command("xclip", "-selection", "clipboard", "-in")
	cmd.Stdin = strings.NewReader("  ftps.cs.brown.edu ✓\n")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	got, err := x11Paste()
	if err != nil || got != "  ftps.cs.brown.edu ✓\n" {
		t.Fatalf("%q %v", got, err)
	}
	if s, err := pasteFromClipboard(); err != nil || s != "  ftps.cs.brown.edu ✓" {
		t.Fatalf("pasteFromClipboard %q %v", s, err)
	}
}
