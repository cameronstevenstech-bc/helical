package main

// Spreadsheet previews: CSV/TSV, XLSX/XLSM and ODS become a grid per sheet in the shared document model.
// Cached values are shown as stored; formulas and macros are never evaluated or run. Standard library only.

import (
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	sheetMaxRows  = 200
	sheetMaxCols  = 30
	sheetMaxSheet = 12
	sheetMaxCells = 20000 // across the whole workbook
)

// sheetGrid is one sheet's visible cells plus how big the sheet really is.
type sheetGrid struct {
	name       string
	rows       [][]string
	totalRows  int
	totalCols  int
	hidden     bool
	emptyCells int
}

func cellBlock(s string, bold bool) []block {
	return []block{{K: "p", Runs: []run{{T: s, B: bold}}}}
}

// addSheet appends a sheet (heading, grid and a size note) to the document, within the cell budget.
func (d *docBuilder) addSheet(g *sheetGrid, withHeading, boldHeader bool, cells *int) {
	if withHeading {
		d.emit(para("h", 2, []run{{T: g.name}}))
	}
	if len(g.rows) == 0 {
		d.emit(para("p", 0, []run{{T: "This sheet is empty.", I: true}}))
		return
	}
	width := 0
	for _, r := range g.rows {
		for len(r) > 0 && r[len(r)-1] == "" {
			r = r[:len(r)-1]
		}
		width = max(width, len(r))
	}
	if width == 0 {
		d.emit(para("p", 0, []run{{T: "This sheet is empty.", I: true}}))
		return
	}
	width = min(width, sheetMaxCols)
	var rows [][][]block
	for ri, r := range g.rows {
		if *cells+width > sheetMaxCells {
			d.bud.truncated = true
			break
		}
		row := make([][]block, width)
		for ci := 0; ci < width; ci++ {
			v := ""
			if ci < len(r) {
				v = r[ci]
			}
			if len(v) > 400 {
				v = v[:400] + "…"
			}
			row[ci] = cellBlock(v, boldHeader && ri == 0)
			d.bud.chars += len(v)
		}
		*cells += width
		rows = append(rows, row)
	}
	d.bud.blocks++
	d.out = append(d.out, block{K: "table", Rows: rows})
	var more []string
	if g.totalRows > len(rows) {
		more = append(more, strconv.Itoa(g.totalRows)+" rows")
	}
	if g.totalCols > width {
		more = append(more, strconv.Itoa(g.totalCols)+" columns")
	}
	if len(more) > 0 {
		d.emit(para("p", 0, []run{{T: "Showing the first " + strconv.Itoa(len(rows)) + " rows and " + strconv.Itoa(width) + " columns of " + strings.Join(more, " by ") + ". Use Open for the whole sheet.", I: true}}))
	}
}

// ---------- CSV / TSV ----------

func parseDelimited(s string, tsv bool, d *docBuilder) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	comma := ','
	if tsv {
		comma = '\t'
	} else {
		first := s
		if i := strings.IndexByte(first, '\n'); i >= 0 {
			first = first[:i]
		}
		best := strings.Count(first, ",")
		for _, c := range []rune{';', '\t', '|'} {
			if n := strings.Count(first, string(c)); n > best {
				best, comma = n, c
			}
		}
	}
	r := csv.NewReader(strings.NewReader(s))
	r.Comma = comma
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	r.ReuseRecord = false
	g := &sheetGrid{name: "Sheet"}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(g.rows) == 0 && g.totalRows == 0 {
				continue
			}
			continue
		}
		g.totalRows++
		g.totalCols = max(g.totalCols, len(rec))
		if len(g.rows) < sheetMaxRows {
			g.rows = append(g.rows, rec)
		}
	}
	cells := 0
	d.addSheet(g, false, true, &cells)
}

// ---------- XLSX ----------

type xlsxStyles struct {
	numFmt []int          // cellXfs index -> numFmtId
	custom map[int]string // custom number format codes
}

type cellKind int

const (
	ckNumber cellKind = iota
	ckDate
	ckPercent
)

// fmtOf classifies a style's number format and extracts decimals, thousands separators and a currency symbol.
func (st *xlsxStyles) fmtOf(style int) (k cellKind, dec int, thousands bool, cur string, plain bool) {
	id := 0
	if style >= 0 && style < len(st.numFmt) {
		id = st.numFmt[style]
	}
	switch {
	case id == 0:
		return ckNumber, -1, false, "", true
	case id == 9:
		return ckPercent, 0, false, "", false
	case id == 10:
		return ckPercent, 2, false, "", false
	case (id >= 14 && id <= 22) || (id >= 45 && id <= 47):
		return ckDate, 0, false, "", false
	case id == 1, id == 3:
		return ckNumber, 0, id == 3, "", false
	case id == 2, id == 4:
		return ckNumber, 2, id == 4, "", false
	}
	code, ok := st.custom[id]
	if !ok {
		return ckNumber, -1, false, "", true
	}
	if i := strings.IndexByte(code, ';'); i >= 0 {
		code = code[:i]
	}
	// strip quoted text and [bracketed] sections before classifying
	var sb strings.Builder
	inQ, inB := false, false
	for _, c := range code {
		switch {
		case c == '"':
			inQ = !inQ
		case c == '[' && !inQ:
			inB = true
		case c == ']' && !inQ:
			inB = false
		case !inQ && !inB:
			sb.WriteRune(c)
		}
	}
	l := strings.ToLower(sb.String())
	switch {
	case strings.ContainsAny(l, "dmyhs") && !strings.ContainsAny(l, "#0?") || strings.Contains(l, "yy") || strings.Contains(l, "dd") || strings.Contains(l, "hh"):
		return ckDate, 0, false, "", false
	case strings.Contains(l, "%"):
		return ckPercent, strings.Count(l[strings.IndexByte(l, '.')+1:], "0") * boolInt(strings.Contains(l, ".")), false, "", false
	}
	dec = 0
	if i := strings.IndexByte(l, '.'); i >= 0 {
		for _, c := range l[i+1:] {
			if c == '0' || c == '#' || c == '?' {
				dec++
			} else {
				break
			}
		}
	}
	for _, c := range []string{"$", "€", "£", "¥"} {
		if strings.Contains(code, c) {
			cur = c
		}
	}
	return ckNumber, dec, strings.Contains(l, ","), cur, false
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func groupThousands(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	ip, fp := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		ip, fp = s[:i], s[i:]
	}
	var out []byte
	for i := range ip {
		if i > 0 && (len(ip)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, ip[i])
	}
	r := string(out) + fp
	if neg {
		r = "-" + r
	}
	return r
}

func formatNumber(raw string, st *xlsxStyles, style int, date1904 bool) string {
	f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return raw
	}
	k, dec, thousands, cur, plain := st.fmtOf(style)
	switch k {
	case ckDate:
		return formatSerial(f, date1904)
	case ckPercent:
		return strconv.FormatFloat(f*100, 'f', max(dec, 0), 64) + "%"
	}
	if plain || dec < 0 {
		if f == math.Trunc(f) && math.Abs(f) < 1e15 {
			return strconv.FormatInt(int64(f), 10)
		}
		return strconv.FormatFloat(f, 'g', 12, 64)
	}
	s := strconv.FormatFloat(f, 'f', dec, 64)
	if thousands {
		s = groupThousands(s)
	}
	if cur != "" {
		if strings.HasPrefix(s, "-") {
			return "-" + cur + s[1:]
		}
		return cur + s
	}
	return s
}

func formatSerial(f float64, date1904 bool) string {
	if f < 0 || f > 2958465 {
		return strconv.FormatFloat(f, 'g', 12, 64)
	}
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	days := math.Floor(f)
	frac := f - days
	t := epoch.AddDate(0, 0, int(days)).Add(time.Duration(frac*86400+0.5) * time.Second)
	switch {
	case days == 0:
		return t.Format("15:04:05")
	case frac == 0:
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04")
}

func parseStyles(b []byte) *xlsxStyles {
	st := &xlsxStyles{custom: map[int]string{}}
	if b == nil {
		return st
	}
	dec := newDec(b)
	inXfs := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return st
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numFmt":
				st.custom[atoi(attr(t, "numFmtId"))] = attr(t, "formatCode")
			case "cellXfs":
				inXfs = true
			case "xf":
				if inXfs {
					st.numFmt = append(st.numFmt, atoi(attr(t, "numFmtId")))
				}
			}
		case xml.EndElement:
			if t.Name.Local == "cellXfs" {
				inXfs = false
			}
		}
	}
}

func sharedStrings(b []byte) []string {
	var out []string
	if b == nil {
		return out
	}
	dec := newDec(b)
	var sb strings.Builder
	inSI, inT, inPh := false, false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				sb.Reset()
			case "rPh":
				inPh = true
			case "t":
				inT = inSI && !inPh
			}
		case xml.CharData:
			if inT {
				sb.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "rPh":
				inPh = false
			case "si":
				out = append(out, sb.String())
				inSI = false
			}
		}
	}
}

// colIndex converts "AB12" to the zero-based column index of "AB".
func colIndex(ref string) int {
	n := 0
	for _, c := range ref {
		if c >= 'A' && c <= 'Z' {
			n = n*26 + int(c-'A') + 1
		} else if c >= 'a' && c <= 'z' {
			n = n*26 + int(c-'a') + 1
		} else {
			break
		}
	}
	return n - 1
}

func parseSheetXML(b []byte, ss []string, st *xlsxStyles, date1904 bool) *sheetGrid {
	g := &sheetGrid{}
	dec := newDec(b)
	var (
		row        []string
		inRow      bool
		inV, inIS  bool
		ctype      string
		cstyle     int
		ccol       = -1
		nextCol    int
		val        strings.Builder
		haveCell   bool
		rowHasData bool
	)
	finishCell := func() {
		if !haveCell {
			return
		}
		haveCell = false
		v := val.String()
		val.Reset()
		var out string
		switch ctype {
		case "s":
			if i := atoi(v); i >= 0 && i < len(ss) {
				out = ss[i]
			}
		case "b":
			if strings.TrimSpace(v) == "1" {
				out = "TRUE"
			} else {
				out = "FALSE"
			}
		case "str", "inlineStr", "e":
			out = v
		case "d":
			out = strings.Replace(strings.TrimSuffix(v, "T00:00:00"), "T", " ", 1)
		default:
			if strings.TrimSpace(v) != "" {
				out = formatNumber(v, st, cstyle, date1904)
			}
		}
		if ccol < 0 {
			ccol = nextCol
		}
		nextCol = ccol + 1
		g.totalCols = max(g.totalCols, ccol+1)
		if out != "" {
			rowHasData = true
		}
		if ccol < sheetMaxCols {
			for len(row) <= ccol {
				row = append(row, "")
			}
			row[ccol] = out
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				inRow, row, nextCol, rowHasData = true, nil, 0, false
			case "c":
				if inRow {
					haveCell = true
					ctype, cstyle = attr(t, "t"), atoi(attr(t, "s"))
					ccol = -1
					if r := attr(t, "r"); r != "" {
						ccol = colIndex(r)
					}
					val.Reset()
				}
			case "v":
				inV = haveCell
			case "is":
				inIS = haveCell
			case "t":
				if inIS {
					inV = true
				}
			}
		case xml.CharData:
			if inV {
				val.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				if inIS {
					inV = false
				}
			case "is":
				inIS = false
			case "c":
				finishCell()
			case "row":
				if inRow && rowHasData {
					g.totalRows++
					if len(g.rows) < sheetMaxRows {
						g.rows = append(g.rows, row)
					}
				}
				inRow = false
			}
		}
	}
	return g
}

func resolveTarget(base, target string) string {
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(target, "/")
	}
	return path.Clean(path.Join(base, target))
}

func relMap(b []byte) map[string]string {
	m := map[string]string{}
	if b == nil {
		return m
	}
	dec := newDec(b)
	for {
		tok, err := dec.Token()
		if err != nil {
			return m
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" {
			m[attr(se, "Id")] = attr(se, "Target")
		}
	}
}

func parseXlsx(p string, d *docBuilder) error {
	zr, err := openZip(p)
	if err != nil {
		return err
	}
	defer zr.Close()
	wb, err := readPart(zr, "xl/workbook.xml", true)
	if err != nil {
		return err
	}
	rels, _ := readPart(zr, "xl/_rels/workbook.xml.rels", false)
	ssb, _ := readPart(zr, "xl/sharedStrings.xml", false)
	stb, _ := readPart(zr, "xl/styles.xml", false)
	st, ss := parseStyles(stb), sharedStrings(ssb)
	rm := relMap(rels)
	type sheetRef struct{ name, rid, state string }
	var sheets []sheetRef
	date1904 := false
	dec := newDec(wb)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "workbookPr":
				date1904 = attr(se, "date1904") == "1" || attr(se, "date1904") == "true"
			case "sheet":
				sheets = append(sheets, sheetRef{attr(se, "name"), attr(se, "id"), attr(se, "state")})
			}
		}
	}
	if len(sheets) == 0 {
		return errors.New("this workbook has no sheets")
	}
	cells, shown, hidden := 0, 0, 0
	for _, s := range sheets {
		if s.state == "hidden" || s.state == "veryHidden" {
			hidden++
			continue
		}
		if shown >= sheetMaxSheet || cells >= sheetMaxCells {
			d.note("Only the first " + strconv.Itoa(shown) + " sheets are shown.")
			break
		}
		target := rm[s.rid]
		if target == "" {
			continue
		}
		b, err := readPart(zr, resolveTarget("xl", target), false)
		if err != nil {
			return err
		}
		if b == nil {
			continue
		}
		g := parseSheetXML(b, ss, st, date1904)
		g.name = s.name
		d.addSheet(g, len(sheets) > 1, false, &cells)
		shown++
	}
	if hidden > 0 {
		d.note(strconv.Itoa(hidden) + " hidden sheet(s) not shown.")
	}
	d.note("Cached values are shown; formulas are not recalculated.")
	return nil
}

// ---------- ODS ----------

func parseOds(p string, d *docBuilder) error {
	content, _, err := odfParts(p)
	if err != nil {
		return err
	}
	dec := newDec(content)
	var (
		g                 *sheetGrid
		sheets            []*sheetGrid
		row               []string
		rowRepeat         int
		inRow, rowData    bool
		col               int
		cellRepeat        int
		cellVal, cellType string
		cellBool          string
		inCell, inP       bool
		text              strings.Builder
		paras             int
	)
	finishCell := func() {
		out := text.String()
		if out == "" {
			switch cellType {
			case "float", "percentage", "currency":
				if f, err := strconv.ParseFloat(cellVal, 64); err == nil {
					if cellType == "percentage" {
						out = strconv.FormatFloat(f*100, 'g', 12, 64) + "%"
					} else if f == math.Trunc(f) && math.Abs(f) < 1e15 {
						out = strconv.FormatInt(int64(f), 10)
					} else {
						out = strconv.FormatFloat(f, 'g', 12, 64)
					}
				}
			case "date":
				out = strings.Replace(strings.TrimSuffix(cellVal, "T00:00:00"), "T", " ", 1)
			case "boolean":
				out = strings.ToUpper(cellBool)
			}
		}
		n := min(max(cellRepeat, 1), sheetMaxCols)
		if out != "" {
			rowData = true
			for i := 0; i < n; i++ {
				c := col + i
				if c < sheetMaxCols {
					for len(row) <= c {
						row = append(row, "")
					}
					row[c] = out
				}
			}
		}
		col += max(cellRepeat, 1)
		if out != "" {
			g.totalCols = max(g.totalCols, col)
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "table":
				if attr(t, "name") != "" {
					g = &sheetGrid{name: attr(t, "name")}
					sheets = append(sheets, g)
				}
			case "table-row":
				if g != nil {
					inRow, row, col, rowData = true, nil, 0, false
					rowRepeat = max(atoi(attr(t, "number-rows-repeated")), 1)
				}
			case "table-cell", "covered-table-cell":
				if inRow {
					inCell = true
					cellRepeat = atoi(attr(t, "number-columns-repeated"))
					cellType, cellVal, cellBool = attr(t, "value-type"), attr(t, "value"), attr(t, "boolean-value")
					if cellType == "date" {
						cellVal = attr(t, "date-value")
					}
					text.Reset()
					paras = 0
				}
			case "p":
				if inCell {
					inP = true
					if paras > 0 {
						text.WriteByte('\n')
					}
					paras++
				}
			case "s":
				if inP {
					text.WriteString(strings.Repeat(" ", min(max(atoi(attr(t, "c")), 1), 50)))
				}
			case "tab":
				if inP {
					text.WriteByte('\t')
				}
			}
		case xml.CharData:
			if inP {
				text.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				inP = false
			case "table-cell", "covered-table-cell":
				if inCell {
					finishCell()
					inCell = false
				}
			case "table-row":
				if inRow && g != nil {
					if rowData {
						for i := 0; i < min(rowRepeat, 20); i++ {
							g.totalRows++
							if len(g.rows) < sheetMaxRows {
								g.rows = append(g.rows, row)
							}
						}
					}
					inRow = false
				}
			}
		}
	}
	if len(sheets) == 0 {
		return errors.New("this spreadsheet has no sheets")
	}
	cells, shown := 0, 0
	for _, s := range sheets {
		if shown >= sheetMaxSheet || cells >= sheetMaxCells {
			d.note("Only the first " + strconv.Itoa(shown) + " sheets are shown.")
			break
		}
		d.addSheet(s, len(sheets) > 1, false, &cells)
		shown++
	}
	d.note("Stored values are shown; formulas are not recalculated.")
	return nil
}
