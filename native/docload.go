package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// docKinds are the extensions the document preview can read (converted to blocks by the shared readers).
var docKinds = map[string]string{
	"xlsx": "xlsx", "xlsm": "xlsx", "ods": "ods", "csv": "csv", "tsv": "tsv", "pptx": "pptx", "odp": "odp",
	"docx": "docx", "odt": "odt", "rtf": "rtf", "md": "md", "markdown": "md", "txt": "txt", "log": "txt",
	// The rest of the OpenDocument family (LibreOffice, Apache OpenOffice): templates, flat XML files (one XML file, no
	// zip), master documents, and the OpenOffice.org 1.x / StarOffice formats, which use the same element names.
	"ott": "odt", "fodt": "odt", "odm": "odt", "otm": "odt", "sxw": "odt", "stw": "odt", "sxg": "odt",
	"ots": "ods", "fods": "ods", "sxc": "ods", "stc": "ods",
	"otp": "odp", "fodp": "odp", "sxi": "odp", "sti": "odp",
	"fodg": "odp", // a flat drawing has no saved picture, so its pages show their text, like slides
	"odb":  "odb",
	"odf":  "formula", "sxm": "formula", // LibreOffice Math: the formula as text (its saved picture is mostly blank)
}

// loadDoc reads a document into the simple block model. The second result is a user-facing message when it fails.
func loadDoc(path, ext string) (res *docResp, msg string) {
	kind, ok := docKinds[ext]
	script := false
	if !ok { // scripts, code and other plain text are shown as text (textkinds.go); reading never runs them
		switch textKindOf(ext) {
		case "script":
			kind, ok, script = "txt", true, true
		case "code":
			kind, ok = "txt", true
		default:
			if rp, err := realFile(path); err == nil {
				if k := sniffText(rp); k != "" {
					kind, ok, script = "txt", true, k == "script"
				}
			}
		}
	}
	if !ok {
		return nil, "This file type cannot be previewed."
	}
	if rp, err := realFile(path); err != nil {
		return nil, err.Error()
	} else {
		path = rp
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, "This file could not be opened."
	}
	if fi.Size() > maxDocBytes {
		return nil, fmt.Sprintf("This file is larger than the %d MB preview limit.", maxDocBytes>>20)
	}
	defer func() {
		if r := recover(); r != nil {
			res, msg = nil, "This file could not be read."
		}
	}()
	d := newBuilder()
	switch kind {
	case "docx":
		err = parseDocx(path, d)
	case "odt":
		err = parseOdt(path, d)
	case "xlsx":
		err = parseXlsx(path, d)
	case "ods":
		err = parseOds(path, d)
	case "pptx":
		err = parsePptx(path, d)
	case "odp":
		err = parseOdp(path, d)
	case "odb":
		err = parseOdb(path, d)
	case "formula":
		err = parseFormula(path, d)
	default:
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, "This file could not be opened."
		}
		switch kind {
		case "rtf":
			head := string(data[:min(len(data), 16)])
			if !strings.HasPrefix(strings.TrimSpace(head), "{\\rtf") {
				return nil, "This does not look like an RTF file."
			}
			parseRTF(data, d)
		case "md":
			parseMarkdown(decodeText(data), d)
		case "csv", "tsv":
			parseDelimited(decodeText(data), kind == "tsv", d)
		default:
			parseText(decodeText(data), d)
		}
	}
	if err != nil {
		return nil, err.Error()
	}
	res = d.result(baseName(path), kind)
	if script {
		res.Notes = append(res.Notes, "A script, shown as text: previewing never runs it. Open asks before running it.")
	}
	if ext == "fodg" { // a drawing has pages, not slides
		for i, bl := range res.Blocks {
			if bl.K == "h" && len(bl.Runs) == 1 && strings.HasPrefix(bl.Runs[0].T, "Slide ") {
				res.Blocks[i].Runs = []run{{T: "Page " + strings.TrimPrefix(bl.Runs[0].T, "Slide ")}}
			}
		}
		res.Notes = []string{"Text only: the drawing's shapes and pictures are not shown (a flat drawing file has no saved preview picture)."}
	}
	return res, ""
}

// decodeText turns bytes into a string, dropping a BOM and decoding UTF-16 or Latin-1 when needed.
func decodeText(b []byte) string {
	if len(b) >= 2 && ((b[0] == 0xFF && b[1] == 0xFE) || (b[0] == 0xFE && b[1] == 0xFF)) {
		le := b[0] == 0xFF
		var rs []rune
		for i := 2; i+1 < len(b); i += 2 {
			var u uint16
			if le {
				u = uint16(b[i]) | uint16(b[i+1])<<8
			} else {
				u = uint16(b[i])<<8 | uint16(b[i+1])
			}
			rs = append(rs, rune(u))
		}
		return string(rs)
	}
	b = []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b)
	}
	rs := make([]rune, len(b))
	for i, c := range b {
		rs[i] = cpRune(c)
	}
	return string(rs)
}

// parseText shows plain text as monospace-style code blocks of up to 200 lines each.
func parseText(s string, d *docBuilder) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines) && !d.bud.truncated; i += 200 {
		end := min(i+200, len(lines))
		d.emit(block{K: "code", Text: strings.Join(lines[i:end], "\n")})
	}
}
