package main

// Document previews: DOCX, ODT, RTF, Markdown and plain text are converted on the server into a small,
// safe document model (headings, paragraphs, lists, tables, code, styled text runs). The page renders
// that model with textContent only, so nothing in a document can run script or load anything.
// Everything here uses only the Go standard library.

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	maxDocBytes   = 20 << 20 // largest file the previewer will read
	maxPartBytes  = 40 << 20 // largest decompressed XML part (zip-bomb guard)
	maxZipEntries = 20000
	maxBlocks     = 8000
	maxChars      = 3_000_000
)

type run struct {
	T    string `json:"t"`
	B    bool   `json:"b,omitempty"`
	I    bool   `json:"i,omitempty"`
	U    bool   `json:"u,omitempty"`
	S    bool   `json:"s,omitempty"`
	C    bool   `json:"c,omitempty"`
	Href string `json:"href,omitempty"`
}

// block kinds: h (heading, L = level), p, li (L = depth, Ord), quote, code (Text), hr, table (Rows).
type block struct {
	K    string      `json:"k"`
	L    int         `json:"l,omitempty"`
	Ord  bool        `json:"ord,omitempty"`
	Runs []run       `json:"runs,omitempty"`
	Text string      `json:"text,omitempty"`
	Rows [][][]block `json:"rows,omitempty"`
}

type docResp struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Blocks    []block  `json:"blocks"`
	Truncated bool     `json:"truncated,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

type fmtS struct {
	b, i, u, s, c bool
	href          string
}

// runBuf collects text into runs, starting a new run whenever the formatting changes.
type runBuf struct {
	runs []run
	sb   strings.Builder
	f    fmtS
}

func (r *runBuf) set(f fmtS) {
	if f != r.f {
		r.flush()
		r.f = f
	}
}

func (r *runBuf) add(s string) { r.sb.WriteString(s) }

func (r *runBuf) addRun(x run) {
	r.flush()
	r.runs = append(r.runs, x)
}

func (r *runBuf) flush() {
	if r.sb.Len() == 0 {
		return
	}
	r.runs = append(r.runs, run{T: r.sb.String(), B: r.f.b, I: r.f.i, U: r.f.u, S: r.f.s, C: r.f.c, Href: r.f.href})
	r.sb.Reset()
}

func (r *runBuf) take() []run {
	r.flush()
	out := r.runs
	r.runs = nil
	return out
}

func runsBlank(rs []run) bool {
	for _, x := range rs {
		if strings.TrimSpace(x.T) != "" {
			return false
		}
	}
	return true
}

// trimRuns removes leading and trailing whitespace from a whole paragraph.
func trimRuns(rs []run) []run {
	for len(rs) > 0 {
		rs[0].T = strings.TrimLeft(rs[0].T, " \t\r\n")
		if rs[0].T != "" {
			break
		}
		rs = rs[1:]
	}
	for len(rs) > 0 {
		last := len(rs) - 1
		rs[last].T = strings.TrimRight(rs[last].T, " \t\r\n")
		if rs[last].T != "" {
			break
		}
		rs = rs[:last]
	}
	return rs
}

// safeHref keeps only links that cannot execute anything. Links are shown but never followed.
func safeHref(u string) string {
	l := strings.ToLower(strings.TrimSpace(u))
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "mailto:") {
		if len(u) > 2000 {
			return ""
		}
		return strings.TrimSpace(u)
	}
	return ""
}

type budget struct {
	blocks, chars int
	truncated     bool
}

func (b *budget) take(bl *block) bool {
	if b.truncated {
		return false
	}
	n := len(bl.Text)
	for _, r := range bl.Runs {
		n += len(r.T)
	}
	if b.blocks+1 > maxBlocks || b.chars+n > maxChars {
		b.truncated = true
		return false
	}
	b.blocks++
	b.chars += n
	return true
}

type tableCtx struct {
	rows [][][]block
	row  [][]block
	cell []block
}

// docBuilder receives blocks from a parser and routes those inside tables into the right cell.
type docBuilder struct {
	out    []block
	tables []*tableCtx
	bud    budget
	notes  map[string]bool
}

func newBuilder() *docBuilder { return &docBuilder{notes: map[string]bool{}} }

func (d *docBuilder) note(s string) { d.notes[s] = true }

func (d *docBuilder) emit(bl block) {
	if !d.bud.take(&bl) {
		return
	}
	if n := len(d.tables); n > 0 {
		t := d.tables[n-1]
		t.cell = append(t.cell, bl)
		return
	}
	d.out = append(d.out, bl)
}

func (d *docBuilder) startTable() { d.tables = append(d.tables, &tableCtx{}) }

func (d *docBuilder) endCell() {
	if n := len(d.tables); n > 0 {
		t := d.tables[n-1]
		t.row = append(t.row, t.cell)
		t.cell = nil
	}
}

func (d *docBuilder) endRow() {
	if n := len(d.tables); n > 0 {
		t := d.tables[n-1]
		if len(t.cell) > 0 {
			d.endCell()
		}
		t.rows = append(t.rows, t.row)
		t.row = nil
	}
}

func (d *docBuilder) endTable() {
	n := len(d.tables)
	if n == 0 {
		return
	}
	t := d.tables[n-1]
	d.tables = d.tables[:n-1]
	if len(t.cell) > 0 {
		d.endCell()
	}
	if len(t.row) > 0 {
		d.endRow()
	}
	if len(t.rows) == 0 {
		return
	}
	bl := block{K: "table", Rows: t.rows}
	if m := len(d.tables); m > 0 {
		d.tables[m-1].cell = append(d.tables[m-1].cell, bl)
	} else {
		d.out = append(d.out, bl)
	}
}

func (d *docBuilder) result(name, kind string) *docResp {
	for len(d.tables) > 0 { // a malformed file may leave tables open
		d.endTable()
	}
	var notes []string
	for n := range d.notes {
		notes = append(notes, n)
	}
	sort.Strings(notes)
	if d.out == nil {
		d.out = []block{}
	}
	return &docResp{Name: name, Kind: kind, Blocks: d.out, Truncated: d.bud.truncated, Notes: notes}
}

func para(kind string, level int, runs []run) block { return block{K: kind, L: level, Runs: runs} }

// ---------- zip + xml helpers ----------

func openZip(path string) (*zip.ReadCloser, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, errors.New("this file is not a valid Office document")
	}
	if len(zr.File) > maxZipEntries {
		zr.Close()
		return nil, errors.New("this document has too many parts")
	}
	return zr, nil
}

func readPart(zr *zip.ReadCloser, name string, required bool) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		if f.UncompressedSize64 > maxPartBytes {
			return nil, errors.New("this document is too large to preview")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, errors.New("could not read the document")
		}
		b, err := io.ReadAll(io.LimitReader(rc, maxPartBytes+1))
		rc.Close()
		if err != nil || len(b) > maxPartBytes {
			return nil, errors.New("this document is too large to preview")
		}
		return b, nil
	}
	if required {
		return nil, errors.New("this does not look like a document of that type")
	}
	return nil, nil
}

// odfParts returns an OpenDocument file's content and styles. A packaged file (.odt, .ods, .odp, their templates, and
// the OpenOffice.org 1.x .sx* files) is a zip with content.xml and styles.xml; a flat XML file (.fodt, .fods, .fodp,
// .fodg) holds both in one XML document, which then serves as either.
func odfParts(path string) (content, styles []byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, errors.New("could not read the document")
	}
	head := make([]byte, 4)
	n, _ := io.ReadFull(f, head)
	if n == 4 && string(head) == "PK\x03\x04" {
		f.Close()
		zr, err := openZip(path)
		if err != nil {
			return nil, nil, err
		}
		defer zr.Close()
		if content, err = readPart(zr, "content.xml", true); err != nil {
			return nil, nil, err
		}
		styles, _ = readPart(zr, "styles.xml", false)
		return content, styles, nil
	}
	defer f.Close()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, nil, errors.New("could not read the document")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxPartBytes+1))
	if err != nil {
		return nil, nil, errors.New("could not read the document")
	}
	if len(b) > maxPartBytes {
		return nil, nil, errors.New("this document is too large to preview")
	}
	if !bytes.Contains(b[:min(len(b), 4096)], []byte("office:document")) {
		return nil, nil, errors.New("this file is not a valid OpenDocument file")
	}
	return b, b, nil
}

func newDec(b []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	return d
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
