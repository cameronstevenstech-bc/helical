// Command winicon writes Windows resource files (.syso) that give Helical's programs their icon in Explorer, on a
// pinned taskbar button and on the setup program. Go links a .syso named *_windows_<arch>.syso automatically when
// building for that system, so nothing else in the build changes.
//
// Run from the repository root after changing packaging/icons:
//
//	go run ./packaging/winicon
//
// It reads packaging/icons/<n>.png (16 to 256 pixels; PNG-compressed icon images, which Windows has read since
// Vista) and writes rsrc_windows_amd64.syso and rsrc_windows_arm64.syso into the root, native/ and installer/.
// Standard library only. The file is a COFF object with one .rsrc section: a resource directory holding one
// RT_GROUP_ICON (ID 1) and an RT_ICON per size, each image's address fixed by an ADDR32NB relocation.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	langUS      = 0x0409 // English (United States), as resource compilers write by default
)

type arch struct {
	name    string
	machine uint16
	reloc   uint16 // the ADDR32NB relocation type for this machine
}

var arches = []arch{
	{"amd64", 0x8664, 0x0003}, // IMAGE_FILE_MACHINE_AMD64, IMAGE_REL_AMD64_ADDR32NB
	{"arm64", 0xAA64, 0x0002}, // IMAGE_FILE_MACHINE_ARM64, IMAGE_REL_ARM64_ADDR32NB
}

type icon struct {
	size int
	png  []byte
}

func main() {
	icons, err := readIcons("packaging/icons")
	if err != nil {
		fmt.Fprintln(os.Stderr, "winicon:", err)
		os.Exit(1)
	}
	for _, dir := range []string{".", "native", "installer"} {
		for _, a := range arches {
			out := filepath.Join(dir, "rsrc_windows_"+a.name+".syso")
			if err := os.WriteFile(out, syso(icons, a), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "winicon:", err)
				os.Exit(1)
			}
			fmt.Println("wrote", out)
		}
	}
}

// readIcons loads the square PNGs named by their size, smallest first.
func readIcons(dir string) ([]icon, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []icon
	for _, e := range ents {
		n, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".png"))
		if err != nil || !strings.HasSuffix(e.Name(), ".png") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("%s: %v", e.Name(), err)
		}
		if cfg.Width != n || cfg.Height != n || n < 16 || n > 256 {
			return nil, fmt.Errorf("%s: must be %dx%d (16 to 256), is %dx%d", e.Name(), n, n, cfg.Width, cfg.Height)
		}
		out = append(out, icon{n, b})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no icons in %s", dir)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].size < out[j].size })
	return out, nil
}

// syso builds the COFF object.
func syso(icons []icon, a arch) []byte {
	le := binary.LittleEndian
	// --- the resource data, laid out as: directories, data entries, then the data itself ---
	type leaf struct {
		typ, id uint16
		data    []byte
	}
	var leaves []leaf
	for i, ic := range icons {
		leaves = append(leaves, leaf{rtIcon, uint16(i + 1), ic.png})
	}
	var grp bytes.Buffer // GRPICONDIR
	binary.Write(&grp, le, [3]uint16{0, 1, uint16(len(icons))})
	for i, ic := range icons {
		wh := uint8(ic.size)
		if ic.size == 256 {
			wh = 0 // 0 means 256
		}
		binary.Write(&grp, le, struct {
			W, H, Colors, Reserved uint8
			Planes, BitCount       uint16
			Bytes                  uint32
			ID                     uint16
		}{wh, wh, 0, 0, 1, 32, uint32(len(ic.png)), uint16(i + 1)})
	}
	leaves = append(leaves, leaf{rtGroupIcon, 1, grp.Bytes()})

	types := []uint16{rtIcon, rtGroupIcon} // ascending, as the format requires
	byType := map[uint16][]leaf{}
	for _, l := range leaves {
		byType[l.typ] = append(byType[l.typ], l)
	}
	const dirSize, entSize, dataEntSize = 16, 8, 16
	// sizes of each part
	off := dirSize + entSize*len(types) // root
	typeDirOff := map[uint16]int{}
	for _, t := range types {
		typeDirOff[t] = off
		off += dirSize + entSize*len(byType[t])
	}
	nameDirOff := map[[2]uint16]int{}
	for _, t := range types {
		for _, l := range byType[t] {
			nameDirOff[[2]uint16{t, l.id}] = off
			off += dirSize + entSize // one language
		}
	}
	dataEntOff := map[[2]uint16]int{}
	for _, t := range types {
		for _, l := range byType[t] {
			dataEntOff[[2]uint16{t, l.id}] = off
			off += dataEntSize
		}
	}
	dataOff := map[[2]uint16]int{}
	for _, t := range types {
		for _, l := range byType[t] {
			off = (off + 7) &^ 7
			dataOff[[2]uint16{t, l.id}] = off
			off += len(l.data)
		}
	}
	sec := make([]byte, (off+3)&^3)
	dir := func(at, ids int) {
		le.PutUint16(sec[at+14:], uint16(ids)) // NumberOfIdEntries; the rest stays zero
	}
	entry := func(at int, id uint32, target int, subdir bool) {
		le.PutUint32(sec[at:], id)
		v := uint32(target)
		if subdir {
			v |= 0x80000000
		}
		le.PutUint32(sec[at+4:], v)
	}
	dir(0, len(types))
	var relocs []uint32 // offsets of the data entries' address fields
	for i, t := range types {
		entry(dirSize+entSize*i, uint32(t), typeDirOff[t], true)
		td := typeDirOff[t]
		dir(td, len(byType[t]))
		for j, l := range byType[t] {
			k := [2]uint16{t, l.id}
			entry(td+dirSize+entSize*j, uint32(l.id), nameDirOff[k], true)
			nd := nameDirOff[k]
			dir(nd, 1)
			entry(nd+dirSize, langUS, dataEntOff[k], false)
			de := dataEntOff[k]
			le.PutUint32(sec[de:], uint32(dataOff[k])) // relative to the section; the relocation makes it an RVA
			le.PutUint32(sec[de+4:], uint32(len(l.data)))
			relocs = append(relocs, uint32(de))
			copy(sec[dataOff[k]:], l.data)
		}
	}

	// --- the COFF object: header, one section header, the section, its relocations, one symbol, string table ---
	var out bytes.Buffer
	const hdr, secHdr = 20, 40
	rawAt := hdr + secHdr
	relAt := rawAt + len(sec)
	symAt := relAt + 10*len(relocs)
	binary.Write(&out, le, struct {
		Machine              uint16
		NumberOfSections     uint16
		TimeDateStamp        uint32
		PointerToSymbolTable uint32
		NumberOfSymbols      uint32
		SizeOfOptionalHeader uint16
		Characteristics      uint16
	}{a.machine, 1, 0, uint32(symAt), 1, 0, 0})
	var name [8]byte
	copy(name[:], ".rsrc")
	binary.Write(&out, le, struct {
		Name                 [8]byte
		VirtualSize          uint32
		VirtualAddress       uint32
		SizeOfRawData        uint32
		PointerToRawData     uint32
		PointerToRelocations uint32
		PointerToLinenumbers uint32
		NumberOfRelocations  uint16
		NumberOfLinenumbers  uint16
		Characteristics      uint32
	}{name, 0, 0, uint32(len(sec)), uint32(rawAt), uint32(relAt), 0, uint16(len(relocs)), 0, 0x40000040})
	out.Write(sec)
	for _, r := range relocs {
		binary.Write(&out, le, struct {
			VirtualAddress   uint32
			SymbolTableIndex uint32
			Type             uint16
		}{r, 0, a.reloc})
	}
	binary.Write(&out, le, struct {
		Name          [8]byte
		Value         uint32
		SectionNumber int16
		Type          uint16
		StorageClass  uint8
		NumberOfAux   uint8
	}{name, 0, 1, 0, 3, 0}) // .rsrc, static
	binary.Write(&out, le, uint32(4)) // empty string table
	return out.Bytes()
}
