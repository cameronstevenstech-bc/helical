package main

// Base databases (.odb, LibreOffice and OpenOffice Base): the preview lists what the file holds: where the data
// lives, then the names of its tables, queries, forms and reports. Table contents are not read. Standard library only.

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"regexp"
	"sort"
	"strings"
)

// reHSQLTable finds the tables in an embedded HSQLDB database's script ("CREATE CACHED TABLE PUBLIC."Name"(...").
var reHSQLTable = regexp.MustCompile(`^CREATE (?:CACHED |MEMORY |TEXT |TEMP )*TABLE (?:"?PUBLIC"?\.)?"?([^"(]+?)"?\s*\(`)

func parseOdb(p string, d *docBuilder) error {
	zr, err := openZip(p)
	if err != nil {
		return err
	}
	defer zr.Close()
	content, err := readPart(zr, "content.xml", true)
	if err != nil {
		return err
	}
	var (
		source                  string
		tables, queries         []string
		forms, reports          []string
		inForms, inReports      bool
		inTables, inQueriesList bool
	)
	seen := map[string]bool{}
	addTable := func(n string) {
		if n = strings.TrimSpace(n); n != "" && !seen[n] {
			seen[n] = true
			tables = append(tables, n)
		}
	}
	dec := newDec(content)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "connection-resource":
				source = attr(t, "href")
			case "file-based-database": // a folder or file of CSV, dBase, spreadsheet… data
				source = "file:" + attr(t, "media-type") + "|" + attr(t, "href")
			case "forms":
				inForms = true
			case "reports":
				inReports = true
			case "table-representations":
				inTables = true
			case "queries":
				inQueriesList = true
			case "table-representation":
				if inTables {
					addTable(attr(t, "name"))
				}
			case "query":
				if inQueriesList {
					queries = append(queries, attr(t, "name"))
				}
			case "component": // forms and reports, also those inside folders
				switch {
				case inForms:
					forms = append(forms, attr(t, "name"))
				case inReports:
					reports = append(reports, attr(t, "name"))
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "forms":
				inForms = false
			case "reports":
				inReports = false
			case "table-representations":
				inTables = false
			case "queries":
				inQueriesList = false
			}
		}
	}
	// An embedded HSQLDB database keeps its tables in database/script.
	if script, _ := readPart(zr, "database/script", false); len(script) > 0 {
		sc := bufio.NewScanner(bytes.NewReader(script))
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		for sc.Scan() {
			if m := reHSQLTable.FindStringSubmatch(sc.Text()); m != nil {
				addTable(m[1])
			}
		}
	}
	d.emit(para("h", 1, []run{{T: "Database"}}))
	d.emit(para("p", 0, []run{{T: "Data: " + odbSource(source)}}))
	section := func(title string, names []string) {
		d.emit(para("h", 2, []run{{T: title}}))
		if len(names) == 0 {
			none := "None"
			if title == "Tables" {
				switch {
				case strings.Contains(source, "embedded:firebird"):
					none = "Not listed: a Firebird database keeps its tables in its own format."
				case !strings.Contains(source, "embedded:"):
					none = "Not listed: the tables are in the data source, not in this file."
				}
			}
			d.emit(para("p", 0, []run{{T: none, I: true}}))
			return
		}
		sort.Strings(names)
		for _, n := range names {
			d.emit(block{K: "li", Runs: []run{{T: n}}})
		}
	}
	section("Tables", tables)
	section("Queries", queries)
	section("Forms", forms)
	section("Reports", reports)
	d.note("The names of what the database holds are shown; table contents are not read.")
	return nil
}

// odbSource says in words where a Base file's data lives.
func odbSource(href string) string {
	h := strings.ToLower(href)
	if strings.HasPrefix(href, "file:") { // from file-based-database: "file:<media type>|<location>"
		mt, loc, _ := strings.Cut(strings.TrimPrefix(href, "file:"), "|")
		kind := map[string]string{
			"text/csv": "CSV files", "application/dbase": "dBase files",
			"application/vnd.oasis.opendocument.spreadsheet": "a spreadsheet",
			"application/msaccess":                           "a Microsoft Access file",
		}[mt]
		if kind == "" {
			kind = "files"
		}
		return kind + " at " + loc + " (outside this file)"
	}
	switch {
	case strings.Contains(h, "embedded:hsqldb"):
		return "inside this file (HSQLDB)"
	case strings.Contains(h, "embedded:firebird"):
		return "inside this file (Firebird)"
	case strings.HasPrefix(h, "sdbc:mysql"), strings.HasPrefix(h, "sdbc:mysqlc"):
		return "a MySQL or MariaDB server"
	case strings.HasPrefix(h, "sdbc:postgresql"):
		return "a PostgreSQL server"
	case strings.HasPrefix(h, "sdbc:odbc"):
		return "an ODBC data source"
	case strings.HasPrefix(h, "jdbc"):
		return "a JDBC data source"
	case strings.HasPrefix(h, "sdbc:dbase"), strings.HasPrefix(h, "sdbc:flat"), strings.HasPrefix(h, "sdbc:calc"):
		return "files outside this database (" + href + ")"
	case strings.HasPrefix(h, "sdbc:address"):
		return "an address book"
	case h == "":
		return "not stated"
	}
	return href
}

// parseFormula shows a LibreOffice Math formula (.odf, and .sxm from OpenOffice.org 1.x) as text: the formula as it
// was typed (the StarMath annotation LibreOffice saves with it), or else the MathML's symbols in order.
func parseFormula(p string, d *docBuilder) error {
	content, _, err := odfParts(p)
	if err != nil {
		return err
	}
	var (
		typed, inAnn bool
		ann, plain   strings.Builder
	)
	dec := newDec(content)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "annotation" && strings.HasPrefix(strings.ToLower(attr(t, "encoding")), "starmath") {
				inAnn, typed = true, true
			}
		case xml.EndElement:
			if t.Name.Local == "annotation" {
				inAnn = false
			}
		case xml.CharData:
			if inAnn {
				ann.Write(t)
			} else if s := strings.TrimSpace(string(t)); s != "" {
				plain.WriteString(s + " ")
			}
		}
	}
	text := strings.TrimSpace(plain.String())
	if typed && strings.TrimSpace(ann.String()) != "" {
		text = strings.TrimSpace(ann.String())
	}
	d.emit(para("h", 1, []run{{T: "Formula"}}))
	if text == "" {
		d.emit(para("p", 0, []run{{T: "This formula is empty.", I: true}}))
		return nil
	}
	d.emit(block{K: "code", Text: text})
	if typed {
		d.note("The formula is shown as typed in LibreOffice Math.")
	} else {
		d.note("The formula's symbols are shown in order, without layout.")
	}
	return nil
}
