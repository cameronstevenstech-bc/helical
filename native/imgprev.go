package main

import (
	"archive/zip"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// imgState is the decoded picture of the selected image file. The details panel shows it as a thumbnail
// and the preview drawer shows it larger; both use this one copy.
type imgState struct {
	path     string
	img      *ebiten.Image
	loading  bool
	failed   bool
	seq      int
	pendPath string
	pendAt   time.Time
}

type imgResult struct {
	seq  int
	path string
	img  image.Image
}

// imgSync keeps the decoded image in step with the selection (with a short delay while flicking through files).
func (g *Game) imgSync(e *entry, now time.Time) {
	for {
		select {
		case r := <-g.imgCh:
			if r.seq == g.img.seq && r.path == g.img.path {
				g.img.loading = false
				if r.img == nil {
					g.img.failed = true
				} else {
					g.img.img = ebiten.NewImageFromImage(r.img)
				}
			}
			continue
		default:
		}
		break
	}
	if !isPicture(e) || e.Size > maxImageBytes || g.pvFailed[e.Path] {
		if g.img.path != "" {
			g.img = imgState{seq: g.img.seq + 1}
		}
		return
	}
	if e.Path == g.img.path {
		return
	}
	if e.Path != g.img.pendPath {
		g.img.pendPath, g.img.pendAt = e.Path, now.Add(110*time.Millisecond)
		if g.img.img != nil || g.img.path != "" {
			g.img = imgState{seq: g.img.seq + 1, pendPath: e.Path, pendAt: g.img.pendAt}
		}
	}
	if now.Before(g.img.pendAt) {
		ebiten.ScheduleFrame()
		return
	}
	seq := g.img.seq + 1
	g.img = imgState{path: e.Path, loading: true, seq: seq, pendPath: e.Path}
	path, ch := e.Path, g.imgCh
	go func() {
		var out image.Image
		func() {
			defer func() { _ = recover() }()
			rp, err := realFile(path)
			if err != nil {
				return
			}
			if thumbExts[extOf(path)] {
				out = odfThumbnail(rp)
				return
			}
			f, err := os.Open(rp)
			if err != nil {
				return
			}
			defer f.Close()
			if cfg, _, err := image.DecodeConfig(f); err != nil || cfg.Width*cfg.Height > maxImagePixels {
				return
			}
			if _, err := f.Seek(0, 0); err != nil {
				return
			}
			if im, _, err := image.Decode(f); err == nil {
				out = shrinkImage(im, 4096)
			}
		}()
		ch <- imgResult{seq, path, out}
		ebiten.ScheduleFrame()
	}()
}

// drawThumb draws the image thumbnail inside the details panel and returns the height it used.
// Clicking it opens the larger preview.
func (g *Game) drawThumb(dst *ebiten.Image, e *entry, x, y, w float64, clickable bool) float64 {
	u := g.sc
	if !isPicture(e) || e.Size > maxImageBytes {
		return 0
	}
	switch {
	case g.img.failed || g.pvFailed[e.Path]:
		drawText(dst, pictureFailMsg(e.Path), x, y+8*u, 12.5*u, colMute, false, alignLeft)
		return 28 * u
	case g.img.img == nil || g.img.path != e.Path:
		drawText(dst, "Loading image…", x, y+8*u, 12.5*u, colMute, false, alignLeft)
		return 28 * u
	}
	b := g.img.img.Bounds()
	iw, ih := float64(b.Dx()), float64(b.Dy())
	s := math.Min(math.Min(w/iw, 190*u/ih), u)
	tw, th := iw*s, ih*s
	tx := x + (w-tw)/2
	rect(dst, tx-u, y-u, tw+2*u, th+2*u, withA(colAccent, 0.35))
	rect(dst, tx, y, tw, th, color.NRGBA{0, 0, 0, 76})
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(s, s)
	op.GeoM.Translate(tx, y)
	dst.DrawImage(g.img.img, op)
	if clickable && g.pvKind(e) == "image" {
		g.addRegion(tx, y, tw, th, func() {
			if !g.pv.open {
				g.pvToggle()
			}
		})
	}
	return th + 14*u
}

// odfThumbnail reads the small picture of the first page that LibreOffice saves inside an OpenDocument file
// (Thumbnails/thumbnail.png, at most 256 pixels across). Nil when there is none.
func odfThumbnail(path string) image.Image {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "Thumbnails/thumbnail.png" || f.UncompressedSize64 > 8<<20 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		defer rc.Close()
		im, err := png.Decode(rc)
		if err != nil {
			return nil
		}
		return im
	}
	return nil
}
