package main

// The choices the Settings dialog saves. The browser build's copy stays at 1.0; RunQuiet and TextExts are native only.

import "strings"

// userPrefs is what the Settings dialog changes. Zero values mean "the default", so an old or
// missing state file needs no migration and Reset is just the zero value.
type userPrefs struct {
	ReduceMotion *bool  `json:"reduceMotion,omitempty"` // nil: follow the operating system
	HighContrast bool   `json:"highContrast,omitempty"`
	Limit        int    `json:"limit,omitempty"`       // entries per listing; 0: the default
	Scale        int    `json:"scale,omitempty"`       // interface size in percent; used by the native build only; 0: 100
	ThemeMatch   bool   `json:"themeMatch,omitempty"`  // the background gradient follows the desktop theme
	MenuToFront  bool   `json:"menuToFront,omitempty"` // native: right-click spins the item to the front first (the 1.0 way); false: the menu opens on the item where you clicked
	RunQuiet     bool   `json:"runQuiet,omitempty"`    // native: Run on a script runs it without a window (false: in a terminal)
	TextExts     string `json:"textExts,omitempty"`    // native: more extensions to preview as text ("nim, fish")
}

const defaultLimit = 20000

var limitChoices = []int{5000, 20000, 50000, 100000}
var scaleChoices = []int{100, 125, 150, 200}

func inInts(v int, set []int) bool {
	for _, x := range set {
		if x == v {
			return true
		}
	}
	return false
}

// clean drops values that are not one of the offered choices (a hand-edited or damaged file).
func (p userPrefs) clean() userPrefs {
	if p.Limit != 0 && !inInts(p.Limit, limitChoices) {
		p.Limit = 0
	}
	if p.Scale != 0 && !inInts(p.Scale, scaleChoices) {
		p.Scale = 0
	}
	p.TextExts = strings.Join(splitExts(p.TextExts), ", ")
	if p.ReduceMotion != nil {
		v := *p.ReduceMotion
		p.ReduceMotion = &v
	}
	return p
}

func (p userPrefs) equal(q userPrefs) bool {
	if (p.ReduceMotion == nil) != (q.ReduceMotion == nil) {
		return false
	}
	if p.ReduceMotion != nil && *p.ReduceMotion != *q.ReduceMotion {
		return false
	}
	return p.HighContrast == q.HighContrast && p.Limit == q.Limit && p.Scale == q.Scale && p.ThemeMatch == q.ThemeMatch && p.MenuToFront == q.MenuToFront &&
		p.RunQuiet == q.RunQuiet && p.TextExts == q.TextExts
}
