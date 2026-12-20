package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A folder's count follows files moved in or out without waiting for the index to expire.
func TestIndexNoticesMovedFiles(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "a"), filepath.Join(d, "b")
	os.Mkdir(a, 0o755)
	os.Mkdir(b, 0o755)
	for _, n := range []string{"1", "2", "3"} {
		os.WriteFile(filepath.Join(a, n), []byte("xx"), 0o644)
	}
	ix := newIndex()
	ix.scanStore(d)
	if got := ix.total(a).Files; got != 3 {
		t.Fatalf("a has %d files, want 3", got)
	}
	if got := ix.total(b).Files; got != 0 {
		t.Fatalf("b has %d files, want 0", got)
	}
	time.Sleep(20 * time.Millisecond) // a coarse clock could give the same modified time
	os.Rename(filepath.Join(a, "1"), filepath.Join(b, "1"))
	os.Rename(filepath.Join(a, "2"), filepath.Join(b, "2"))
	if got := ix.total(a).Files; got != 1 {
		t.Errorf("after the move a has %d files, want 1", got)
	}
	if got := ix.total(b).Files; got != 2 {
		t.Errorf("after the move b has %d files, want 2", got)
	}
}
