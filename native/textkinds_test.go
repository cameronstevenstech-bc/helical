package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTextKinds(t *testing.T) {
	for b, want := range map[string]string{
		"":                             "text",
		"hello\nworld\n":               "text",
		"#!/bin/sh\necho hi\n":         "script",
		"caf\xc3\xa9":                  "text",
		"\x7fELF\x02\x01\x01\x00\x00":  "",
		"\xff\xfeh\x00i\x00":           "text",
		"bad \xff\xfe\xfd middle text": "",
	} {
		if got := sniffBytes([]byte(b)); got != want {
			t.Errorf("sniff %q = %q, want %q", b, got, want)
		}
	}
	// a UTF-8 character cut at the end of the read is still text
	if got := sniffBytes([]byte("ok \xe2\x82")); got != "text" {
		t.Errorf("cut character: %q", got)
	}
	if textKind("sh", nil) != "script" || textKind("py", nil) != "script" || textKind("yaml", nil) != "code" ||
		textKind("xyz", nil) != "" || textKind("xyz", map[string]bool{"xyz": true}) != "code" || textKind("docx", nil) != "" {
		t.Fatal("textKind")
	}
	if got := strings.Join(splitExts(" .NIM, fish;ahk *.awk  nim bad/one ok-1 "), " "); got != "nim fish ahk awk ok-1" {
		t.Fatalf("splitExts %q", got)
	}
	if p := (userPrefs{TextExts: "Nim,  .fish"}).clean(); p.TextExts != "nim, fish" {
		t.Fatalf("clean %q", p.TextExts)
	}
	setExtraText("xyz")
	defer setExtraText("")
	if textKindOf("xyz") != "code" || textKindOf("zig") != "code" || textKindOf("PY") != "" {
		t.Fatal("textKindOf")
	}
}

func TestScriptsAndPrograms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes")
	}
	d := t.TempDir()
	write := func(name, body string, mode os.FileMode) *entry {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Stat(p)
		return &entry{Name: name, Path: p, Ext: extOf(name), Size: fi.Size(), Mod: fi.ModTime().UnixMilli()}
	}
	run := write("backup", "#!/bin/sh\necho hi\n", 0o755)
	plain := write("README", "Just text\n", 0o644)
	bin := write("tool", "\x7fELF\x02\x01\x01\x00\x00\x00", 0o755)
	py := write("x.py", "print(1)\n", 0o644)
	shNoX := write("y.sh", "echo y\n", 0o644)
	if !isScriptEntry(run) || isScriptEntry(plain) || isScriptEntry(bin) || !isScriptEntry(py) || !isScriptEntry(shNoX) {
		t.Fatal("isScriptEntry")
	}
	if !isProgramEntry(bin) || isProgramEntry(run) || isProgramEntry(plain) {
		t.Fatal("isProgramEntry")
	}
	if !plainTextFile(plain) || !plainTextFile(run) || plainTextFile(bin) {
		t.Fatal("plainTextFile")
	}
	if a, err := scriptArgv(run.Path); err != nil || len(a) != 1 || a[0] != run.Path {
		t.Fatalf("executable with #!: %v %v", a, err)
	}
	if a, err := scriptArgv(shNoX.Path); err != nil || a[0] != "sh" || a[1] != shNoX.Path {
		t.Fatalf("sh without x: %v %v", a, err)
	}
	noX := write("z", "#!/usr/bin/env python3\nprint(2)\n", 0o644)
	if a, err := scriptArgv(noX.Path); err != nil || strings.Join(a[:2], " ") != "/usr/bin/env python3" {
		t.Fatalf("#! without x: %v %v", a, err)
	}
	bat := write("w.bat", "echo hi\n", 0o644)
	if _, err := scriptArgv(bat.Path); err == nil || !strings.Contains(err.Error(), "Windows script") {
		t.Fatalf("bat: %v", err)
	}
	if why := runRefusal("sftp://pi@host/x.sh"); why == "" {
		t.Fatal("a script on a server must not run")
	}
	if a := shebang(plain.Path); a != nil {
		t.Fatal("no #!")
	}
	if !blockedExts["py"] || !blockedExts["appimage"] || !blockedExts["rb"] {
		t.Fatal("Open must refuse these")
	}
	// the preview reads them as text, and a script gets a note
	res, msg := loadDoc(run.Path, run.Ext)
	if msg != "" || len(res.Blocks) == 0 || len(res.Notes) == 0 || !strings.Contains(res.Notes[0], "never runs") {
		t.Fatalf("loadDoc script: %v %q", res, msg)
	}
	if _, msg := loadDoc(bin.Path, bin.Ext); msg == "" {
		t.Fatal("a binary must not preview as text")
	}
}

func TestWrapMono(t *testing.T) {
	w := monoAdvance(12)
	lines := wrapMono("ab\tc\n"+strings.Repeat("x", 25), w*10+0.5, 12)
	if len(lines) != 4 || lines[0] != "ab    c" || lines[1] != strings.Repeat("x", 10) || lines[3] != "xxxxx" {
		t.Fatalf("%q", lines)
	}
}
