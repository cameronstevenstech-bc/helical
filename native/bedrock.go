package main

// Bedrock: csCairn's protection for files and folders it must never move or remove. When csCairn's `cairn` command
// is installed, Helical shows which items are bedrock (a small stone on the helix, a line in the details) and can
// make an item bedrock or release it (right-click, or Ctrl+B). csCairn stays the only thing that writes bedrock:
// Helical runs `cairn bedrock add` and `cairn bedrock release`, and reads `cairn bedrock list`.
//
// To know what is protected, Helical finds the item's csCairn drive the way csCairn does (the nearest folder above
// it with .cairn/drive.toml), takes the path relative to that drive, and applies csCairn's matching rules to the
// drive's entries and the every-drive patterns (ported from csCairn's src/bedrock.rs, with its tests).

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
)

const cairnEveryDrive = "(every drive)" // the label `cairn bedrock list` shows for patterns on every drive

// bedrock states of one item
const (
	brNone      = iota
	brDirect    // bedrock itself: an entry for exactly this path
	brInherited // protected by a folder above it or by a pattern
)

type cairnDrive struct {
	root, label string
}

type cairnState struct {
	bin     string              // the `cairn` program, or "" when csCairn is not installed
	entries map[string][]string // drive label -> its entries; cairnEveryDrive -> patterns for every drive
	loaded  bool                // entries holds a successful `cairn bedrock list`
	busy    bool                // a cairn command is running
	drives  map[string]*cairnDrive
	status  map[string]brInfo // item path -> state, for the folder on screen
	at      time.Time         // when the list was last read
	told    bool              // a csCairn error has been shown once
}

type brInfo struct {
	kind int
	by   string // the entry that protects it (for brInherited), as csCairn writes it
}

// cairnInit looks for csCairn once at start, then reads the bedrock list in the background.
func (g *Game) cairnInit() {
	g.cairn.bin = findCairn()
	g.cairn.drives = map[string]*cairnDrive{}
	g.cairn.status = map[string]brInfo{}
	if g.uiCh != nil {
		g.cairnRefresh()
	}
}

// findCairn finds csCairn's `cairn` command: on the PATH, or where csCairn's installer puts it (~/.local/bin), which
// a program started from the desktop menu may not have on its PATH until the next login.
func findCairn() string {
	if p, err := exec.LookPath("cairn"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".local", "bin", "cairn"),
		filepath.Join(home, ".cargo", "bin", "cairn"),
		"/usr/local/bin/cairn",
	} {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// cairnOn says whether bedrock is offered at all: csCairn is installed and its list could be read.
func (g *Game) cairnOn() bool { return g.cairn.bin != "" && g.cairn.loaded }

// cairnRefresh reads `cairn bedrock list` in the background. Called when a folder on a csCairn drive opens and after
// every change Helical makes.
func (g *Game) cairnRefresh() {
	if g.cairn.bin == "" || g.cairn.busy {
		return
	}
	g.cairn.busy = true
	bin := g.cairn.bin
	go func() {
		out, err := cairnRun(20*time.Second, bin, "bedrock", "list")
		g.onUI(func() {
			g.cairn.busy = false
			if err != nil {
				g.cairn.loaded = false // csCairn present but not answering (not set up yet?): say so once, then stay out of the way
				if !g.cairn.told {
					g.cairn.told = true
					g.toast("csCairn found, but it says: " + cairnErr(out, err))
				}
				return
			}
			g.cairn.entries = parseBedrockList(string(out))
			g.cairn.loaded, g.cairn.at = true, time.Now()
			g.cairn.status = map[string]brInfo{}
		})
	}()
}

// cairnFolderOpened is called when a folder's listing arrives.
func (g *Game) cairnFolderOpened(dir string) {
	if g.cairn.bin == "" {
		return
	}
	g.cairn.status = map[string]brInfo{}
	if !g.cairn.loaded || time.Since(g.cairn.at) > 5*time.Second {
		g.cairnRefresh() // changes made in csCairn or Dolphin show when a folder opens (any folder: links can lead onto a csCairn drive)
	}
}

// reListLine is one line of `cairn bedrock list`: "<label padded to 18> <entry>   (since <date>)".
var reListLine = regexp.MustCompile(`^(.*)   \(since [^)]*\)$`)

// parseBedrockList turns `cairn bedrock list` into entries by drive label. The label is padded to 18 characters and
// may contain spaces, so a line is matched against labels later, when the drive is known (see entriesFor); here each
// line is kept whole, under the key "".
func parseBedrockList(out string) map[string][]string {
	m := map[string][]string{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if mm := reListLine.FindStringSubmatch(sc.Text()); mm != nil {
			m[""] = append(m[""], mm[1])
		}
	}
	return m
}

// entriesFor picks a drive's entries (and the every-drive patterns) out of the listed lines.
func entriesFor(lines []string, label string) []string {
	var out []string
	for _, l := range lines {
		for _, lab := range []string{label, cairnEveryDrive} {
			if e, ok := entryAfterLabel(l, lab); ok {
				out = append(out, e)
			}
		}
	}
	return out
}

// entryAfterLabel returns the entry on a listed line if the line is for this label. csCairn pads the label to 18
// characters and adds one space, so the label must be followed by exactly that many spaces and then the entry.
func entryAfterLabel(line, label string) (string, bool) {
	if !strings.HasPrefix(line, label) {
		return "", false
	}
	pad := max(18-utf8.RuneCountInString(label), 0) + 1
	rest := line[len(label):]
	if len(rest) <= pad || strings.TrimLeft(rest[:pad], " ") != "" || rest[pad] == ' ' {
		return "", false
	}
	e := rest[pad:]
	if e == "(the whole drive)" {
		e = ""
	}
	return e, true
}

// cairnDriveOf finds the csCairn drive holding a folder: the nearest folder at or above it with .cairn/drive.toml.
func (g *Game) cairnDriveOf(dir string) *cairnDrive {
	if dir == "" || isRemote(dir) {
		return nil
	}
	if _, inner, ok := splitVirtual(dir); ok && inner != "" {
		return nil // inside an archive
	}
	if d, ok := g.cairn.drives[dir]; ok {
		return d
	}
	var found *cairnDrive
	if abs, err := filepath.EvalSymlinks(dir); err == nil {
		for cur := abs; ; {
			if b, err := os.ReadFile(filepath.Join(cur, ".cairn", "drive.toml")); err == nil {
				found = &cairnDrive{root: cur, label: tomlString(string(b), "label")}
				break
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	g.cairn.drives[dir] = found
	return found
}

var reTomlKey = regexp.MustCompile(`(?m)^\s*([A-Za-z_]+)\s*=\s*"((?:[^"\\]|\\.)*)"`)

// tomlString reads a simple string value from csCairn's drive.toml (written by the toml crate: key = "value").
func tomlString(doc, key string) string {
	for _, m := range reTomlKey.FindAllStringSubmatch(doc, -1) {
		if m[1] == key {
			return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\t`, "\t").Replace(m[2])
		}
	}
	return ""
}

// bedrockOf says whether an item is bedrock, and what protects it.
func (g *Game) bedrockOf(e *entry) brInfo {
	if !g.cairnOn() || e == nil {
		return brInfo{}
	}
	if b, ok := g.cairn.status[e.Path]; ok {
		return b
	}
	b := brInfo{}
	if d, rel, ok := g.cairnLocate(e.Path); ok {
		b = bedrockStatus(entriesFor(g.cairn.entries[""], d.label), rel)
	}
	g.cairn.status[e.Path] = b
	return b
}

// cairnLocate finds the csCairn drive holding an item and its path on that drive, the way csCairn's own `locate`
// does: links are followed first (a link in the home folder to a folder on /storage is on /storage's drive), then
// the nearest folder at or above the real path with .cairn/drive.toml is the drive.
func (g *Game) cairnLocate(p string) (*cairnDrive, string, bool) {
	if p == "" || isRemote(p) {
		return nil, "", false
	}
	if _, inner, ok := splitVirtual(p); ok && inner != "" {
		return nil, "", false
	}
	abs, err := filepath.EvalSymlinks(p)
	if err != nil {
		return nil, "", false
	}
	d := g.cairnDriveOf(abs)
	if d == nil {
		return nil, "", false
	}
	rel, ok := cairnRel(d, abs)
	return d, rel, ok
}

// cairnRel is an item's path relative to its csCairn drive, with forward slashes, as csCairn keeps it.
func cairnRel(d *cairnDrive, p string) (string, bool) {
	abs, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(d.root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	if rel == "." {
		rel = ""
	}
	return filepath.ToSlash(rel), true
}

// bedrockStatus applies csCairn's rules: an entry for exactly this path makes it bedrock itself; any other entry
// that matches protects it from above.
func bedrockStatus(entries []string, rel string) brInfo {
	var by string
	for _, e := range entries {
		if brNormalise(e) == rel && !brHasWild(e) {
			return brInfo{kind: brDirect}
		}
		if by == "" && brMatches(e, rel) {
			by = e
		}
	}
	if by != "" {
		return brInfo{kind: brInherited, by: by}
	}
	return brInfo{}
}

// ---------- csCairn's matching rules (src/bedrock.rs) ----------

func brHasWild(s string) bool { return strings.ContainsAny(s, "*?") }

// brGlob matches where * and ? don't cross "/", comparing letters without regard to case (ASCII), like csCairn.
func brGlob(pat, text string) bool {
	p, t := []rune(pat), []rune(text)
	var g func(p, t []rune) bool
	g = func(p, t []rune) bool {
		if len(p) == 0 {
			return len(t) == 0
		}
		switch p[0] {
		case '*':
			for i := 0; i <= len(t); i++ {
				if i > 0 && t[i-1] == '/' {
					break
				}
				if g(p[1:], t[i:]) {
					return true
				}
			}
			return false
		case '?':
			return len(t) > 0 && t[0] != '/' && g(p[1:], t[1:])
		default:
			return len(t) > 0 && asciiFold(t[0]) == asciiFold(p[0]) && g(p[1:], t[1:])
		}
	}
	return g(p, t)
}

func asciiFold(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}
	return r
}

// brNormalise: no leading "./" or "/", no trailing "/".
func brNormalise(e string) string {
	e = strings.TrimSpace(e)
	for strings.HasPrefix(e, "./") {
		e = e[2:]
	}
	return strings.Trim(e, "/")
}

// brMatches says whether an entry protects a path relative to the drive.
func brMatches(entry, rel string) bool {
	e := brNormalise(entry)
	if e == "" {
		return true // the whole drive
	}
	if !brHasWild(e) {
		return rel == e || strings.HasPrefix(rel, e+"/")
	}
	if strings.Contains(e, "/") { // also protects everything inside a matching folder
		parts := strings.Split(rel, "/")
		for n := 1; n <= len(parts); n++ {
			if brGlob(e, strings.Join(parts[:n], "/")) {
				return true
			}
		}
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if brGlob(e, part) {
			return true
		}
	}
	return false
}

// ---------- making and releasing ----------

// bedrockToggleFront makes the front item (or the Select list) bedrock, or releases it.
func (g *Game) bedrockToggleFront() {
	if !g.cairnOn() {
		if g.cairn.bin != "" {
			g.toast("csCairn isn't ready: open csCairn once to set up its database.")
		}
		return
	}
	items := g.itemsForAction()
	if len(items) == 0 {
		return
	}
	// All of them become bedrock, unless they all are already: then they are released.
	var add, release []string
	allDirect := true
	for _, e := range items {
		b := g.bedrockOf(e)
		if b.kind != brDirect {
			allDirect = false
		}
	}
	for _, e := range items {
		b := g.bedrockOf(e)
		switch {
		case allDirect:
			release = append(release, e.Path)
		case b.kind == brNone:
			if msg := bedrockRefusal(g, e); msg != "" {
				g.toast(msg)
				return
			}
			add = append(add, e.Path)
		}
	}
	if len(add) == 0 && len(release) == 0 {
		if len(items) == 1 {
			if b := g.bedrockOf(items[0]); b.kind == brInherited {
				g.toast("Already bedrock through " + brShow(b.by) + ". Change that in csCairn.")
			}
		}
		return
	}
	args := append([]string{"bedrock", "add"}, add...)
	done := "Bedrock: csCairn will never move or remove " + countName(add) + "."
	if len(release) > 0 {
		args = append([]string{"bedrock", "release"}, release...)
		done = "No longer bedrock: " + countName(release) + "."
	}
	g.cairn.busy = true
	bin := g.cairn.bin
	go func() {
		out, err := cairnRun(30*time.Second, bin, args...)
		g.onUI(func() {
			g.cairn.busy = false
			if err != nil {
				g.toast("csCairn: " + cairnErr(out, err))
			} else {
				g.toast(done)
			}
			g.cairn.status = map[string]brInfo{}
			g.cairnRefresh()
		})
	}()
}

// bedrockRefusal explains why an item can't be made bedrock from Helical, or returns "".
func bedrockRefusal(g *Game, e *entry) string {
	if isRemote(e.Path) {
		return "Bedrock is for files on your own drives, not on a server."
	}
	if _, inner, ok := splitVirtual(e.Path); ok && inner != "" {
		return "Files inside an archive can't be bedrock; make the archive bedrock instead."
	}
	if _, _, ok := g.cairnLocate(e.Path); !ok {
		return "This isn't on a drive csCairn tracks. Track the drive in csCairn first."
	}
	if strings.ContainsAny(e.Name, "*?") { // csCairn would read * and ? as a pattern
		return "This name has * or ? in it, which csCairn reads as a pattern. Make it bedrock in csCairn."
	}
	return ""
}

func countName(paths []string) string {
	if len(paths) == 1 {
		return filepath.Base(paths[0])
	}
	return fmtN(int64(len(paths))) + " items"
}

// brShow names an entry for people: the whole drive, a pattern, or a folder.
func brShow(e string) string {
	switch {
	case e == "":
		return "the whole drive"
	case brHasWild(e):
		return "the pattern " + e
	}
	return e
}

// cairnErr is the first useful line of what cairn printed when it failed.
func cairnErr(out []byte, err error) string {
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Error:"))
		if l != "" {
			return l
		}
	}
	return err.Error()
}

// cairnRun runs cairn and returns what it printed, its errors included (csCairn prints them on standard error).
func cairnRun(timeout time.Duration, bin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	var out bytes.Buffer
	lb := &limitedBuf{b: &out, max: 1 << 20}
	cmd.Stdout, cmd.Stderr = lb, lb
	err := cmd.Run()
	return out.Bytes(), err
}

// cairnLogoPNG is csCairn's logo (its own 64-pixel icon, same author and licence), shown beside bedrock items.
//
//go:embed cscairn-64.png
var cairnLogoPNG []byte

var cairnLogo *ebiten.Image

// drawBedrockMark floats csCairn's logo just off an icon's top corner, on the side away from its name (labelRight:
// the name is to the right). a is the opacity; a fainter logo means protected from a folder above or a pattern.
func drawBedrockMark(dst *ebiten.Image, x0, x1, y0, size, a float64, labelRight bool) {
	if a < 0.05 {
		return
	}
	if cairnLogo == nil {
		im, err := png.Decode(bytes.NewReader(cairnLogoPNG))
		if err != nil {
			return
		}
		cairnLogo = ebiten.NewImageFromImage(im)
	}
	x := x0 - size*0.95 // just off the left corner when the name is on the right
	if !labelRight {
		x = x1 - size*0.05
	}
	y := y0 - size*0.85
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(size/64, size/64)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleAlpha(float32(a))
	dst.DrawImage(cairnLogo, op)
}
