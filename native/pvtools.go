package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Optional helper programs (poppler for PDF, the system clipboard tools). They are run as separate
// programs and only when installed; nothing is linked or bundled.

var toolCache sync.Map

func haveTool(name string) bool {
	if v, ok := toolCache.Load(name); ok {
		return v.(bool)
	}
	_, err := exec.LookPath(name)
	toolCache.Store(name, err == nil)
	return err == nil
}

func havePDFRender() bool { return haveTool("pdftoppm") && haveTool("pdfinfo") }
func havePDFText() bool   { return haveTool("pdftotext") }

const (
	maxImageBytes = 64 << 20
	maxPDFBytes   = 200 << 20
	maxPDFText    = 3_000_000
)

// imgExts are the image formats the native app can decode (Go standard library, plus BMP and TIFF from
// golang.org/x/image and our own ICO reader).
var imgExts = map[string]bool{"png": true, "jpg": true, "jpeg": true, "gif": true, "bmp": true, "ico": true, "tif": true, "tiff": true}

// thumbExts are files previewed by the picture saved inside them (Thumbnails/thumbnail.png, a small image of the
// first page): OpenDocument drawings, charts and images and their templates, and the OpenOffice.org 1.x drawings.
// Formulas show their text instead (see parseFormula).
var thumbExts = map[string]bool{
	"odg": true, "otg": true, "odc": true, "otc": true, "odi": true, "oti": true, "sxd": true, "std": true,
}

// pictureFailMsg is what to say when a picture preview fails.
func pictureFailMsg(path string) string {
	if thumbExts[extOf(path)] {
		return "This drawing has no saved preview picture."
	}
	if e := extOf(path); e == "tif" || e == "tiff" {
		return "This TIFF cannot be previewed." // too large, or JPEG inside: see native/README.md
	}
	return "This image cannot be previewed."
}

// maxImagePixels keeps a small file that unpacks to a huge picture (a big scan, say) from using gigabytes.
const maxImagePixels = 120_000_000

// isPicture says whether a file is previewed as a picture: an image, or a file with a saved thumbnail.
func isPicture(e *entry) bool { return e != nil && !e.Dir && (imgExts[e.Ext] || thumbExts[e.Ext]) }

func runTool(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &limitedBuf{b: &out, max: maxPDFText + 8}
	if err := cmd.Run(); err != nil {
		return out.Bytes(), err
	}
	return out.Bytes(), nil
}

// limitedBuf keeps at most max bytes and discards the rest.
type limitedBuf struct {
	b   *bytes.Buffer
	max int
}

func (l *limitedBuf) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		l.b.Write(p[:room])
	}
	return len(p), nil
}

// pdfPageCount asks pdfinfo for the number of pages.
func pdfPageCount(path string) (int, string) {
	if rp, err := realFile(path); err != nil {
		return 0, err.Error()
	} else {
		path = rp
	}
	if !filepath.IsAbs(path) {
		return 0, "This file could not be opened."
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return 0, "This file could not be opened."
	}
	if fi.Size() > maxPDFBytes {
		return 0, fmt.Sprintf("This PDF is larger than the %d MB preview limit.", maxPDFBytes>>20)
	}
	out, err := runTool(20*time.Second, "pdfinfo", path)
	if err != nil && len(out) == 0 {
		return 0, "This PDF could not be read (it may be damaged or password protected)."
	}
	for _, ln := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(ln, "Pages:"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
				return n, ""
			}
		}
	}
	return 0, "This PDF has no pages to show."
}

// pdfRenderPage renders one page (1-based) at the given pixel width.
func pdfRenderPage(path string, page, width int) (image.Image, error) {
	path, err := realFile(path)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "helical-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	base := filepath.Join(dir, "p")
	n := strconv.Itoa(page)
	if _, err := runTool(40*time.Second, "pdftoppm", "-png", "-singlefile", "-f", n, "-l", n,
		"-scale-to-x", strconv.Itoa(width), "-scale-to-y", "-1", path, base); err != nil {
		return nil, err
	}
	f, err := os.Open(base + ".png")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// pdfPlainText extracts the text layer with pdftotext.
func pdfPlainText(path string) (string, bool, string) {
	if rp, err := realFile(path); err != nil {
		return "", false, err.Error()
	} else {
		path = rp
	}
	if !filepath.IsAbs(path) {
		return "", false, "This file could not be opened."
	}
	out, err := runTool(25*time.Second, "pdftotext", "-layout", "-q", "-enc", "UTF-8", path, "-")
	if err != nil && len(out) == 0 {
		return "", false, "The text of this PDF could not be read."
	}
	trunc := len(out) > maxPDFText
	if trunc {
		out = out[:maxPDFText]
		for len(out) > 0 && !utf8.Valid(out) {
			out = out[:len(out)-1]
		}
	}
	s := strings.ReplaceAll(strings.ReplaceAll(string(out), "\r\n", "\n"), "\f", "\n\n")
	if strings.TrimSpace(s) == "" {
		return "", false, "This PDF has no text layer (it may be a scan)."
	}
	return s, trunc, ""
}

// copyToClipboard puts text on the system clipboard using the platform's own tool.
func copyToClipboard(text string) error {
	var cmd *exec.Cmd
	in := []byte(text)
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("clip")
		u := utf16.Encode([]rune(strings.ReplaceAll(text, "\n", "\r\n")))
		b := []byte{0xFF, 0xFE}
		for _, c := range u {
			b = append(b, byte(c), byte(c>>8))
		}
		in = b
	case "darwin":
		cmd = exec.Command("pbcopy")
	default:
		switch {
		case os.Getenv("WAYLAND_DISPLAY") != "" && haveTool("wl-copy"):
			cmd = exec.Command("wl-copy")
		case haveTool("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard", "-in")
		case haveTool("xsel"):
			cmd = exec.Command("xsel", "--clipboard", "--input")
		case haveTool("wl-copy"):
			cmd = exec.Command("wl-copy")
		default:
			return errors.New("no clipboard tool found (install xclip, xsel or wl-clipboard)")
		}
	}
	hideWindow(cmd)
	cmd.Stdin = bytes.NewReader(in)
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(4 * time.Second):
		// xclip/wl-copy keep running to serve the selection; that is fine
		return nil
	}
}

// pasteFromClipboard reads text from the system clipboard: on Linux over X11 directly (clipboard_linux.go), with
// the clipboard programs as a fallback; elsewhere with the platform's own tool.
func pasteFromClipboard() (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "Get-Clipboard -Raw")
	case "darwin":
		cmd = exec.Command("pbpaste")
	default:
		if t, err := x11Paste(); err == nil {
			return strings.TrimRight(t, "\r\n"), nil
		} else if err.Error() == "the clipboard is empty" || err.Error() == "the clipboard holds no text" {
			return "", errors.New("the clipboard holds no text")
		}
		switch { // no X11 answer: try the clipboard programs, if any are installed
		case os.Getenv("WAYLAND_DISPLAY") != "" && haveTool("wl-paste"):
			cmd = exec.Command("wl-paste", "--no-newline", "--type", "text/plain")
		case haveTool("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard", "-out")
		case haveTool("xsel"):
			cmd = exec.Command("xsel", "--clipboard", "--output")
		case haveTool("wl-paste"):
			cmd = exec.Command("wl-paste", "--no-newline", "--type", "text/plain")
		default:
			return "", errors.New("no clipboard tool found (install xclip, xsel or wl-clipboard)")
		}
	}
	hideWindow(cmd)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
	c.SysProcAttr = cmd.SysProcAttr
	out, err := c.Output()
	if err != nil && len(out) == 0 {
		if ctx.Err() != nil {
			return "", errors.New("the clipboard did not answer")
		}
		return "", errors.New("the clipboard is empty or holds no text")
	}
	if len(out) > 4096 {
		out = out[:4096]
	}
	return string(bytes.TrimRight(out, "\r\n")), nil
}

// textOfBlocks flattens a document to plain text (tables are tab-separated).
func textOfBlocks(bs []block, out *[]string) {
	counters := []int{}
	for _, b := range bs {
		if b.K != "li" {
			counters = counters[:0]
		}
		switch b.K {
		case "table":
			for _, r := range b.Rows {
				cells := make([]string, len(r))
				for i, c := range r {
					var sub []string
					textOfBlocks(c, &sub)
					cells[i] = strings.Join(strings.Fields(strings.Join(sub, " ")), " ")
				}
				*out = append(*out, strings.Join(cells, "\t"))
			}
			*out = append(*out, "")
		case "li":
			l := min(max(b.L, 0), 8)
			for len(counters) <= l {
				counters = append(counters, 0)
			}
			counters = counters[:l+1]
			mark := "•"
			if b.Ord {
				counters[l]++
				mark = strconv.Itoa(counters[l]) + "."
			} else {
				counters[l] = 0
			}
			*out = append(*out, strings.Repeat("  ", l)+mark+" "+runsText(b.Runs))
		case "code":
			*out = append(*out, b.Text, "")
		default:
			*out = append(*out, runsText(b.Runs), "")
		}
	}
}

func plainTextOf(d *docResp) string {
	var ls []string
	textOfBlocks(d.Blocks, &ls)
	s := strings.Join(ls, "\n")
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(s) + "\n"
}

// shrinkImage subsamples very large images so they fit comfortably in a GPU texture.
func shrinkImage(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	m := max(b.Dx(), b.Dy())
	if m <= maxSide {
		return src
	}
	step := (m + maxSide - 1) / maxSide
	w, h := b.Dx()/step, b.Dy()/step
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*step, b.Min.Y+y*step))
		}
	}
	return dst
}
