package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The same cases as csCairn's own test (src/bedrock.rs), so Helical and csCairn agree on what is protected.
func TestBedrockRulesMatchCsCairn(t *testing.T) {
	yes := [][2]string{
		{"Taxes", "Taxes/2024 return.pdf"},
		{"Taxes/", "Taxes"},
		{"Documents/Taxes/2024 return.pdf", "Documents/Taxes/2024 return.pdf"},
		{"*.kdbx", "Secrets/passwords.KDBX"},
		{"Photos/2019/*", "Photos/2019/IMG_1.jpg"},
		{"Photos/*/Fernie*", "Photos/2023/Fernie/a.jpg"},
		{"", "anything/at/all"},
		{"Tax*", "Old/Taxes/x.pdf"},
	}
	no := [][2]string{
		{"Taxes", "Taxes2/x.pdf"},
		{"*.kdbx", "Secrets/passwords.kdbx.bak"},
		{"Photos/2019/*", "Photos/2023/IMG_1.jpg"},
	}
	for _, c := range yes {
		if !brMatches(c[0], c[1]) {
			t.Errorf("%q should protect %q", c[0], c[1])
		}
	}
	for _, c := range no {
		if brMatches(c[0], c[1]) {
			t.Errorf("%q should not protect %q", c[0], c[1])
		}
	}
}

func TestBedrockStatus(t *testing.T) {
	entries := []string{"Documents/Taxes", "*.kdbx"}
	if b := bedrockStatus(entries, "Documents/Taxes"); b.kind != brDirect {
		t.Errorf("the folder itself is bedrock: %+v", b)
	}
	if b := bedrockStatus(entries, "Documents/Taxes/2024.pdf"); b.kind != brInherited || b.by != "Documents/Taxes" {
		t.Errorf("a file inside is protected through the folder: %+v", b)
	}
	if b := bedrockStatus(entries, "Keys/home.kdbx"); b.kind != brInherited || b.by != "*.kdbx" {
		t.Errorf("a pattern protects it: %+v", b)
	}
	if b := bedrockStatus(entries, "Documents/letter.odt"); b.kind != brNone {
		t.Errorf("not bedrock: %+v", b)
	}
}

// `cairn bedrock list` prints "{label:<18} {entry}   (since {date})"; labels can contain spaces and be long.
func TestParseBedrockList(t *testing.T) {
	out := "(every drive)      *.kdbx   (since 2026-12-09 10:00)\n" +
		"Backup             Taxes   (since 2026-12-09 10:01)\n" +
		"Backup 2TB         Photos/2019   (since 2026-12-09 10:02)\n" +
		"A very long drive label here Docs   (since -)\n" +
		"Backup             (the whole drive)   (since 2026-12-09 10:03)\n"
	lines := parseBedrockList(out)[""]
	got := entriesFor(lines, "Backup")
	if len(got) != 3 || got[0] != "*.kdbx" || got[1] != "Taxes" || got[2] != "" {
		t.Fatalf("Backup: %q", got)
	}
	if got := entriesFor(lines, "Backup 2TB"); len(got) != 2 || got[1] != "Photos/2019" {
		t.Fatalf("Backup 2TB: %q", got)
	}
	if got := entriesFor(lines, "A very long drive label here"); len(got) != 2 || got[1] != "Docs" {
		t.Fatalf("long label: %q", got)
	}
	if got := entriesFor(parseBedrockList("Nothing is bedrock yet. Protect a file or folder with `cairn bedrock add <path>`.\n")[""], "Backup"); len(got) != 0 {
		t.Fatalf("empty list: %q", got)
	}
}

func TestCairnDriveOf(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".cairn"), 0o755)
	os.WriteFile(filepath.Join(root, ".cairn", "drive.toml"), []byte("id = \"abc\"\nlabel = \"Backup \\\"2TB\\\"\"\ncreated = 1\n"), 0o644)
	sub := filepath.Join(root, "Documents", "Taxes")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "a.pdf"), []byte("x"), 0o644)
	g := &Game{}
	g.cairnInit()
	d := g.cairnDriveOf(sub)
	if d == nil || d.label != `Backup "2TB"` {
		t.Fatalf("drive: %+v", d)
	}
	if rel, ok := cairnRel(d, filepath.Join(sub, "a.pdf")); !ok || rel != "Documents/Taxes/a.pdf" {
		t.Fatalf("rel: %q %v", rel, ok)
	}
	if g.cairnDriveOf(t.TempDir()) != nil {
		t.Fatal("a folder outside any csCairn drive has no drive")
	}
}

// A link in the home folder to a folder on a csCairn drive is on that drive, as csCairn sees it.
func TestCairnLocateThroughLink(t *testing.T) {
	drive, home := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(drive, ".cairn"), 0o755)
	os.WriteFile(filepath.Join(drive, ".cairn", "drive.toml"), []byte("id = \"x\"\nlabel = \"Storage\"\n"), 0o644)
	os.MkdirAll(filepath.Join(drive, "Documents", "Taxes"), 0o755)
	os.Symlink(filepath.Join(drive, "Documents"), filepath.Join(home, "Documents"))
	os.Symlink(filepath.Join(drive, "Documents", "Taxes"), filepath.Join(home, "MyTaxes"))
	g := &Game{}
	g.cairnInit()
	g.cairn.loaded, g.cairn.bin = true, "cairn"
	g.cairn.entries = parseBedrockList("Storage            Documents/Taxes   (since -)\n")
	if d, rel, ok := g.cairnLocate(filepath.Join(home, "MyTaxes")); !ok || d.label != "Storage" || rel != "Documents/Taxes" {
		t.Fatalf("link to the folder: %v %q %v", d, rel, ok)
	}
	if b := g.bedrockOf(&entry{Name: "MyTaxes", Path: filepath.Join(home, "MyTaxes"), Dir: true}); b.kind != brDirect {
		t.Errorf("the link shows the folder's bedrock: %+v", b)
	}
	if b := g.bedrockOf(&entry{Name: "Taxes", Path: filepath.Join(home, "Documents", "Taxes"), Dir: true}); b.kind != brDirect {
		t.Errorf("inside a linked folder: %+v", b)
	}
	if b := g.bedrockOf(&entry{Name: "Documents", Path: filepath.Join(home, "Documents"), Dir: true}); b.kind != brNone {
		t.Errorf("the linked parent is not bedrock: %+v", b)
	}
}
