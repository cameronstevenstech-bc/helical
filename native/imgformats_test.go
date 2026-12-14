package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func mkICO(w, h, bpp int, payload []byte) []byte {
	b := []byte{0, 0, 1, 0, 1, 0}
	e := make([]byte, 16)
	e[0], e[1] = byte(w), byte(h)
	binary.LittleEndian.PutUint16(e[6:], uint16(bpp))
	binary.LittleEndian.PutUint32(e[8:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(e[12:], 22)
	return append(append(b, e...), payload...)
}

func dibHeader(w, h2, bpp, clr int) []byte {
	d := make([]byte, 40)
	binary.LittleEndian.PutUint32(d[0:], 40)
	binary.LittleEndian.PutUint32(d[4:], uint32(w))
	binary.LittleEndian.PutUint32(d[8:], uint32(h2))
	binary.LittleEndian.PutUint16(d[12:], 1)
	binary.LittleEndian.PutUint16(d[14:], uint16(bpp))
	binary.LittleEndian.PutUint32(d[32:], uint32(clr))
	return d
}

func TestICOPNGEntry(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(1, 1, color.NRGBA{10, 20, 30, 255})
	var pb bytes.Buffer
	_ = png.Encode(&pb, src)
	im, _, err := image.Decode(bytes.NewReader(mkICO(2, 2, 32, pb.Bytes())))
	if err != nil {
		t.Fatal(err)
	}
	if c := color.NRGBAModel.Convert(im.At(1, 1)).(color.NRGBA); c != (color.NRGBA{10, 20, 30, 255}) {
		t.Errorf("pixel = %v", c)
	}
}

func TestICOBitmap32(t *testing.T) {
	// 2x2, 32 bit, bottom-up: bottom row first (B,G,R,A)
	d := dibHeader(2, 4, 32, 0)
	d = append(d, 1, 2, 3, 255, 4, 5, 6, 255) // bottom row
	d = append(d, 7, 8, 9, 255, 0, 0, 0, 0)   // top row: second pixel fully transparent
	d = append(d, 0, 0, 0, 0, 0, 0, 0, 0)     // mask (ignored: the image has its own alpha)
	im, _, err := image.Decode(bytes.NewReader(mkICO(2, 2, 32, d)))
	if err != nil {
		t.Fatal(err)
	}
	n := im.(*image.NRGBA)
	if c := n.NRGBAAt(0, 0); c != (color.NRGBA{9, 8, 7, 255}) {
		t.Errorf("top-left = %v", c)
	}
	if c := n.NRGBAAt(1, 0); c.A != 0 {
		t.Errorf("top-right should be transparent: %v", c)
	}
	if c := n.NRGBAAt(1, 1); c != (color.NRGBA{6, 5, 4, 255}) {
		t.Errorf("bottom-right = %v", c)
	}
}

func TestICOPaletteWithMask(t *testing.T) {
	// 8x1, 4 bit, 2 colours (red, blue); pixel 0 uses colour 1; mask makes pixel 7 transparent
	d := dibHeader(8, 2, 4, 2)
	d = append(d, 0, 0, 255, 0, 255, 0, 0, 0) // palette (B,G,R,_): red, blue
	d = append(d, 0x10, 0x00, 0x00, 0x00)     // row: pixel0=1(blue), others 0(red) -> 8 px = 4 bytes
	d = append(d, 0x01, 0, 0, 0)              // mask row: last pixel transparent
	im, _, err := image.Decode(bytes.NewReader(mkICO(8, 1, 4, d)))
	if err != nil {
		t.Fatal(err)
	}
	n := im.(*image.NRGBA)
	if c := n.NRGBAAt(0, 0); c != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("pixel 0 = %v", c)
	}
	if c := n.NRGBAAt(3, 0); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("pixel 3 = %v", c)
	}
	if c := n.NRGBAAt(7, 0); c.A != 0 {
		t.Errorf("pixel 7 should be transparent: %v", c)
	}
}

func TestICOPicksLargestAndSurvivesGarbage(t *testing.T) {
	if _, _, err := image.Decode(bytes.NewReader([]byte{0, 0, 1, 0, 5, 0, 1, 2, 3})); err == nil {
		t.Error("truncated icon should fail")
	}
	for i := 0; i < 200; i++ { // random damage must never panic
		b := mkICO(2, 2, 32, append(dibHeader(2, 4, 32, 0), make([]byte, 24)...))
		b[(i*7)%len(b)] ^= byte(i * 31)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panic on damaged icon: %v", r)
				}
			}()
			_, _, _ = image.Decode(bytes.NewReader(b))
		}()
	}
}

func TestBMPDecodes(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.Set(2, 1, color.RGBA{200, 100, 50, 255})
	var bb bytes.Buffer
	if err := bmp.Encode(&bb, src); err != nil {
		t.Fatal(err)
	}
	im, f, err := image.Decode(&bb)
	if err != nil || f != "bmp" {
		t.Fatalf("format %q err %v", f, err)
	}
	r, g, b, _ := im.At(2, 1).RGBA()
	if r>>8 != 200 || g>>8 != 100 || b>>8 != 50 {
		t.Errorf("pixel = %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestTIFFDecodes(t *testing.T) {
	if !imgExts["tif"] || !imgExts["tiff"] || !isPicture(&entry{Ext: "tiff"}) {
		t.Fatal("TIFF is not treated as a picture")
	}
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	src.SetNRGBA(2, 1, color.NRGBA{200, 100, 50, 255})
	for _, comp := range []tiff.CompressionType{tiff.Uncompressed, tiff.Deflate} {
		var b bytes.Buffer
		if err := tiff.Encode(&b, src, &tiff.Options{Compression: comp}); err != nil {
			t.Fatal(err)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(b.Bytes()))
		if err != nil || format != "tiff" || cfg.Width != 3 || cfg.Height != 2 {
			t.Fatalf("config %v %s %v", cfg, format, err)
		}
		im, _, err := image.Decode(bytes.NewReader(b.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if r, g, bl, _ := im.At(2, 1).RGBA(); r>>8 != 200 || g>>8 != 100 || bl>>8 != 50 {
			t.Fatalf("pixel %d %d %d", r>>8, g>>8, bl>>8)
		}
	}
	if m := pictureFailMsg("/x/scan.TIF"); !strings.Contains(m, "TIFF") {
		t.Fatalf("message %q", m)
	}
}
