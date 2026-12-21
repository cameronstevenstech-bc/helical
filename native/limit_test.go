package main

import (
	"strings"
	"testing"
)

func TestLimitNotice(t *testing.T) {
	if s := limitNotice(10, false, false, 0); s != "" {
		t.Fatalf("nothing to say, got %q", s)
	}
	s := limitNotice(20000, true, true, 0)
	if !strings.HasPrefix(s, "Showing the first 20,000 files. Flatten stopped here") {
		t.Fatalf("flat truncation: %q", s)
	}
	if s := limitNotice(20000, true, false, 0); !strings.HasPrefix(s, "Showing the first 20,000 entries. This folder has more.") {
		t.Fatalf("plain truncation: %q", s)
	}
	if s := limitNotice(5, false, false, 1); s != "1 item could not be read (permissions?), so it is not listed." {
		t.Fatalf("one unreadable: %q", s)
	}
	if s := limitNotice(5, true, false, 3); !strings.Contains(s, "3 items could not be read (permissions?), so they are not listed.") || !strings.Contains(s, "Showing the first 5 entries") {
		t.Fatalf("both: %q", s)
	}
}

func TestBigMoveAsksFirst(t *testing.T) {
	dir := t.TempDir() // Paste first checks that it can write there
	mk := func(n int) *Game {
		g := &Game{list: &listResp{Path: dir}, cut: true}
		for i := 0; i < n; i++ {
			g.clip = append(g.clip, "/nope/f")
		}
		return g
	}
	g := mk(bigMove)
	g.paste()
	if g.modal == nil || g.pasting != nil {
		t.Fatalf("a move of %d items should ask first (modal=%v pasting=%v)", bigMove, g.modal != nil, g.pasting != nil)
	}
	if !strings.Contains(g.modal.title, "1,000 items") {
		t.Fatalf("modal should name the count: %q", g.modal.title)
	}
	g = mk(bigMove - 1)
	g.paste()
	if g.modal != nil || g.pasting == nil {
		t.Fatalf("a small move must not ask (modal=%v pasting=%v)", g.modal != nil, g.pasting != nil)
	}
	g.pasting() // cancel the background move so the test leaves nothing running
	// copying never asks, however many
	g = mk(bigMove * 5)
	g.cut = false
	g.paste()
	if g.modal != nil {
		t.Fatal("copy must not ask")
	}
	if g.pasting != nil {
		g.pasting()
	}
}

func TestCancelScan(t *testing.T) {
	g := &Game{navPending: true, scanFlat: true, flat: false, list: &listResp{Path: "/tmp"}}
	cancelled := false
	g.navCancel = func() { cancelled = true }
	before := g.nav
	g.cancelScan()
	if !cancelled || g.navPending || g.scanFlat || g.nav == before {
		t.Fatalf("cancelScan left state wrong: cancelled=%v pending=%v scan=%v nav %d->%d", cancelled, g.navPending, g.scanFlat, before, g.nav)
	}
}
