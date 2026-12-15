package main

import (
	"strings"
	"testing"
	"time"
)

func TestNamePromptFinalName(t *testing.T) {
	day := dateStamp(time.Now())
	cases := []struct {
		np   namePrompt
		want string
	}{
		{namePrompt{kind: "folder", text: "Trip", date: true}, "Trip_" + day},
		{namePrompt{kind: "folder", text: "Trip"}, "Trip"},
		{namePrompt{kind: "file", text: "notes", extIdx: 1, date: true}, "notes_" + day + ".md"},
		{namePrompt{kind: "file", text: "draft", extIdx: len(extChoices), extText: ".rtf"}, "draft.rtf"},
		{namePrompt{kind: "playlist", text: "MyMix", fixedExt: "m3u", date: true}, "MyMix_" + day + ".m3u"},
		{namePrompt{kind: "rename", text: "report.txt", date: true}, "report_" + day + ".txt"},
		{namePrompt{kind: "rename", text: "Pics.v2", isDir: true, date: true}, "Pics.v2_" + day},
		{namePrompt{kind: "rename", text: ".bashrc", date: false}, ".bashrc"},
	}
	for _, c := range cases {
		if got := c.np.final(); got != c.want {
			t.Errorf("%s %q: got %q want %q", c.np.kind, c.np.text, got, c.want)
		}
	}
	if !strings.HasPrefix(extChoices[0][0], "txt") || len(extChoices) != 10 {
		t.Error("the file type list changed unexpectedly")
	}
}

func TestNamePromptFocusOrder(t *testing.T) {
	np := &namePrompt{kind: "folder"}
	var seen []int
	for i := 0; i < 5; i++ {
		seen = append(seen, np.focus)
		np.step(1)
	}
	if want := []int{fName, fDate, fOK, fCancel, fName}; !equalInts(seen, want) {
		t.Fatalf("folder order %v want %v", seen, want)
	}
	nf := &namePrompt{kind: "file"}
	nf.step(-1)
	if nf.focus != fCancel {
		t.Fatalf("Shift+Tab from the name should reach Cancel, got %d", nf.focus)
	}
	nf.focus = fName
	nf.step(1)
	if nf.focus != fType {
		t.Fatal("a new file has the type list after the name")
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestNameEditing(t *testing.T) {
	// renaming a file: typing replaces the name but keeps the extension, and later letters go before it
	np := &namePrompt{kind: "rename", text: "report.txt", stemLen: 6, fresh: true}
	for _, r := range "summary" {
		np.insert(r)
	}
	if np.text != "summary.txt" || np.cur != 7 {
		t.Fatalf("got %q cursor %d", np.text, np.cur)
	}
	np.del(true)
	if np.text != "summar.txt" {
		t.Fatalf("backspace: %q", np.text)
	}
	np.moveTo(0)
	np.del(false)
	if np.text != "ummar.txt" {
		t.Fatalf("delete: %q", np.text)
	}
	// a new folder's suggested name is replaced whole
	nf := &namePrompt{kind: "folder", text: "New folder", fresh: true}
	nf.insert('A')
	nf.insert('é')
	if nf.text != "Aé" {
		t.Fatalf("got %q", nf.text)
	}
	// Backspace on a selected suggestion clears the selection only
	r := &namePrompt{kind: "rename", text: "a.md", stemLen: 1, fresh: true}
	r.del(true)
	if r.text != ".md" || r.fresh {
		t.Fatalf("got %q fresh=%v", r.text, r.fresh)
	}
}

func TestNamePromptPaste(t *testing.T) {
	np := &namePrompt{kind: "connect", focus: fName}
	np.paste("  ftps.cs.brown.edu \n second line")
	if np.text != "ftps.cs.brown.edu" || np.cur != len("ftps.cs.brown.edu") {
		t.Fatalf("%q %d", np.text, np.cur)
	}
	pw := &namePrompt{kind: "password", focus: fName}
	pw.paste(" pass\tword ") // a password keeps its spaces; control characters are dropped
	if pw.text != " password " {
		t.Fatalf("%q", pw.text)
	}
}
