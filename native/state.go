package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// winState is the app window's outer bounds in CSS pixels, as the page reports them.
type winState struct {
	X   int  `json:"x"`
	Y   int  `json:"y"`
	W   int  `json:"w"`
	H   int  `json:"h"`
	Max bool `json:"max"`
}

func (w winState) valid() bool {
	return w.W >= 320 && w.W <= 16000 && w.H >= 240 && w.H <= 16000 &&
		w.X >= -16000 && w.X <= 16000 && w.Y >= -16000 && w.Y <= 16000
}

// savedState is what is remembered between runs: window placement and the last folder.
type savedState struct {
	Window   *winState `json:"window,omitempty"`
	Path     string    `json:"path,omitempty"`     // last folder
	Focus    string    `json:"focus,omitempty"`    // item that was focused in it
	Preview  bool      `json:"preview,omitempty"`  // the document preview was left open
	NoFollow bool      `json:"noFollow,omitempty"` // play-persist LED switched off
	Splash   string    `json:"splash,omitempty"`   // the day (YYYY-MM-DD) the welcome card was last shown
	Prefs    userPrefs `json:"prefs,omitempty"`    // the Settings dialog
}

// stateStore keeps savedState in a small JSON file in the user's config directory
// (Linux ~/.config, macOS ~/Library/Application Support, Windows %AppData%).
// An empty path keeps everything in memory only (used by tests).
type stateStore struct {
	mu   sync.Mutex
	path string
	cur  savedState
}

// statePath is a variable so tests can point it elsewhere.
var statePath = func() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "helical", stateFileName(version)), nil
}

func loadState() *stateStore {
	st := &stateStore{}
	p, err := statePath()
	if err != nil {
		return st
	}
	st.path = p
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, &st.cur)
	}
	if st.cur.Window != nil && !st.cur.Window.valid() {
		st.cur.Window = nil
	}
	st.cur.Prefs = st.cur.Prefs.clean()
	if st.cur.Path != "" && !filepath.IsAbs(st.cur.Path) {
		st.cur.Path, st.cur.Focus = "", ""
	}
	return st
}

func (st *stateStore) snapshot() savedState {
	st.mu.Lock()
	defer st.mu.Unlock()
	c := st.cur
	c.Prefs = c.Prefs.clean() // copies the ReduceMotion pointer too
	if c.Window != nil {
		w := *c.Window
		c.Window = &w
	}
	return c
}

// save writes the file atomically (caller holds the lock). Failures are ignored: remembering is best effort.
func (st *stateStore) save() {
	if st.path == "" {
		return
	}
	b, err := json.MarshalIndent(st.cur, "", "  ")
	if err != nil || os.MkdirAll(filepath.Dir(st.path), 0o700) != nil {
		return
	}
	tmp := st.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) != nil {
		return
	}
	if os.Rename(tmp, st.path) != nil {
		_ = os.Remove(tmp)
	}
}

// setWindow records new window bounds. While the window is maximized the bounds from before
// maximizing are kept, so un-maximizing later restores a sensible size.
func (st *stateStore) setWindow(w winState) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if w.Max && st.cur.Window != nil {
		if st.cur.Window.Max {
			return
		}
		c := *st.cur.Window
		c.Max = true
		st.cur.Window = &c
	} else {
		if st.cur.Window != nil && *st.cur.Window == w {
			return
		}
		st.cur.Window = &w
	}
	st.save()
}

func (st *stateStore) setPreview(v bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.Preview == v {
		return
	}
	st.cur.Preview = v
	st.save()
}

func (st *stateStore) setLast(path, focus string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.Path == path && st.cur.Focus == focus {
		return
	}
	st.cur.Path, st.cur.Focus = path, focus
	st.save()
}

// setSplash records the day the welcome card was shown, so it appears once a day.
func (st *stateStore) setSplash(day string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.Splash == day {
		return
	}
	st.cur.Splash = day
	st.save()
}

func (st *stateStore) setNoFollow(v bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.cur.NoFollow == v {
		return
	}
	st.cur.NoFollow = v
	st.save()
}

func (st *stateStore) setPrefs(p userPrefs) {
	st.mu.Lock()
	defer st.mu.Unlock()
	p = p.clean()
	if st.cur.Prefs.equal(p) {
		return
	}
	st.cur.Prefs = p
	st.save()
}

// stateFileName keeps test builds (versions with -dev. in them) in a settings file of their own, so trying a test
// build never changes how the installed Helical opens (window place, preview on or off, the folder last open).
func stateFileName(v string) string {
	if strings.Contains(v, "-dev.") {
		return "native-state-dev.json"
	}
	return "native-state.json"
}
