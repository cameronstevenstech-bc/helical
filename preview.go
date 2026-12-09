package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// fileKinds maps an extension to a preview kind and the Content-Type used when streaming it.
var fileKinds = map[string]struct{ kind, mime string }{
	"mp3": {"audio", "audio/mpeg"}, "wav": {"audio", "audio/wav"}, "ogg": {"audio", "audio/ogg"},
	"oga": {"audio", "audio/ogg"}, "opus": {"audio", "audio/ogg; codecs=opus"}, "flac": {"audio", "audio/flac"},
	"m4a": {"audio", "audio/mp4"}, "aac": {"audio", "audio/aac"}, "weba": {"audio", "audio/webm"},
	"png": {"image", "image/png"}, "jpg": {"image", "image/jpeg"}, "jpeg": {"image", "image/jpeg"},
	"gif": {"image", "image/gif"}, "webp": {"image", "image/webp"}, "bmp": {"image", "image/bmp"},
	"svg": {"image", "image/svg+xml"}, "avif": {"image", "image/avif"}, "ico": {"image", "image/x-icon"},
	"pdf": {"pdf", "application/pdf"},
}

// docKinds are converted to JSON by /api/doc.
var docKinds = map[string]string{
	"xlsx": "xlsx", "xlsm": "xlsx", "ods": "ods", "csv": "csv", "tsv": "tsv", "pptx": "pptx", "odp": "odp",
	"docx": "docx", "odt": "odt", "rtf": "rtf", "md": "md", "markdown": "md", "txt": "txt", "log": "txt",
}

// regularFile validates the path query parameter and returns an open regular file.
func (s *server) regularFile(w http.ResponseWriter, r *http.Request) (*os.File, os.FileInfo, string, bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusMethodNotAllowed, "method", "GET only")
		return nil, nil, "", false
	}
	p, err := cleanAny(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		writeErr(w, http.StatusBadRequest, "bad_path", "an absolute path is required")
		return nil, nil, "", false
	}
	if rp, err := realFile(p); err != nil {
		if writeRemoteErr(w, err) {
			// a password or fingerprint is needed first
		} else if isRemote(p) && !errors.Is(err, fs.ErrNotExist) {
			writeErr(w, http.StatusBadGateway, "server", err.Error())
		} else if errors.Is(err, errEncrypted) {
			writeErr(w, http.StatusUnprocessableEntity, "encrypted", "this file is password protected")
		} else if errors.Is(err, fs.ErrNotExist) {
			mapErr(w, err)
		} else {
			writeErr(w, http.StatusUnprocessableEntity, "archive", err.Error())
		}
		return nil, nil, "", false
	} else {
		p = rp
	}
	f, err := os.Open(p)
	if err != nil {
		mapErr(w, err)
		return nil, nil, "", false
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		f.Close()
		writeErr(w, http.StatusBadRequest, "not_file", "not a regular file")
		return nil, nil, "", false
	}
	return f, fi, p, true
}

// handleFile streams a previewable file with Range support (needed for audio seeking).
func (s *server) handleFile(w http.ResponseWriter, r *http.Request) {
	f, fi, p, ok := s.regularFile(w, r)
	if !ok {
		return
	}
	defer f.Close()
	k, known := fileKinds[extOf(filepath.Base(p))]
	if !known {
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", "this file type cannot be previewed")
		return
	}
	h := w.Header()
	h.Set("Content-Type", k.mime)
	h.Set("Content-Disposition", "inline")
	if k.kind == "pdf" {
		// Chromium's PDF viewer will not run under a CSP sandbox, so only framing is restricted.
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Content-Security-Policy", "frame-ancestors 'self'")
	} else {
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// handleDoc converts a document to the simple block model the UI renders.
func (s *server) handleDoc(w http.ResponseWriter, r *http.Request) {
	f, fi, p, ok := s.regularFile(w, r)
	if !ok {
		return
	}
	defer f.Close()
	name := filepath.Base(p)
	kind, known := docKinds[extOf(name)]
	if !known {
		writeErr(w, http.StatusUnsupportedMediaType, "unsupported", "this file type cannot be previewed")
		return
	}
	if fi.Size() > maxDocBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large",
			fmt.Sprintf("this file is larger than the %d MB preview limit", maxDocBytes>>20))
		return
	}
	var resp *docResp
	var perr error
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				perr = fmt.Errorf("this file could not be read")
			}
		}()
		d := newBuilder()
		switch kind {
		case "docx":
			perr = parseDocx(p, d)
		case "odt":
			perr = parseOdt(p, d)
		case "xlsx":
			perr = parseXlsx(p, d)
		case "ods":
			perr = parseOds(p, d)
		case "pptx":
			perr = parsePptx(p, d)
		case "odp":
			perr = parseOdp(p, d)
		default:
			data := make([]byte, 0, fi.Size())
			buf := make([]byte, 64<<10)
			for {
				n, err := f.Read(buf)
				data = append(data, buf[:n]...)
				if err != nil || int64(len(data)) > maxDocBytes {
					break
				}
			}
			switch kind {
			case "rtf":
				if !strings.HasPrefix(strings.TrimSpace(string(data[:min(len(data), 16)])), "{\\rtf") {
					perr = fmt.Errorf("this does not look like an RTF file")
					break
				}
				parseRTF(data, d)
			case "md":
				parseMarkdown(decodeText(data), d)
			case "csv", "tsv":
				parseDelimited(decodeText(data), kind == "tsv", d)
			default:
				parseText(decodeText(data), d)
			}
		}
		if perr == nil {
			resp = d.result(name, kind)
		}
	}()
	if perr != nil {
		writeErr(w, http.StatusUnprocessableEntity, "unreadable", perr.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// decodeText turns bytes into a string, dropping a BOM and decoding UTF-16 or Latin-1 when needed.
func decodeText(b []byte) string {
	if len(b) >= 2 && ((b[0] == 0xFF && b[1] == 0xFE) || (b[0] == 0xFE && b[1] == 0xFF)) {
		le := b[0] == 0xFF
		var rs []rune
		for i := 2; i+1 < len(b); i += 2 {
			var u uint16
			if le {
				u = uint16(b[i]) | uint16(b[i+1])<<8
			} else {
				u = uint16(b[i])<<8 | uint16(b[i+1])
			}
			rs = append(rs, rune(u))
		}
		return string(rs)
	}
	b = []byte(strings.TrimPrefix(string(b), "\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b)
	}
	rs := make([]rune, len(b))
	for i, c := range b {
		rs[i] = cpRune(c)
	}
	return string(rs)
}

// parseText shows plain text as one monospace block per paragraph-free chunk.
func parseText(s string, d *docBuilder) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines) && !d.bud.truncated; i += 200 {
		end := min(i+200, len(lines))
		d.emit(block{K: "code", Text: strings.Join(lines[i:end], "\n")})
	}
}
