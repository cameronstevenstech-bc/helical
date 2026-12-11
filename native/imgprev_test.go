package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeODG(t *testing.T, path string, thumb bool) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("mimetype")
	w.Write([]byte("application/vnd.oasis.opendocument.graphics"))
	if thumb {
		im := image.NewNRGBA(image.Rect(0, 0, 40, 30))
		im.Set(5, 5, color.NRGBA{255, 0, 0, 255})
		w, _ = zw.Create("Thumbnails/thumbnail.png")
		if err := png.Encode(w, im); err != nil {
			t.Fatal(err)
		}
	}
	zw.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestODFThumbnail(t *testing.T) {
	dir := t.TempDir()
	with, without := filepath.Join(dir, "a.odg"), filepath.Join(dir, "b.odg")
	writeODG(t, with, true)
	writeODG(t, without, false)
	im := odfThumbnail(with)
	if im == nil || im.Bounds().Dx() != 40 || im.Bounds().Dy() != 30 {
		t.Fatalf("thumbnail not read: %v", im)
	}
	if odfThumbnail(without) != nil {
		t.Fatal("a drawing without a thumbnail should give nil")
	}
	if odfThumbnail(filepath.Join(dir, "missing.odg")) != nil {
		t.Fatal("a missing file should give nil")
	}
	if !isPicture(&entry{Name: "x.odg", Ext: "odg"}) || isPicture(&entry{Name: "x.odt", Ext: "odt"}) {
		t.Fatal("isPicture: odg is a picture preview, odt is not")
	}
	if pictureFailMsg("/a/b.odg") == pictureFailMsg("/a/b.png") {
		t.Fatal("drawings get their own failure message")
	}
}
