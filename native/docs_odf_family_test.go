package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zipFile writes a zip with the given parts (in order; "mimetype" first, as OpenDocument files have it).
func zipFile(t *testing.T, path string, parts ...[2]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		w, _ := zw.Create(p[0])
		w.Write([]byte(p[1]))
	}
	zw.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func flatText(r *docResp) string {
	var parts []string
	for _, b := range r.Blocks {
		s := b.K + ":" + runsText(b.Runs) + b.Text
		if b.K == "li" && b.Ord {
			s = "ol:" + runsText(b.Runs)
		}
		if b.K == "table" {
			s = "table"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "|")
}

const ooo1NS = `xmlns:office="http://openoffice.org/2000/office" xmlns:text="http://openoffice.org/2000/text" ` +
	`xmlns:table="http://openoffice.org/2000/table" xmlns:draw="http://openoffice.org/2000/drawing" ` +
	`xmlns:presentation="http://openoffice.org/2000/presentation"`

func TestOpenOffice1Formats(t *testing.T) {
	dir := t.TempDir()
	doc := func(class, body string) string {
		return `<?xml version="1.0"?><!DOCTYPE office:document-content PUBLIC "-//OpenOffice.org//DTD OfficeDocument 1.0//EN" "office.dtd">` +
			`<office:document-content ` + ooo1NS + ` office:class="` + class + `"><office:body>` + body + `</office:body></office:document-content>`
	}
	sxw := filepath.Join(dir, "a.sxw")
	zipFile(t, sxw, [2]string{"mimetype", "application/vnd.sun.xml.writer"}, [2]string{"content.xml", doc("text",
		`<text:h text:level="1">Trip</text:h><text:p>Three days.</text:p>`+
			`<text:ordered-list><text:list-item><text:p>One</text:p></text:list-item></text:ordered-list>`+
			`<text:unordered-list><text:list-item><text:p>Map</text:p></text:list-item></text:unordered-list>`)})
	if r, msg := loadDoc(sxw, "sxw"); r == nil || flatText(r) != "h:Trip|p:Three days.|ol:One|li:Map" {
		t.Fatalf("sxw: %v %q", r, msg)
	}
	sxc := filepath.Join(dir, "a.sxc")
	zipFile(t, sxc, [2]string{"mimetype", "application/vnd.sun.xml.calc"}, [2]string{"content.xml", doc("spreadsheet",
		`<table:table table:name="Costs"><table:table-row><table:table-cell table:value-type="string"><text:p>Fuel</text:p></table:table-cell>`+
			`<table:table-cell table:value-type="float" table:value="120"><text:p>120</text:p></table:table-cell></table:table-row></table:table>`)})
	if r, msg := loadDoc(sxc, "sxc"); r == nil || !strings.Contains(flatText(r), "table") {
		t.Fatalf("sxc: %v %q", r, msg)
	}
	sxi := filepath.Join(dir, "a.sxi")
	zipFile(t, sxi, [2]string{"mimetype", "application/vnd.sun.xml.impress"}, [2]string{"content.xml", doc("presentation",
		`<draw:page draw:name="p1"><draw:text-box presentation:class="title"><text:p>Roadmap</text:p></draw:text-box>`+
			`<draw:text-box presentation:class="outline"><text:unordered-list><text:list-item><text:p>FTPS</text:p></text:list-item></text:unordered-list></draw:text-box></draw:page>`)})
	if r, msg := loadDoc(sxi, "sxi"); r == nil || flatText(r) != "h:1. Roadmap|li:FTPS" {
		t.Fatalf("sxi: %v %q", r, msg)
	}
}

func TestFlatOpenDocument(t *testing.T) {
	dir := t.TempDir()
	fodt := filepath.Join(dir, "a.fodt")
	os.WriteFile(fodt, []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" `+
		`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" office:mimetype="application/vnd.oasis.opendocument.text">`+
		`<office:body><office:text><text:h text:outline-level="1">Notes</text:h><text:p>Hello</text:p></office:text></office:body></office:document>`), 0o644)
	if r, msg := loadDoc(fodt, "fodt"); r == nil || !strings.Contains(flatText(r), "Notes") || !strings.Contains(flatText(r), "p:Hello") {
		t.Fatalf("fodt: %v %q", r, msg)
	}
	bad := filepath.Join(dir, "b.fodt")
	os.WriteFile(bad, []byte("just some text"), 0o644)
	if r, msg := loadDoc(bad, "fodt"); r != nil || msg == "" {
		t.Fatal("a file that is not OpenDocument should be refused with a message")
	}
}

func TestBaseDatabase(t *testing.T) {
	dir := t.TempDir()
	db := func(conn, more string) string {
		return `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:db="urn:oasis:names:tc:opendocument:xmlns:database:1.0" ` +
			`xmlns:xlink="http://www.w3.org/1999/xlink"><office:body><office:database><db:data-source><db:connection-data>` + conn +
			`</db:connection-data></db:data-source>` + more + `</office:database></office:body></office:document-content>`
	}
	// embedded HSQLDB: tables come from the script
	h := filepath.Join(dir, "h.odb")
	zipFile(t, h, [2]string{"mimetype", "application/vnd.oasis.opendocument.base"},
		[2]string{"content.xml", db(`<db:connection-resource xlink:href="sdbc:embedded:hsqldb"/>`,
			`<db:forms><db:component db:name="Trip form"/></db:forms><db:queries><db:query db:name="Long trips" db:command="SELECT 1"/></db:queries>`)},
		[2]string{"database/script", "CREATE SCHEMA PUBLIC AUTHORIZATION DBA\nCREATE CACHED TABLE \"Trips\"(\"ID\" INTEGER NOT NULL PRIMARY KEY)\nCREATE CACHED TABLE PUBLIC.\"Gear\"(\"ID\" INTEGER)\n"})
	r, msg := loadDoc(h, "odb")
	if r == nil {
		t.Fatal(msg)
	}
	got := flatText(r)
	for _, want := range []string{"inside this file (HSQLDB)", "li:Gear", "li:Trips", "li:Long trips", "li:Trip form"} {
		if !strings.Contains(got, want) {
			t.Errorf("hsqldb odb: missing %q in %s", want, got)
		}
	}
	// embedded Firebird: tables are said not to be listed; a CSV folder: the location is named
	f := filepath.Join(dir, "f.odb")
	zipFile(t, f, [2]string{"mimetype", "application/vnd.oasis.opendocument.base"},
		[2]string{"content.xml", db(`<db:connection-resource xlink:href="sdbc:embedded:firebird"/>`, "")})
	if r, _ := loadDoc(f, "odb"); r == nil || !strings.Contains(flatText(r), "Firebird database keeps its tables") {
		t.Errorf("firebird odb: %v", r)
	}
	c := filepath.Join(dir, "c.odb")
	zipFile(t, c, [2]string{"mimetype", "application/vnd.oasis.opendocument.base"},
		[2]string{"content.xml", db(`<db:database-description><db:file-based-database xlink:href="../data/" db:media-type="text/csv"/></db:database-description>`, "")})
	if r, _ := loadDoc(c, "odb"); r == nil || !strings.Contains(flatText(r), "CSV files at ../data/") {
		t.Errorf("csv odb: %v", r)
	}
}

func TestFormula(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "e.odf")
	zipFile(t, p, [2]string{"mimetype", "application/vnd.oasis.opendocument.formula"}, [2]string{"content.xml",
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><semantics><mrow><mi>E</mi><mo>=</mo></mrow>` +
			`<annotation encoding="StarMath 5.0">E = m c^2</annotation></semantics></math>`})
	if r, msg := loadDoc(p, "odf"); r == nil || flatText(r) != "h:Formula|code:E = m c^2" {
		t.Fatalf("formula: %v %q", r, msg)
	}
	q := filepath.Join(dir, "plain.odf")
	zipFile(t, q, [2]string{"mimetype", "application/vnd.oasis.opendocument.formula"}, [2]string{"content.xml",
		`<math xmlns="http://www.w3.org/1998/Math/MathML"><mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow></math>`})
	if r, _ := loadDoc(q, "odf"); r == nil || flatText(r) != "h:Formula|code:a + b" {
		t.Fatalf("formula without annotation: %v", r)
	}
}
