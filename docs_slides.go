package main

// Slide-deck previews: PPTX and ODP become an outline in the shared document model: for every slide its title,
// its text (bullets keep their level), tables as grids, and the speaker notes. Pictures, charts, shapes and
// animations are not drawn. Standard library only; nothing in the file is run.

import (
	"encoding/xml"
	"errors"
	"sort"
	"strconv"
	"strings"
)

const slideMax = 300

type slideOut struct {
	title string
	items []block
	notes []string
}

// flushSlide writes one slide: a heading "N. Title" then its content and notes.
func (d *docBuilder) flushSlide(n int, s *slideOut) {
	t := "Slide " + strconv.Itoa(n)
	if s.title != "" {
		t = strconv.Itoa(n) + ". " + s.title
	}
	d.emit(para("h", 2, []run{{T: t}}))
	for _, b := range s.items {
		if b.K == "table" {
			d.bud.blocks++
			d.out = append(d.out, b)
			continue
		}
		d.emit(b)
	}
	if len(s.notes) > 0 {
		d.emit(block{K: "quote", Runs: []run{{T: "Notes: " + strings.Join(s.notes, " "), I: true}}})
	}
}

func slideTable(rows [][]string) block {
	var rs [][][]block
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	for i, r := range rows {
		if i >= sheetMaxRows {
			break
		}
		row := make([][]block, width)
		for c := 0; c < width; c++ {
			v := ""
			if c < len(r) {
				v = r[c]
			}
			row[c] = cellBlock(v, i == 0)
		}
		rs = append(rs, row)
	}
	return block{K: "table", Rows: rs}
}

// ---------- PPTX ----------

func parsePptx(p string, d *docBuilder) error {
	zr, err := openZip(p)
	if err != nil {
		return err
	}
	defer zr.Close()
	pres, err := readPart(zr, "ppt/presentation.xml", true)
	if err != nil {
		return err
	}
	rels, _ := readPart(zr, "ppt/_rels/presentation.xml.rels", false)
	rm := relMap(rels)
	var ids []string
	dec := newDec(pres)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
			ids = append(ids, attr(se, "id")) // r:id (the namespaced attribute shares the local name "id")
		}
	}
	// the r:id attribute has the same local name as the numeric slide id, so read it explicitly
	ids = ids[:0]
	dec = newDec(pres)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
			for _, a := range se.Attr {
				if a.Name.Local == "id" && strings.HasPrefix(a.Value, "rId") {
					ids = append(ids, a.Value)
				}
			}
		}
	}
	if len(ids) == 0 {
		return errors.New("this presentation has no slides")
	}
	skipped := false
	for i, rid := range ids {
		if i >= slideMax {
			d.note("Only the first " + strconv.Itoa(slideMax) + " slides are shown.")
			break
		}
		target := rm[rid]
		if target == "" {
			continue
		}
		sp := resolveTarget("ppt", target)
		b, err := readPart(zr, sp, false)
		if err != nil {
			return err
		}
		if b == nil {
			continue
		}
		s := parseSlideXML(b, false)
		// speaker notes: found through the slide's own relationships
		relName := path0(sp) + "/_rels/" + baseName0(sp) + ".rels"
		if rb, _ := readPart(zr, relName, false); rb != nil {
			rdec := newDec(rb)
			for {
				tok, err := rdec.Token()
				if err != nil {
					break
				}
				if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" && strings.HasSuffix(attr(se, "Type"), "/notesSlide") {
					if nb, _ := readPart(zr, resolveTarget(path0(sp), attr(se, "Target")), false); nb != nil {
						ns := parseSlideXML(nb, true)
						for _, it := range ns.items {
							if t := strings.TrimSpace(runsText0(it.Runs)); t != "" {
								s.notes = append(s.notes, t)
							}
						}
					}
				}
			}
		}
		if d.bud.truncated {
			skipped = true
			break
		}
		d.flushSlide(i+1, s)
	}
	if skipped {
		d.note("The deck is very large; this is the start of it.")
	}
	d.note("Text, tables and speaker notes only: pictures, charts and shapes are not shown.")
	return nil
}

func path0(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}
func baseName0(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

func runsText0(rs []run) string {
	var sb strings.Builder
	for _, r := range rs {
		sb.WriteString(r.T)
	}
	return sb.String()
}

// parseSlideXML reads one slide (or notes page). Placeholders titled "title" give the slide title; other
// placeholders are body text (bullets); free text boxes are plain paragraphs.
func parseSlideXML(b []byte, notes bool) *slideOut {
	s := &slideOut{}
	dec := newDec(b)
	var (
		phType         string
		hasPh, inSp    bool
		inPara, inT    bool
		lvl            int
		bullet         bool
		sb             strings.Builder
		inTbl          bool
		tblRows        [][]string
		tblRow         []string
		inCellText     bool
		cellParas      []string
		titleParts     []string
		spDepth        int
		noBullet       bool
		shapePlainText bool
	)
	endPara := func() {
		txt := strings.TrimSpace(sb.String())
		sb.Reset()
		inPara = false
		if txt == "" {
			return
		}
		if inTbl && inCellText {
			cellParas = append(cellParas, txt)
			return
		}
		switch {
		case hasPh && (phType == "title" || phType == "ctrTitle"):
			titleParts = append(titleParts, txt)
		case hasPh && (phType == "sldNum" || phType == "ftr" || phType == "dt" || phType == "hdr" || phType == "sldImg"):
		case notes && !(hasPh && phType == "body"):
		case hasPh && phType != "subTitle" && !noBullet || bullet:
			s.items = append(s.items, block{K: "li", L: min(lvl, 6), Runs: []run{{T: txt}}})
		default:
			s.items = append(s.items, block{K: "p", Runs: []run{{T: txt}}})
		}
	}
	_ = shapePlainText
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sp":
				inSp, hasPh, phType, spDepth = true, false, "", spDepth+1
			case "ph":
				if inSp {
					hasPh, phType = true, attr(t, "type")
					if phType == "" {
						phType = "body"
					}
				}
			case "tbl":
				inTbl, tblRows = true, nil
			case "tr":
				tblRow = nil
			case "tc":
				inCellText, cellParas = true, nil
			case "p":
				inPara, lvl, bullet, noBullet = true, 0, false, false
				sb.Reset()
			case "pPr":
				if inPara {
					lvl = atoi(attr(t, "lvl"))
				}
			case "buNone":
				noBullet = true
			case "buChar", "buAutoNum":
				bullet = true
			case "t":
				inT = true
			case "br":
				if inPara {
					sb.WriteByte(' ')
				}
			}
		case xml.CharData:
			if inT && inPara {
				sb.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				if inPara {
					endPara()
				}
			case "tc":
				tblRow = append(tblRow, strings.Join(cellParas, " "))
				inCellText = false
			case "tr":
				tblRows = append(tblRows, tblRow)
			case "tbl":
				if len(tblRows) > 0 {
					s.items = append(s.items, slideTable(tblRows))
				}
				inTbl = false
			case "sp":
				spDepth--
				if spDepth <= 0 {
					inSp, hasPh, phType = false, false, ""
				}
			}
		}
	}
	s.title = strings.Join(titleParts, " ")
	return s
}

// ---------- ODP ----------

func parseOdp(p string, d *docBuilder) error {
	content, _, err := odfParts(p)
	if err != nil {
		return err
	}
	dec := newDec(content)
	var (
		cur        *slideOut
		n          int
		class      string
		boxClass   bool // the class came from an OpenOffice.org 1.x text box, so it ends with that box
		inNotes    bool
		listDepth  int
		inP        bool
		sb         strings.Builder
		inTbl      bool
		tblRows    [][]string
		tblRow     []string
		cellParas  []string
		inTblCell  bool
		titleParts []string
	)
	flush := func() {
		if cur == nil {
			return
		}
		cur.title = strings.Join(titleParts, " ")
		titleParts = nil
		if !d.bud.truncated && n <= slideMax {
			d.flushSlide(n, cur)
		}
		cur = nil
	}
	endPara := func() {
		txt := strings.TrimSpace(sb.String())
		sb.Reset()
		inP = false
		if txt == "" || cur == nil {
			return
		}
		switch {
		case inTblCell:
			cellParas = append(cellParas, txt)
		case inNotes:
			cur.notes = append(cur.notes, txt)
		case class == "title":
			titleParts = append(titleParts, txt)
		case class == "page-number" || class == "footer" || class == "date-time" || class == "header":
		case listDepth > 0:
			cur.items = append(cur.items, block{K: "li", L: min(listDepth-1, 6), Runs: []run{{T: txt}}})
		case class == "outline":
			cur.items = append(cur.items, block{K: "li", Runs: []run{{T: txt}}})
		default:
			cur.items = append(cur.items, block{K: "p", Runs: []run{{T: txt}}})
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
			case "page":
				if t.Name.Space != "" && attr(t, "master-page-name") != "" || attr(t, "name") != "" {
					flush()
					n++
					cur = &slideOut{}
				}
			case "notes":
				inNotes = true
			case "frame":
				class = attr(t, "class")
			case "text-box": // OpenOffice.org 1.x puts the class on the text box itself (ODF puts it on the frame)
				if c := attr(t, "class"); c != "" {
					class, boxClass = c, true
				}
			case "list", "ordered-list", "unordered-list":
				listDepth++
			case "table":
				inTbl, tblRows = true, nil
			case "table-row":
				tblRow = nil
			case "table-cell":
				inTblCell, cellParas = true, nil
			case "p", "h":
				inP = true
				sb.Reset()
			case "s":
				if inP {
					sb.WriteString(strings.Repeat(" ", min(max(atoi(attr(t, "c")), 1), 50)))
				}
			case "line-break":
				if inP {
					sb.WriteByte(' ')
				}
			}
		case xml.CharData:
			if inP {
				sb.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p", "h":
				if inP {
					endPara()
				}
			case "list", "ordered-list", "unordered-list":
				listDepth = max(listDepth-1, 0)
			case "frame":
				class = ""
			case "text-box":
				if boxClass {
					class, boxClass = "", false
				}
			case "notes":
				inNotes = false
			case "table-cell":
				tblRow = append(tblRow, strings.Join(cellParas, " "))
				inTblCell = false
			case "table-row":
				if inTbl {
					tblRows = append(tblRows, tblRow)
				}
			case "table":
				if inTbl && cur != nil && len(tblRows) > 0 {
					cur.items = append(cur.items, slideTable(tblRows))
				}
				inTbl = false
			}
		}
	}
	flush()
	if n == 0 {
		return errors.New("this presentation has no slides")
	}
	if n > slideMax {
		d.note("Only the first " + strconv.Itoa(slideMax) + " slides are shown.")
	}
	d.note("Text, tables and speaker notes only: pictures, charts and shapes are not shown.")
	return nil
}

var _ = sort.Strings
