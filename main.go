// Helical Browser Desktop (helical): a standalone local file browser that shows
// the current folder as a 3D helix. Standard library only, no cgo.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

const appName = "Helical Browser Desktop"

// version is overridden with -ldflags "-X main.version=...".
var version = "dev"

const csp = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'"

// Extensions that can run code. /api/open refuses them unless -allow-exec is set.
var blockedExts = map[string]bool{}

func init() {
	for _, e := range strings.Fields("exe com bat cmd ps1 psm1 vbs vbe js jse wsf wsh msi msp scr lnk hta cpl jar reg pif url appref-ms sh app command desktop " +
		// scripts that the system may run when opened (a .py on Windows with Python installed, for one), and Linux
		// programs and installers
		"bash zsh ksh csh tcsh fish py pyw pyc pyo pyz pyzw rb rbw pl pm php phar lua tcl mjs cjs ahk applescript scpt jl ps1xml psc1 msc gadget application xbap jnlp inf run bin appimage") {
		blockedExts[e] = true
	}
}

type config struct {
	Start     string
	Focus     string // item to focus in Start (restored from the last run)
	State     *stateStore
	Max       int
	MaxFixed  bool // -max was given explicitly, so it overrides the Settings choice
	AllowExec bool
	Index     *index
}

type server struct {
	cfg    config
	token  string
	hostOK map[string]bool
	page   []byte
	ix     *index
	state  *stateStore
	splash atomic.Bool // the welcome card is due: first start of the day, handed to the page once
	quit   func()      // stops the program; replaced in tests
	prog   sync.Map    // scan counters of flatten requests in flight, by the page's request id
}

func newServer(cfg config) (*server, error) {
	if cfg.Max <= 0 {
		cfg.Max = 20000
	}
	if cfg.Index == nil {
		cfg.Index = newIndex()
	}
	if cfg.State == nil {
		cfg.State = &stateStore{} // in memory only
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	s := &server{cfg: cfg, token: hex.EncodeToString(buf), hostOK: map[string]bool{}, ix: cfg.Index, state: cfg.State, quit: func() { cleanupArchiveCache(); os.Exit(0) }}
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		return nil, err
	}
	page := strings.ReplaceAll(string(raw), "{{TOKEN}}", html.EscapeString(s.token))
	page = strings.ReplaceAll(page, "{{START}}", html.EscapeString(cfg.Start))
	page = strings.ReplaceAll(page, "{{FOCUS}}", html.EscapeString(cfg.Focus))
	s.page = []byte(page)
	return s, nil
}

// setPort records the only Host header values that are accepted.
func (s *server) setPort(port int) {
	s.hostOK = map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/assets/", s.handleAsset)
	mux.HandleFunc("/api/list", s.handleList)
	mux.HandleFunc("/api/open", s.handleOpen)
	mux.HandleFunc("/api/mkdir", s.handleMkdir)
	mux.HandleFunc("/api/newfile", s.handleNewFile)
	mux.HandleFunc("/api/rename", s.handleRename)
	mux.HandleFunc("/api/paste", s.handlePaste)
	mux.HandleFunc("/api/zip", s.handleZip)
	mux.HandleFunc("/api/playlist", s.handlePlaylist)
	mux.HandleFunc("/api/m3u", s.handleM3U)
	mux.HandleFunc("/api/deletepreview", s.handleDeletePreview)
	mux.HandleFunc("/api/delete", s.handleDelete)
	mux.HandleFunc("/api/m3u/check", s.handleM3UCheck)
	mux.HandleFunc("/api/m3u/fix", s.handleM3UFix)
	mux.HandleFunc("/api/progress", s.handleProgress)
	mux.HandleFunc("/api/stats", s.handleStats)
	mux.HandleFunc("/api/quit", s.handleQuit)
	mux.HandleFunc("/api/window", s.handleWindow)
	mux.HandleFunc("/api/last", s.handleLast)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/file", s.handleFile)
	mux.HandleFunc("/api/doc", s.handleDoc)
	mux.HandleFunc("/api/caps", s.handleCaps)
	mux.HandleFunc("/api/pdftext", s.handlePDFText)
	mux.HandleFunc("/api/hash", s.handleHash)
	mux.HandleFunc("/api/servers", s.handleServers)
	mux.HandleFunc("/api/servers/connect", s.handleServerConnect)
	mux.HandleFunc("/api/servers/disconnect", s.handleServerDisconnect)
	return s.secure(mux)
}

// secure sets the security headers and enforces the Host and token checks.
func (s *server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if !s.hostOK[strings.ToLower(r.Host)] {
			writeErr(w, http.StatusForbidden, "bad_host", "unexpected Host header")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
			tok := r.Header.Get("X-HELICAL-Token")
			if tok == "" && r.URL.Path == "/api/file" { // <audio>, <img> and <iframe> cannot send headers
				tok = r.URL.Query().Get("t")
			}
			if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
				writeErr(w, http.StatusForbidden, "bad_token", "missing or invalid token")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusMethodNotAllowed, "method", "GET only")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.page)
}

var assetTypes = map[string]string{
	".js":  "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8",
	".svg": "image/svg+xml",
}

// Content types are set explicitly: on Windows Go reads them from the registry,
// which can be wrong, and nosniff would then block the script.
func (s *server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	ct, ok := assetTypes[strings.ToLower(filepath.Ext(name))]
	if !ok || name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := webFS.ReadFile("web/assets/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(data)
}

// ---- listing ----

type entry struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Dir    bool   `json:"dir"`
	Size   int64  `json:"size"`
	Mod    int64  `json:"mod"`
	Ext    string `json:"ext"`
	Hidden bool   `json:"hidden"`
	Link   bool   `json:"link"`
	Arc    bool   `json:"arc"`           // an archive file that can be browsed like a folder
	Rel    string `json:"rel,omitempty"` // flattened view only: the folder it lives in, relative to the flattened folder
}

type crumb struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type listResp struct {
	Path      string  `json:"path"`
	Parent    string  `json:"parent"`
	HasParent bool    `json:"hasParent"`
	Crumbs    []crumb `json:"crumbs"`
	Entries   []entry `json:"entries"`
	Truncated bool    `json:"truncated"`
	Skipped   int     `json:"skipped"`
	Flat      bool    `json:"flat,omitempty"` // every file below the folder, as one list
}

// cleanAbs validates an incoming path. The empty string is allowed and returned as is.
func cleanAbs(p string) (string, error) {
	if strings.ContainsRune(p, 0) {
		return "", errors.New("invalid path")
	}
	if p == "" {
		return "", nil
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("path must be absolute")
	}
	return filepath.Clean(p), nil
}

func mapErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		writeErr(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, fs.ErrPermission):
		writeErr(w, http.StatusForbidden, "denied", "access denied")
	default:
		writeErr(w, http.StatusInternalServerError, "error", err.Error())
	}
}

func extOf(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

func (s *server) handleList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method", "GET only")
		return
	}
	raw := r.URL.Query().Get("path")
	if isRemote(raw) {
		s.handleRemoteList(w, r, raw)
		return
	}
	if raw == "~" { // the Home button / "~" key: the person's home folder
		if home, herr := os.UserHomeDir(); herr == nil {
			raw = home
		}
	}
	p, err := cleanAbs(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_path", err.Error())
		return
	}
	showHidden := r.URL.Query().Get("hidden") == "1"
	if p == "" && runtime.GOOS != "windows" {
		p = "/"
	}
	resp := &listResp{Path: p, Crumbs: crumbsFor(p), Entries: []entry{}}
	if p == "" {
		for _, d := range listDrives() {
			resp.Entries = append(resp.Entries, entry{Name: strings.TrimSuffix(d, `\`), Path: d, Dir: true})
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if parent := filepath.Dir(p); parent != p {
		resp.Parent, resp.HasParent = parent, true
	} else if runtime.GOOS == "windows" {
		resp.Parent, resp.HasParent = "", true // drive root -> "This PC"
	}
	flatten := r.URL.Query().Get("flatten") == "1"
	if _, _, ok := splitVirtual(p); ok && flatten {
		writeErr(w, http.StatusBadRequest, "flatten_archive", "a folder inside an archive cannot be flattened")
		return
	}
	if arch, inner, ok := splitVirtual(p); ok {
		es, skipped, trunc, err := archiveList(arch, inner, showHidden)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				mapErr(w, err)
			} else {
				writeErr(w, http.StatusUnprocessableEntity, "archive", err.Error())
			}
			return
		}
		sortEntries(es)
		resp.Entries, resp.Skipped, resp.Truncated = es, skipped, trunc
		if len(resp.Entries) > s.limit() {
			resp.Entries, resp.Truncated = resp.Entries[:s.limit()], true
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	fi, err := os.Stat(p)
	if err != nil {
		mapErr(w, err)
		return
	}
	if !fi.IsDir() {
		writeErr(w, http.StatusBadRequest, "not_a_dir", "not a folder")
		return
	}
	if flatten {
		ctx := r.Context()
		if pid := r.URL.Query().Get("pid"); validPID(pid) {
			c := new(atomic.Int64)
			s.prog.Store(pid, c)
			defer s.prog.Delete(pid)
			ctx = withProgress(ctx, c)
		}
		es, skipped, trunc, ferr := flatList(ctx, p, showHidden, s.limit())
		if ferr != nil {
			if r.Context().Err() != nil {
				return
			}
			mapErr(w, ferr)
			return
		}
		resp.Entries, resp.Skipped, resp.Truncated, resp.Flat = es, skipped, trunc, true
		writeJSON(w, http.StatusOK, resp)
		return
	}
	des, err := os.ReadDir(p)
	if err != nil && len(des) == 0 {
		mapErr(w, err)
		return
	}
	if err != nil {
		resp.Skipped++
	}
	for _, de := range des {
		li, err := de.Info()
		if err != nil {
			resp.Skipped++
			continue
		}
		name := de.Name()
		e := entry{Name: name, Path: filepath.Join(p, name), Hidden: isHidden(name, li)}
		if !showHidden && e.Hidden {
			continue
		}
		info := li
		if li.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			e.Link = true
			if t, err := os.Stat(e.Path); err == nil {
				info = t
			}
		}
		e.Dir = info.IsDir()
		if !e.Dir {
			e.Size = info.Size()
			e.Ext = extOf(name)
			e.Arc = isArchiveName(name)
		}
		e.Mod = info.ModTime().UnixMilli()
		resp.Entries = append(resp.Entries, e)
	}
	sort.SliceStable(resp.Entries, func(i, j int) bool {
		a, b := resp.Entries[i], resp.Entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	if len(resp.Entries) > s.limit() {
		resp.Entries = resp.Entries[:s.limit()]
		resp.Truncated = true
	}
	writeJSON(w, http.StatusOK, resp)
}

func crumbsFor(dir string) []crumb {
	var out []crumb
	if runtime.GOOS == "windows" {
		out = append(out, crumb{Name: "This PC", Path: ""})
		if dir == "" {
			return out
		}
	}
	vol := filepath.VolumeName(dir)
	sep := string(filepath.Separator)
	cur := vol + sep
	rootName := vol
	if vol == "" {
		rootName = sep
	}
	out = append(out, crumb{Name: rootName, Path: cur})
	for _, part := range strings.Split(dir[len(vol):], sep) {
		if part == "" {
			continue
		}
		cur = filepath.Join(cur, part)
		out = append(out, crumb{Name: part, Path: cur})
	}
	return out
}

// ---- open / reveal ----

func (s *server) handleOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method", "POST only")
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "content_type", "Content-Type must be application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req struct {
		Path   string `json:"path"`
		Reveal bool   `json:"reveal"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "body too large")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_json", "invalid JSON")
		return
	}
	if isRemote(req.Path) {
		s.openRemote(w, req.Path, req.Reveal)
		return
	}
	p, err := cleanAbs(req.Path)
	if err != nil || p == "" {
		writeErr(w, http.StatusBadRequest, "bad_path", "an absolute path is required")
		return
	}
	shown := p
	if arch, inner, ok := splitVirtual(p); ok && inner != "" {
		// a file inside an archive: Show in folder reveals the archive; Open extracts a temporary copy
		if req.Reveal {
			p = arch
		}
	} else if _, err := os.Stat(p); err != nil {
		mapErr(w, err)
		return
	}
	if !req.Reveal && !s.cfg.AllowExec && blockedExts[extOf(filepath.Base(shown))] {
		writeErr(w, http.StatusConflict, "blocked", "this file type can run code; use Show in folder (or start with -allow-exec)")
		return
	}
	if req.Reveal {
		err = revealPath(p)
	} else {
		var rp string
		if rp, err = realFile(p); err == nil {
			err = shellOpen(rp)
		}
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "open_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleQuit lets the UI stop the program (needed when the console is hidden and there is no app window).
func (s *server) handleQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method", "POST only")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	go func() { time.Sleep(150 * time.Millisecond); s.quit() }()
}

func main() {
	var (
		startPath = flag.String("path", "", "start folder (default: home directory)")
		port      = flag.Int("port", 0, "TCP port on 127.0.0.1 (0 = any free port)")
		noBrowser = flag.Bool("no-browser", false, "do not open any window or browser; just print the URL")
		noWindow  = flag.Bool("no-window", false, "open the default browser tab instead of a standalone app window")
		maxEnt    = flag.Int("max", 20000, "maximum entries per listing")
		allowExec = flag.Bool("allow-exec", false, "allow opening executable/script file types")
		showVer   = flag.Bool("version", false, "print version and exit")
		noSplash  = flag.Bool("no-splash", false, "do not show the welcome card at the first start of the day")
	)
	flag.Parse()
	maxSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "max" {
			maxSet = true
		}
	})
	if *showVer {
		fmt.Printf("%s %s (%s/%s)\n", appName, version, runtime.GOOS, runtime.GOARCH)
		return
	}
	detachConsoleIfOwned()
	pathGiven := false
	flag.Visit(func(f *flag.Flag) { pathGiven = pathGiven || f.Name == "path" })
	st := loadState()
	saved := st.snapshot()
	start, focus := *startPath, ""
	if start == "" {
		if home, err := os.UserHomeDir(); err == nil {
			start = home
		}
		// reopen the folder that was open when the program was last closed (an explicit -path wins)
		if !pathGiven && saved.Path != "" {
			if fi, err := os.Stat(saved.Path); err == nil && fi.IsDir() || isVirtualDir(saved.Path) {
				start, focus = saved.Path, saved.Focus
			}
		}
	}
	if start != "" {
		if abs, err := filepath.Abs(start); err == nil {
			start = abs
		}
		if fi, err := os.Stat(start); (err != nil || !fi.IsDir()) && !isVirtualDir(start) {
			log.Printf("start path %q is not a readable folder; starting at the root list", start)
			start = ""
		}
	}
	s, err := newServer(config{Start: start, Focus: focus, State: st, Max: *maxEnt, MaxFixed: maxSet, AllowExec: *allowExec})
	if err == nil && !*noSplash && saved.Splash != today() {
		s.splash.Store(true)
	}
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	s.setPort(p)
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; cleanupArchiveCache(); os.Exit(0) }()
	url := fmt.Sprintf("http://127.0.0.1:%d/", p)
	fmt.Printf("%s %s listening on %s (Ctrl+C to quit)\n", appName, version, url)
	if !*noBrowser {
		go func() {
			if !*noWindow {
				began := time.Now()
				cmd, cleanup, err := launchWindow(url+"?app=1", saved.Window)
				if err == nil {
					_ = cmd.Wait() // returns when the window is closed
					cleanup()
					if time.Since(began) > 3*time.Second {
						time.Sleep(400 * time.Millisecond) // let the last position report finish
						cleanupArchiveCache()
						os.Exit(0) // standalone: closing the window quits the program
					}
					log.Printf("the app window exited immediately; still serving at %s", url)
					return
				}
				log.Printf("standalone window unavailable (%v); using the default browser", err)
			}
			if err := shellOpen(url); err != nil {
				log.Printf("could not launch a browser (%v); open %s manually", err, url)
			}
		}()
	}
	log.Fatal(srv.Serve(ln))
}

// validPID accepts the short random id the page gives a flatten request so it can ask how far the scan has got.
func validPID(p string) bool {
	if p == "" || len(p) > 32 {
		return false
	}
	for _, c := range p {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// handleProgress reports how many files a running flatten has looked at so far.
func (s *server) handleProgress(w http.ResponseWriter, r *http.Request) {
	n, running := int64(0), false
	if v, ok := s.prog.Load(r.URL.Query().Get("pid")); ok {
		n, running = v.(*atomic.Int64).Load(), true
	}
	writeJSON(w, http.StatusOK, map[string]any{"n": n, "running": running})
}

// today is the local calendar day, used to show the welcome card once a day.
func today() string { return time.Now().Format("2006-01-02") }

// takeSplash says whether the page should show the welcome card now. It answers yes once per start of the program, on
// the first start of each day, and records the day.
func (s *server) takeSplash() bool {
	if !s.splash.CompareAndSwap(true, false) {
		return false
	}
	if s.state != nil {
		s.state.setSplash(today())
	}
	return true
}
