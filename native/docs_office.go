package main

import (
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

// ---------- DOCX ----------

var reHeading = regexp.MustCompile(`^(?:heading|titre|überschrift)\s*([1-9])$`)

func headingLevel(styleID string, names map[string]string) int {
	id := strings.ToLower(styleID)
	name := names[styleID]
	for _, s := range []string{id, name} {
		if m := reHeading.FindStringSubmatch(s); m != nil {
			return atoi(m[1])
		}
	}
	if id == "title" || name == "title" {
		return 1
	}
	if id == "subtitle" || name == "subtitle" {
		return 2
	}
	return 0
}

func docxStyles(b []byte) map[string]string {
	names := map[string]string{}
	if b == nil {
		return names
	}
	dec := newDec(b)
	cur := ""
	for {
		tok, err := dec.Token()
		if err != nil {
			return names
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "style":
				cur = attr(se, "styleId")
			case "name":
				if cur != "" {
					names[cur] = strings.ToLower(attr(se, "val"))
				}
			}
		}
	}
}

type numKey struct{ n, l int }

// docxNumbering returns a function telling whether a (numId, level) is an ordered (numbered) list.
func docxNumbering(b []byte) func(num, lvl int) bool {
	absFmt := map[numKey]string{}
	numAbs := map[int]int{}
	if b != nil {
		dec := newDec(b)
		curAbs, curLvl, curNum := -1, 0, -1
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "abstractNum":
					curAbs = atoi(attr(t, "abstractNumId"))
				case "lvl":
					curLvl = atoi(attr(t, "ilvl"))
				case "numFmt":
					if curAbs >= 0 {
						absFmt[numKey{curAbs, curLvl}] = attr(t, "val")
					}
				case "num":
					curNum = atoi(attr(t, "numId"))
				case "abstractNumId":
					if curNum >= 0 {
						numAbs[curNum] = atoi(attr(t, "val"))
					}
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "abstractNum":
					curAbs = -1
				case "num":
					curNum = -1
				}
			}
		}
	}
	return func(num, lvl int) bool {
		f := absFmt[numKey{numAbs[num], lvl}]
		return f != "" && f != "bullet" && f != "none"
	}
}

func docxRels(b []byte) map[string]string {
	rels := map[string]string{}
	if b == nil {
		return rels
	}
	dec := newDec(b)
	for {
		tok, err := dec.Token()
		if err != nil {
			return rels
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Relationship" && attr(se, "TargetMode") == "External" {
			rels[attr(se, "Id")] = attr(se, "Target")
		}
	}
}

func onoff(se xml.StartElement) bool {
	switch strings.ToLower(attr(se, "val")) {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

func parseDocx(path string, d *docBuilder) error {
	zr, err := openZip(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	docXML, err := readPart(zr, "word/document.xml", true)
	if err != nil {
		return err
	}
	stylesXML, _ := readPart(zr, "word/styles.xml", false)
	numXML, _ := readPart(zr, "word/numbering.xml", false)
	relsXML, _ := readPart(zr, "word/_rels/document.xml.rels", false)
	names := docxStyles(stylesXML)
	ordered := docxNumbering(numXML)
	rels := docxRels(relsXML)

	dec := newDec(docXML)
	var (
		rb                     runBuf
		inP, inPPr, inRPr, inT bool
		runF                   fmtS
		curHref                string
		style                  string
		numID, ilvl            int
		hasNum                 bool
	)
	endPara := func() {
		runs := trimRuns(rb.take())
		defer func() { inP, style, numID, ilvl, hasNum = false, "", 0, 0, false }()
		if runsBlank(runs) {
			return
		}
		sid := strings.ToLower(style)
		switch lvl := headingLevel(style, names); {
		case lvl > 0:
			d.emit(para("h", lvl, runs))
		case hasNum && numID != 0:
			d.emit(block{K: "li", L: ilvl, Ord: ordered(numID, ilvl), Runs: runs})
		case strings.HasPrefix(sid, "listbullet"):
			d.emit(block{K: "li", L: 0, Runs: runs})
		case strings.HasPrefix(sid, "listnumber"):
			d.emit(block{K: "li", L: 0, Ord: true, Runs: runs})
		case sid == "quote" || sid == "intensequote":
			d.emit(para("quote", 0, runs))
		default:
			d.emit(para("p", 0, runs))
		}
	}
	for !d.bud.truncated {
		tok, err := dec.Token()
		if err != nil {
			if err != io.EOF {
				d.note("The document ended unexpectedly; this is as much as could be read.")
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				inP = true
				rb = runBuf{}
			case "pPr":
				inPPr = true
			case "pStyle":
				if inPPr {
					style = attr(t, "val")
				}
			case "numId":
				if inPPr {
					numID, hasNum = atoi(attr(t, "val")), true
				}
			case "ilvl":
				if inPPr {
					ilvl = atoi(attr(t, "val"))
				}
			case "r":
				runF = fmtS{href: curHref}
			case "rPr":
				inRPr = !inPPr
			case "b":
				if inRPr {
					runF.b = onoff(t)
				}
			case "i":
				if inRPr {
					runF.i = onoff(t)
				}
			case "u":
				if inRPr {
					runF.u = onoff(t)
				}
			case "strike", "dstrike":
				if inRPr {
					runF.s = onoff(t)
				}
			case "t":
				if inP {
					rb.set(runF)
					inT = true
				}
			case "tab":
				if inP && !inPPr {
					rb.set(runF)
					rb.add("\t")
				}
			case "br", "cr":
				if inP && attr(t, "type") != "page" {
					rb.set(runF)
					rb.add("\n")
				}
			case "noBreakHyphen":
				if inP {
					rb.set(runF)
					rb.add("-")
				}
			case "hyperlink":
				curHref = safeHref(rels[attr(t, "id")])
			case "tbl":
				d.startTable()
			case "drawing", "pict", "object":
				if inP {
					f := runF
					f.i = true
					rb.set(f)
					rb.add("[image]")
					d.note("Images, charts and drawings are not shown.")
				}
				dec.Skip()
			case "txbxContent", "Fallback", "instrText", "delText", "footnoteReference", "endnoteReference":
				if t.Name.Local == "txbxContent" {
					d.note("Text boxes are not shown.")
				}
				dec.Skip()
			}
		case xml.CharData:
			if inT {
				rb.add(string(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				endPara()
			case "pPr":
				inPPr = false
			case "rPr":
				inRPr = false
			case "hyperlink":
				curHref = ""
			case "tc":
				d.endCell()
			case "tr":
				d.endRow()
			case "tbl":
				d.endTable()
			}
		}
	}
	return nil
}

// ---------- ODT ----------

type odfStyles struct {
	text    map[string]fmtS
	ordered map[string]map[int]bool
}

func parseOdfStyles(data []byte, st *odfStyles) {
	if data == nil {
		return
	}
	dec := newDec(data)
	curStyle, curList := "", ""
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "style":
				curStyle = attr(t, "name")
			case "text-properties":
				if curStyle == "" {
					break
				}
				f := st.text[curStyle]
				if w := attr(t, "font-weight"); w == "bold" || atoi(w) >= 600 {
					f.b = true
				}
				if v := attr(t, "font-style"); v == "italic" || v == "oblique" {
					f.i = true
				}
				if v := attr(t, "text-underline-style"); v != "" && v != "none" {
					f.u = true
				}
				if v := attr(t, "text-line-through-style"); v != "" && v != "none" {
					f.s = true
				}
				st.text[curStyle] = f
			case "list-style":
				curList = attr(t, "name")
				if st.ordered[curList] == nil {
					st.ordered[curList] = map[int]bool{}
				}
			case "list-level-style-number":
				if curList != "" {
					st.ordered[curList][atoi(attr(t, "level"))] = true
				}
			case "list-level-style-bullet", "list-level-style-image":
				if curList != "" {
					st.ordered[curList][atoi(attr(t, "level"))] = false
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "style":
				curStyle = ""
			case "list-style":
				curList = ""
			}
		}
	}
}

var reWS = regexp.MustCompile(`[ \t\r\n]+`)

type odfList struct {
	style string
	first []bool // per open list item: next paragraph is the first one
	kind  string // OpenOffice.org 1.x names the kind in the element: "ordered-list" or "unordered-list"
}

func parseOdt(path string, d *docBuilder) error {
	content, stylesXML, err := odfParts(path)
	if err != nil {
		return err
	}
	st := &odfStyles{text: map[string]fmtS{}, ordered: map[string]map[int]bool{}}
	parseOdfStyles(stylesXML, st)
	parseOdfStyles(content, st)

	dec := newDec(content)
	var (
		rb     runBuf
		inPara bool
		kind   string
		level  int
		cur    fmtS
		fstack []fmtS
		lists  []*odfList
	)
	push := func(f fmtS) {
		fstack = append(fstack, cur)
		cur = f
		rb.set(cur)
	}
	pop := func() {
		if n := len(fstack); n > 0 {
			cur = fstack[n-1]
			fstack = fstack[:n-1]
			rb.set(cur)
		}
	}
	isOrdered := func(style string, lvl int) bool {
		if m, ok := st.ordered[style]; ok {
			if v, ok := m[lvl]; ok {
				return v
			}
			return m[1]
		}
		return strings.Contains(strings.ToLower(style), "num")
	}
	endPara := func() {
		runs := trimRuns(rb.take())
		inPara = false
		if runsBlank(runs) {
			return
		}
		if kind == "h" {
			if level < 1 {
				level = 1
			} else if level > 6 {
				level = 6
			}
			d.emit(para("h", level, runs))
			return
		}
		if n := len(lists); n > 0 {
			l := lists[n-1]
			if m := len(l.first); m > 0 && l.first[m-1] {
				l.first[m-1] = false
				ord := isOrdered(l.style, n)
				if l.kind != "list" {
					ord = l.kind == "ordered-list"
				}
				d.emit(block{K: "li", L: n - 1, Ord: ord, Runs: runs})
				return
			}
		}
		d.emit(para("p", 0, runs))
	}
	for !d.bud.truncated {
		tok, err := dec.Token()
		if err != nil {
			if err != io.EOF {
				d.note("The document ended unexpectedly; this is as much as could be read.")
			}
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "h", "p":
				inPara, kind = true, t.Name.Local
				level = atoi(attr(t, "outline-level"))
				rb, cur, fstack = runBuf{}, fmtS{}, nil
			case "span":
				f := cur
				sf := st.text[attr(t, "style-name")]
				f.b, f.i, f.u, f.s = f.b || sf.b, f.i || sf.i, f.u || sf.u, f.s || sf.s
				push(f)
			case "a":
				f := cur
				f.href = safeHref(attr(t, "href"))
				push(f)
			case "s":
				if inPara {
					n := atoi(attr(t, "c"))
					if n < 1 {
						n = 1
					} else if n > 100 {
						n = 100
					}
					rb.add(strings.Repeat(" ", n))
				}
			case "tab":
				if inPara {
					rb.add("\t")
				}
			case "line-break":
				if inPara {
					rb.add("\n")
				}
			case "frame", "image":
				if inPara {
					f := cur
					f.i = true
					rb.set(f)
					rb.add("[image]")
					rb.set(cur)
					d.note("Images, charts and drawings are not shown.")
				}
				dec.Skip()
			case "note", "tracked-changes", "annotation":
				dec.Skip()
			case "list", "ordered-list", "unordered-list":
				style := attr(t, "style-name")
				if style == "" && len(lists) > 0 {
					style = lists[len(lists)-1].style
				}
				lists = append(lists, &odfList{style: style, kind: t.Name.Local})
			case "list-item", "list-header":
				if n := len(lists); n > 0 {
					lists[n-1].first = append(lists[n-1].first, true)
				}
			case "table":
				d.startTable()
			}
		case xml.CharData:
			if inPara {
				rb.add(reWS.ReplaceAllString(string(t), " "))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "h", "p":
				endPara()
			case "span", "a":
				pop()
			case "list", "ordered-list", "unordered-list":
				if n := len(lists); n > 0 {
					lists = lists[:n-1]
				}
			case "list-item", "list-header":
				if n := len(lists); n > 0 {
					l := lists[n-1]
					if m := len(l.first); m > 0 {
						l.first = l.first[:m-1]
					}
				}
			case "table-cell", "covered-table-cell":
				d.endCell()
			case "table-row":
				d.endRow()
			case "table":
				d.endTable()
			}
		}
	}
	return nil
}
