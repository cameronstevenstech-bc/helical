package main

// Open on a script (Cameron, 16 Dec 2026). Opening a script with the system's handler can run it, so Open asks:
// Show as text (the default: Enter), Run it, or Cancel. Shift+Open asks only "Run it?" (Enter there means Cancel).
// Running happens in a terminal window by default, so you see it and its output; Settings → Scripts can make it run
// quietly instead, with the output shown when it ends. Scripts on a server or inside an archive are never run.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// isScriptEntry says whether a listed file is a script: a script extension, or (no or an unknown extension) a
// file on this computer that starts with "#!".
func isScriptEntry(e *entry) bool {
	if e == nil || e.Dir || e.Arc {
		return false
	}
	if textKindOf(e.Ext) == "script" {
		return true
	}
	if _, known := docKinds[e.Ext]; known || textKindOf(e.Ext) != "" || blockedExts[e.Ext] {
		return false
	}
	return sniffEntry(e) == "script"
}

// isProgramEntry says whether a listed file on this computer is a program with no telling extension (a Linux or
// macOS binary marked executable). Open refuses it, as it refuses .exe.
func isProgramEntry(e *entry) bool {
	if e == nil || e.Dir || e.Arc || isRemote(e.Path) || runtime.GOOS == "windows" {
		return false
	}
	if _, _, ok := splitVirtual(e.Path); ok {
		return false
	}
	fi, err := os.Stat(e.Path)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0o111 == 0 {
		return false
	}
	return sniffEntry(e) == "" // not text: a binary
}

// openScript is Open on a script: the three-way question, or with Shift the run question alone.
func (g *Game) openScript(e *entry, shift bool) {
	cp := *e
	if shift {
		g.askRun(&cp)
		return
	}
	g.modal = &modalState{title: "“" + cp.Name + "” is a script", ok: "Show as text", alt: "Run it…",
		body:  "Opening a script can run it. Show it as text, or run it?\n\nShow as text is safe: it only reads the file.",
		fn:    func() { g.showAsText(&cp) },
		altFn: func() { g.askRun(&cp) }}
}

// askRun asks once more before running, and says how it will run. Enter alone means Cancel.
func (g *Game) askRun(e *entry) {
	cp := *e
	if why := runRefusal(cp.Path); why != "" {
		g.modal = &modalState{title: "Not run", ok: "Show as text", body: why, fn: func() { g.showAsText(&cp) }}
		return
	}
	how := "It opens in a terminal window, where you can see what it does."
	if g.prefs.RunQuiet {
		how = "It runs without a window; its output is shown when it ends. (Settings → Scripts can show it in a terminal instead.)"
	}
	g.modal = &modalState{title: "Run “" + cp.Name + "”?", ok: "Run", danger: true,
		body: "It runs with your permissions and can change or delete your files, like any program you start. Run it only if you know what it does.\n\n" + how,
		fn:   func() { g.runScript(&cp) }}
}

// showAsText opens the preview on the file (bringing it to the front first).
func (g *Game) showAsText(e *entry) {
	for k := range g.view {
		if g.view[k].Path == e.Path {
			g.setTarget(float64(k))
			break
		}
	}
	g.pvSetWant(true)
	g.pv.open = true
	g.pvQueue(e, time.Time{})
	ebiten.ScheduleFrame()
}

// runRefusal says why a script cannot be run from here ("" when it can).
func runRefusal(p string) string {
	if isRemote(p) {
		return "Scripts on a server are not run from Helical. Copy it to this computer first if you want to run it."
	}
	if _, _, ok := splitVirtual(p); ok {
		return "Scripts inside an archive are not run from Helical. Extract it first if you want to run it."
	}
	if _, err := scriptArgv(p); err != nil {
		return err.Error()
	}
	return ""
}

// scriptArgv is the command that runs a script: the file itself when it is executable (it has a #! line), else
// the program its #! line names, else the usual program for its extension.
func scriptArgv(p string) ([]string, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, errors.New("the file was not found")
	}
	ext := extOf(filepath.Base(p))
	sheb := shebang(p)
	if runtime.GOOS == "windows" {
		return windowsArgv(p, ext)
	}
	if fi.Mode()&0o111 != 0 && sheb != nil {
		return []string{p}, nil
	}
	if sheb != nil {
		return append(sheb, p), nil
	}
	prog := scriptExts[ext]
	switch prog {
	case "", "cmd", "cscript", "autohotkey":
		return nil, fmt.Errorf("“%s” is a Windows script, so it cannot be run on this computer.", filepath.Base(p))
	case "osascript":
		if runtime.GOOS != "darwin" {
			return nil, fmt.Errorf("“%s” is a macOS script, so it cannot be run on this computer.", filepath.Base(p))
		}
	case "pwsh":
		if !haveTool("pwsh") {
			return nil, errors.New("PowerShell (pwsh) is not installed, so this script cannot be run.")
		}
	}
	if !haveTool(prog) {
		return nil, fmt.Errorf("%s is not installed, so this script cannot be run.", prog)
	}
	if prog == "pwsh" {
		return []string{prog, "-NoProfile", "-File", p}, nil
	}
	return []string{prog, p}, nil
}

func windowsArgv(p, ext string) ([]string, error) {
	switch ext {
	case "bat", "cmd":
		return []string{"cmd", "/c", p}, nil
	case "ps1":
		ps := "powershell"
		if haveTool("pwsh") {
			ps = "pwsh"
		}
		return []string{ps, "-NoProfile", "-File", p}, nil
	case "vbs", "wsf":
		return []string{"cscript", "//nologo", p}, nil
	case "py", "pyw":
		for _, py := range []string{"py", "python", "python3"} {
			if haveTool(py) {
				return []string{py, p}, nil
			}
		}
		return nil, errors.New("Python is not installed, so this script cannot be run.")
	}
	prog := scriptExts[ext]
	if prog == "" || prog == "sh" || prog == "bash" || !haveTool(prog) {
		return nil, fmt.Errorf("Helical does not know how to run “%s” on Windows.", filepath.Base(p))
	}
	return []string{prog, p}, nil
}

// shebang is the program a script's first line names (#!/usr/bin/env python3 → [/usr/bin/env python3]), or nil.
func shebang(p string) []string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	l, _ := bufio.NewReader(f).ReadString('\n')
	if !strings.HasPrefix(l, "#!") {
		return nil
	}
	fs := strings.Fields(strings.TrimSpace(l[2:]))
	if len(fs) == 0 || !filepath.IsAbs(fs[0]) {
		return nil
	}
	return fs
}

// runScript starts the script in a terminal or quietly, as Settings say.
func (g *Game) runScript(e *entry) {
	argv, err := scriptArgv(e.Path)
	if err != nil {
		g.toast(err.Error())
		return
	}
	dir := filepath.Dir(e.Path)
	if !g.prefs.RunQuiet {
		if err := runInTerminal(dir, argv); err != nil {
			g.modal = &modalState{title: "Not run", ok: "Run quietly", body: err.Error() +
				"\n\nRun it without a window instead? Its output is shown when it ends.", danger: true,
				fn: func() { g.runQuietly(e.Name, dir, argv) }}
		}
		return
	}
	g.runQuietly(e.Name, dir, argv)
}

const runOutputMax = 64 << 10

// runQuietly runs the script without a window and shows its output when it ends.
func (g *Game) runQuietly(name, dir string, argv []string) {
	g.toast("Running " + name + "…")
	go func() {
		c := exec.CommandContext(context.Background(), argv[0], argv[1:]...)
		c.Dir = dir
		hideWindow(c)
		var out capped
		c.Stdout, c.Stderr = &out, &out
		start := time.Now()
		err := c.Run()
		took := time.Since(start).Round(100 * time.Millisecond)
		g.onUI(func() {
			status := fmt.Sprintf("Finished after %s.", took)
			var ee *exec.ExitError
			switch {
			case errors.As(err, &ee):
				status = fmt.Sprintf("Ended with exit code %d after %s.", ee.ExitCode(), took)
			case err != nil:
				status = "Could not run it: " + err.Error()
			}
			text := strings.TrimRight(out.String(), "\n")
			lines := strings.Split(text, "\n")
			if len(lines) > 18 {
				lines = append([]string{"(the last 18 lines)"}, lines[len(lines)-18:]...)
			}
			if text == "" {
				lines = []string{"(no output)"}
			}
			body := status + "\n\n" + strings.Join(lines, "\n")
			g.modal = &modalState{title: name, ok: "OK", cancel: "-", body: body, fn: func() {}}
		})
	}()
}

// capped keeps the last runOutputMax bytes written to it.
type capped struct{ b bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	c.b.Write(p)
	if c.b.Len() > runOutputMax {
		keep := c.b.Bytes()[c.b.Len()-runOutputMax:]
		c.b = *bytes.NewBuffer(append([]byte(nil), keep...))
	}
	return len(p), nil
}

func (c *capped) String() string { return c.b.String() }

// runInTerminal opens a terminal window that runs argv in dir and waits for Enter before closing.
func runInTerminal(dir string, argv []string) error {
	switch runtime.GOOS {
	case "windows":
		args := append([]string{"/c", "start", "Helical", "/D", dir, "cmd", "/k"}, argv...)
		c := exec.Command("cmd", args...)
		return c.Start()
	case "darwin":
		cmd := "cd " + shellQuote(dir) + " && " + joinQuoted(argv)
		script := `tell application "Terminal" to do script "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(cmd) + `"` +
			"\n" + `tell application "Terminal" to activate`
		return exec.Command("osascript", "-e", script).Start()
	}
	wrapped := append([]string{"sh", "-c", `cd "$1" || exit; shift; "$@"; s=$?; echo; printf 'Finished (exit code %s). Press Enter to close. ' "$s"; read _`, "helical", dir}, argv...)
	term, targs := findTerminal()
	if term == "" {
		return errors.New("No terminal program was found (Konsole, GNOME Terminal, xterm or another).")
	}
	c := exec.Command(term, append(targs, wrapped...)...)
	c.Dir = dir
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// findTerminal picks a terminal program and the arguments that come before the command to run.
func findTerminal() (string, []string) {
	if t := os.Getenv("TERMINAL"); t != "" && haveTool(t) {
		return t, []string{"-e"}
	}
	for _, t := range []struct {
		name string
		args []string
	}{
		{"konsole", []string{"-e"}}, {"gnome-terminal", []string{"--"}}, {"kgx", []string{"--"}},
		{"xfce4-terminal", []string{"-x"}}, {"mate-terminal", []string{"-x"}}, {"tilix", []string{"-e"}},
		{"kitty", nil}, {"alacritty", []string{"-e"}}, {"wezterm", []string{"start", "--"}}, {"foot", nil},
		{"x-terminal-emulator", []string{"-e"}}, {"xterm", []string{"-e"}},
	} {
		if haveTool(t.name) {
			return t.name, t.args
		}
	}
	return "", nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func joinQuoted(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = shellQuote(a)
	}
	return strings.Join(q, " ")
}
