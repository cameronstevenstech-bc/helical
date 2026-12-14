package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"

	_ "golang.org/x/image/bmp"  // Windows bitmaps (.bmp)
	_ "golang.org/x/image/tiff" // TIFF (.tif, .tiff): uncompressed, LZW, Deflate, PackBits, CCITT fax; the first page
)

// Windows icons (.ico). A file holds several sizes; the largest, best-quality one is shown. Each entry is either a
// PNG (Vista and later, usually the 256 px one) or an old-style bitmap (DIB) with a separate 1-bit transparency mask.
func init() {
	image.RegisterFormat("ico", "\x00\x00\x01\x00", decodeICO, decodeICOConfig)
}

type icoEntry struct {
	w, h, bpp int
	data      []byte
}

func readICO(r io.Reader) (*icoEntry, error) {
	data, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return nil, err
	}
	if len(data) < 6 || data[0] != 0 || data[1] != 0 || data[2] != 1 || data[3] != 0 {
		return nil, errors.New("not an icon file")
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	if n == 0 || len(data) < 6+16*n {
		return nil, errors.New("icon file has no images")
	}
	var best *icoEntry
	for i := 0; i < n; i++ {
		d := data[6+16*i:]
		w, h := int(d[0]), int(d[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		bpp := int(binary.LittleEndian.Uint16(d[6:]))
		size := int(binary.LittleEndian.Uint32(d[8:]))
		off := int(binary.LittleEndian.Uint32(d[12:]))
		if size <= 0 || off < 0 || off > len(data) || size > len(data)-off {
			continue
		}
		e := &icoEntry{w, h, bpp, data[off : off+size]}
		if best == nil || e.w*e.h > best.w*best.h || (e.w*e.h == best.w*best.h && e.bpp > best.bpp) {
			best = e
		}
	}
	if best == nil {
		return nil, errors.New("icon file is damaged")
	}
	return best, nil
}

func decodeICOConfig(r io.Reader) (image.Config, error) {
	e, err := readICO(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBAModel, Width: e.w, Height: e.h}, nil
}

func decodeICO(r io.Reader) (image.Image, error) {
	e, err := readICO(r)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(e.data, []byte("\x89PNG\r\n\x1a\n")) {
		return png.Decode(bytes.NewReader(e.data))
	}
	return decodeDIB(e.data)
}

// decodeDIB reads the bitmap form used inside icons: a BITMAPINFOHEADER whose height covers the colour bitmap and the
// transparency mask together, an optional palette, the colour rows, then the mask rows (all bottom-up).
func decodeDIB(d []byte) (image.Image, error) {
	if len(d) < 40 {
		return nil, errors.New("icon image is damaged")
	}
	hdr := int(binary.LittleEndian.Uint32(d[0:]))
	w := int(int32(binary.LittleEndian.Uint32(d[4:])))
	h2 := int(int32(binary.LittleEndian.Uint32(d[8:])))
	bpp := int(binary.LittleEndian.Uint16(d[14:]))
	comp := binary.LittleEndian.Uint32(d[16:])
	clr := int(binary.LittleEndian.Uint32(d[32:]))
	if hdr < 40 || hdr > len(d) || w <= 0 || w > 1024 || h2 == 0 || h2 > 2048 || h2 < -2048 {
		return nil, errors.New("unsupported icon image")
	}
	if comp != 0 {
		return nil, errors.New("compressed icon images are not supported")
	}
	flip := h2 > 0 // normal bitmaps are stored bottom-up
	if h2 < 0 {
		h2 = -h2
	}
	h := h2 / 2
	if h == 0 {
		h = h2
	}
	var pal []color.NRGBA
	pos := hdr
	if bpp <= 8 {
		if bpp == 0 || (bpp != 1 && bpp != 2 && bpp != 4 && bpp != 8) {
			return nil, errors.New("unsupported icon colour depth")
		}
		n := clr
		if n == 0 || n > 1<<bpp {
			n = 1 << bpp
		}
		if pos+4*n > len(d) {
			return nil, errors.New("icon image is damaged")
		}
		pal = make([]color.NRGBA, n)
		for i := range pal {
			pal[i] = color.NRGBA{d[pos+4*i+2], d[pos+4*i+1], d[pos+4*i], 255}
		}
		pos += 4 * n
	} else if bpp != 16 && bpp != 24 && bpp != 32 {
		return nil, errors.New("unsupported icon colour depth")
	}
	stride := ((w*bpp + 31) / 32) * 4
	maskStride := ((w + 31) / 32) * 4
	if pos+stride*h > len(d) {
		return nil, errors.New("icon image is damaged")
	}
	xor := d[pos : pos+stride*h]
	var mask []byte
	if m := pos + stride*h; m+maskStride*h <= len(d) {
		mask = d[m : m+maskStride*h]
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false
	for y := 0; y < h; y++ {
		sy := y
		if flip {
			sy = h - 1 - y
		}
		row := xor[sy*stride : (sy+1)*stride]
		for x := 0; x < w; x++ {
			var c color.NRGBA
			switch bpp {
			case 32:
				c = color.NRGBA{row[4*x+2], row[4*x+1], row[4*x], row[4*x+3]}
				if c.A != 0 {
					anyAlpha = true
				}
			case 24:
				c = color.NRGBA{row[3*x+2], row[3*x+1], row[3*x], 255}
			case 16: // 5-5-5
				v := int(row[2*x]) | int(row[2*x+1])<<8
				c = color.NRGBA{uint8((v >> 10 & 31) * 255 / 31), uint8((v >> 5 & 31) * 255 / 31), uint8((v & 31) * 255 / 31), 255}
			default:
				per := 8 / bpp
				v := int(row[x/per]>>(uint(8-bpp)-uint(x%per*bpp))) & (1<<bpp - 1)
				if v < len(pal) {
					c = pal[v]
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	// the mask (1 = transparent) gives transparency to everything except 32-bit images that carry their own alpha
	if mask != nil && !(bpp == 32 && anyAlpha) {
		for y := 0; y < h; y++ {
			sy := y
			if flip {
				sy = h - 1 - y
			}
			row := mask[sy*maskStride : (sy+1)*maskStride]
			for x := 0; x < w; x++ {
				c := img.NRGBAAt(x, y)
				if row[x/8]>>(7-uint(x%8))&1 == 1 {
					c.A = 0
				} else if bpp == 32 {
					c.A = 255
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img, nil
}
