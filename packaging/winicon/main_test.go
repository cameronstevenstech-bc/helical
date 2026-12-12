package main

import (
	"bytes"
	"debug/pe"
	"testing"
)

// The generated file must read back as a COFF object with one .rsrc section, one relocation per image plus one for
// the group, and the icon images inside it unchanged.
func TestSysoReadsBack(t *testing.T) {
	icons, err := readIcons("../icons")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range arches {
		b := syso(icons, a)
		f, err := pe.NewFile(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", a.name, err)
		}
		if f.Machine != a.machine || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
			t.Fatalf("%s: machine %#x, sections %d", a.name, f.Machine, len(f.Sections))
		}
		if n := len(f.Sections[0].Relocs); n != len(icons)+1 {
			t.Fatalf("%s: %d relocations, want %d", a.name, n, len(icons)+1)
		}
		data, _ := f.Sections[0].Data()
		for _, ic := range icons {
			if !bytes.Contains(data, ic.png) {
				t.Fatalf("%s: the %d px image is missing", a.name, ic.size)
			}
		}
	}
}
