package main

// Scripts, code, settings files and other plain text (1.1.0-beta.3, Cameron, 16 Dec 2026).
//
// Preview always shows these as text in a monospace font: reading a file never runs it. Open treats scripts
// differently from other files: it asks first (Show as text, Run it, Cancel; scripts.go), because opening a script
// with the system's handler can run it (a .py on Windows, for one). Files with no extension preview as text when
// they look like text, and as a script when they start with "#!". Settings → "Also show as text" adds extensions.

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"unicode/utf8"
)

// scriptExts are languages a file manager could run. Their files preview as text and Open asks before running.
// Each maps to the program that runs it when the file is not itself executable (see runCommand).
var scriptExts = map[string]string{
	"sh": "sh", "bash": "bash", "zsh": "zsh", "ksh": "ksh", "csh": "csh", "tcsh": "tcsh", "fish": "fish",
	"command": "bash", // macOS: a shell script that opens in Terminal
	"py":      "python3", "pyw": "python3",
	"rb": "ruby", "rbw": "ruby", "pl": "perl", "pm": "perl", "php": "php", "lua": "lua", "tcl": "tclsh",
	"ps1": "pwsh", "psm1": "pwsh",
	"bat": "cmd", "cmd": "cmd",
	"js": "node", "mjs": "node", "cjs": "node",
	"vbs": "cscript", "wsf": "cscript", "ahk": "autohotkey", "applescript": "osascript", "scpt": "osascript",
	"r": "Rscript", "jl": "julia", "awk": "awk", "groovy": "groovy", "kts": "kotlin",
}

// codeExts preview as text (in monospace). Opening them is the system's business, as before: editors open them.
var codeExts = map[string]bool{}

func init() {
	for _, e := range strings.Fields(`
		c h cc cpp cxx hpp hh m mm cs java kt scala go rs swift zig nim d dart ts tsx jsx vue svelte
		css scss sass less html htm xhtml xml xsl xslt svg json jsonc json5 yaml yml toml ini cfg conf config
		properties env editorconfig gitignore gitattributes dockerfile containerfile makefile mk cmake gradle
		sql graphql gql proto thrift diff patch tex bib sty cls rst adoc asciidoc org nfo srt vtt sub ass
		service socket timer mount target desktop rules list repo pc spec ebuild pkgbuild nix lock sum mod
		ps1xml psd1 reg inf vb vba bas asm s el lisp clj cljs hs ml mli fs fsx erl ex exs elm pas pp f f90 for
		v vhd vhdl sv tf tfvars hcl bicep cue jsonnet`) {
		codeExts[e] = true
	}
}

// textKind says how a file's text preview is reached: "script" (Open asks), "code" (monospace preview) or ""
// (not by extension). extra holds Settings → "Also show as text".
func textKind(ext string, extra map[string]bool) string {
	switch {
	case ext == "":
		return ""
	case scriptExts[ext] != "":
		return "script"
	case codeExts[ext] || extra[ext]:
		return "code"
	}
	return ""
}

// sniffText reads the start of a file with no (or an unknown) extension and says whether it is text ("text"),
// a script ("script", it starts with "#!") or neither (""). Text means valid UTF-8 (or UTF-16 with a BOM) with
// no NUL bytes in the first 8 KB.
func sniffText(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	return sniffBytes(buf[:n])
}

func sniffBytes(b []byte) string {
	if len(b) == 0 {
		return "text" // an empty file previews as an empty page
	}
	if bytes.HasPrefix(b, []byte{0xFF, 0xFE}) || bytes.HasPrefix(b, []byte{0xFE, 0xFF}) {
		return "text"
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return ""
	}
	if !utf8.Valid(b) {
		// the read may have cut a character in two at the end: allow up to 3 trailing bytes
		ok := false
		for cut := 1; cut <= 3 && cut < len(b); cut++ {
			if utf8.Valid(b[:len(b)-cut]) {
				ok = true
				break
			}
		}
		if !ok {
			return ""
		}
	}
	if bytes.HasPrefix(b, []byte("#!")) {
		return "script"
	}
	return "text"
}

// extraTextExts is Settings → "Also show as text" as a set.
func extraTextExts(list string) map[string]bool {
	m := map[string]bool{}
	for _, e := range splitExts(list) {
		m[e] = true
	}
	return m
}

// splitExts turns "nim, .fish ahk" into [nim fish ahk]: lower case, no dots, letters, digits, _ + - only, at most
// 60 entries of up to 16 characters.
func splitExts(list string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' }) {
		f = strings.ToLower(strings.TrimLeft(f, "*."))
		if f == "" || len(f) > 16 || seen[f] || len(out) >= 60 {
			continue
		}
		good := true
		for _, r := range f {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '+' || r == '-') {
				good = false
				break
			}
		}
		if good {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// The extensions added in Settings, readable from the preview's background loading too.
var extraText struct {
	sync.RWMutex
	m map[string]bool
}

func setExtraText(list string) {
	m := extraTextExts(list)
	extraText.Lock()
	extraText.m = m
	extraText.Unlock()
}

func isExtraText(ext string) bool {
	extraText.RLock()
	defer extraText.RUnlock()
	return extraText.m[ext]
}

// textKindOf is textKind with the Settings list.
func textKindOf(ext string) string {
	if ext == "" {
		return ""
	}
	if scriptExts[ext] != "" {
		return "script"
	}
	if codeExts[ext] || isExtraText(ext) {
		return "code"
	}
	return ""
}

// sniffed remembers what sniffText found per file (by size and date), so the front item is read once, not every
// frame.
var sniffed struct {
	sync.Mutex
	m map[string]sniffMemo
}

type sniffMemo struct {
	size, mod int64
	kind      string
}

// sniffEntry is sniffText for a listed file on this computer (not on a server, not inside an archive), cached.
func sniffEntry(e *entry) string {
	if e == nil || e.Dir || e.Arc || isRemote(e.Path) || e.Size > maxDocBytes {
		return ""
	}
	if _, _, ok := splitVirtual(e.Path); ok {
		return ""
	}
	sniffed.Lock()
	if m, ok := sniffed.m[e.Path]; ok && m.size == e.Size && m.mod == e.Mod {
		sniffed.Unlock()
		return m.kind
	}
	sniffed.Unlock()
	k := sniffText(e.Path)
	sniffed.Lock()
	if sniffed.m == nil || len(sniffed.m) > 4000 {
		sniffed.m = map[string]sniffMemo{}
	}
	sniffed.m[e.Path] = sniffMemo{e.Size, e.Mod, k}
	sniffed.Unlock()
	return k
}

// plainTextFile says whether a listed file previews as plain text: by extension (scripts, code, Settings), or, for
// a file with no extension or one Helical does not know, by its first bytes.
func plainTextFile(e *entry) bool {
	if e == nil || e.Dir {
		return false
	}
	if textKindOf(e.Ext) != "" {
		return true
	}
	if _, known := docKinds[e.Ext]; known || e.Ext == "pdf" || isPicture(e) || isAudio(e) || e.Arc {
		return false
	}
	if e.Ext != "" && blockedExts[e.Ext] { // a program, not text
		return false
	}
	return sniffEntry(e) != ""
}
