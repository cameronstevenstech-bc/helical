package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

const indexTTL = 10 * time.Minute

// maxFileRecs caps the number of file records held in the index.
var maxFileRecs = 4_000_000

type fileRec struct {
	idx  uint64 // file ID for multi-link files, else 0
	size int64
	mod  int64 // Unix ms
}

type dirNode struct {
	vol     uint64
	files   []fileRec
	subdirs []string // full paths
	denied  bool
	at      time.Time
	dmod    int64 // the folder's own modified time (Unix ns) when scanned; 0 inside an archive
}

type index struct {
	mu   sync.Mutex
	m    map[string]*dirNode
	recs int
	scan func(string) (*dirNode, error)
	now  func() time.Time
}

func newIndex() *index {
	return &index{m: map[string]*dirNode{}, scan: scanOS, now: time.Now}
}

func (ix *index) get(dir string) *dirNode {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if n := ix.m[dir]; n != nil && ix.now().Sub(n.at) < indexTTL {
		return n
	}
	return nil
}

func (ix *index) put(dir string, n *dirNode) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if old := ix.m[dir]; old != nil {
		ix.recs -= len(old.files)
	}
	ix.m[dir] = n
	ix.recs += len(n.files)
	if ix.recs <= maxFileRecs {
		return
	}
	now := ix.now()
	for k, v := range ix.m { // first purge expired entries
		if now.Sub(v.at) >= indexTTL {
			ix.recs -= len(v.files)
			delete(ix.m, k)
		}
	}
	if ix.recs > maxFileRecs { // still too big: reset everything
		ix.m = map[string]*dirNode{}
		ix.recs = 0
	}
}

// scanStore always scans the disk and stores the result. A scan error keeps the
// partial result and marks the node denied.
func (ix *index) scanStore(dir string) *dirNode {
	scan := ix.scan
	var dmod int64
	if arch, inner, ok := splitVirtual(dir); ok {
		scan = func(string) (*dirNode, error) { return scanArchive(arch, inner) }
	} else {
		dmod = dirModTime(dir) // taken before the scan, so a change during it shows as stale next time
	}
	n, err := scan(dir)
	if n == nil {
		n = &dirNode{}
	}
	if err != nil {
		n.denied = true
	}
	n.at = ix.now()
	n.dmod = dmod
	ix.put(dir, n)
	return n
}

// dirModTime is a folder's own modified time in Unix ns, or 0 if it cannot be read. Adding, removing, renaming or
// moving a file in or out of a folder changes it.
func dirModTime(dir string) int64 {
	fi, err := os.Stat(dir)
	if err != nil {
		return 0
	}
	return fi.ModTime().UnixNano()
}

// node returns the cached scan of dir, or scans the disk. A cached folder whose modified time has changed since
// (files moved in or out, added, removed or renamed) is scanned again.
func (ix *index) node(dir string) *dirNode {
	if n := ix.get(dir); n != nil && (n.dmod == 0 || dirModTime(dir) == n.dmod) {
		return n
	}
	return ix.scanStore(dir)
}

// progress holds running totals while a subtree is loaded.
type progress struct {
	bytes, files, dirs, denied, newest atomic.Int64
}

func (p *progress) addNewest(v int64) {
	for {
		cur := p.newest.Load()
		if v <= cur || p.newest.CompareAndSwap(cur, v) {
			return
		}
	}
}

// load makes sure every folder under dir is in the index.
func (ix *index) load(ctx context.Context, dir string, p *progress) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	n := ix.node(dir)
	if p != nil {
		if n.denied {
			p.denied.Add(1)
		}
		for _, f := range n.files {
			p.bytes.Add(f.size)
			p.files.Add(1)
			p.addNewest(f.mod)
		}
	}
	for _, sub := range n.subdirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p != nil {
			p.dirs.Add(1)
		}
		if err := ix.load(ctx, sub, p); err != nil {
			return err
		}
	}
	return nil
}

type dirStats struct {
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`    // unique bytes (hard links counted once)
	Apparent int64  `json:"apparent"` // every link counted
	Files    int64  `json:"files"`
	Dirs     int64  `json:"dirs"`
	Newest   int64  `json:"newest"` // Unix ms, 0 if none
	Denied   int64  `json:"denied"`
	Partial  bool   `json:"partial,omitempty"`
}

type idRec struct {
	vol, idx uint64
	size     int64
}

// total sums the subtree of dir from the index, counting each hard-linked file once.
func (ix *index) total(dir string) dirStats {
	st := dirStats{Path: dir}
	var ids []idRec
	var walk func(string)
	walk = func(d string) {
		n := ix.node(d)
		if n.denied {
			st.Denied++
		}
		for _, f := range n.files {
			st.Apparent += f.size
			st.Files++
			if f.mod > st.Newest {
				st.Newest = f.mod
			}
			if f.idx != 0 {
				ids = append(ids, idRec{n.vol, f.idx, f.size})
			}
		}
		for _, s := range n.subdirs {
			st.Dirs++
			walk(s)
		}
	}
	walk(dir)
	st.Bytes = st.Apparent
	sort.Slice(ids, func(i, j int) bool {
		if ids[i].vol != ids[j].vol {
			return ids[i].vol < ids[j].vol
		}
		return ids[i].idx < ids[j].idx
	})
	for i := 1; i < len(ids); i++ {
		if ids[i].vol == ids[i-1].vol && ids[i].idx == ids[i-1].idx {
			st.Bytes -= ids[i].size
			st.Files--
		}
	}
	return st
}

// scanGeneric lists a folder with os.ReadDir, skipping symlinks and other irregular files.
func scanGeneric(dir string) (*dirNode, error) {
	n := &dirNode{}
	st, err := os.Stat(dir)
	if err != nil {
		return n, err
	}
	n.vol, _ = idOf(st)
	des, err := os.ReadDir(dir)
	for _, de := range des {
		t := de.Type()
		if t&(os.ModeSymlink|os.ModeIrregular) != 0 {
			continue
		}
		if t.IsDir() {
			n.subdirs = append(n.subdirs, filepath.Join(dir, de.Name()))
			continue
		}
		if !t.IsRegular() {
			continue
		}
		fi, e := de.Info()
		if e != nil {
			err = e
			continue
		}
		_, id := idOf(fi)
		n.files = append(n.files, fileRec{idx: id, size: fi.Size(), mod: fi.ModTime().UnixMilli()})
	}
	return n, err
}

// ---- /api/stats ----

const statsWorkers = 4

func (s *server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method", "GET only")
		return
	}
	if isRemote(r.URL.Query().Get("path")) { // folder sizes on a server: not yet (they would walk the whole server)
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\"done\":true}\n"))
		return
	}
	p, err := cleanAbs(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		writeErr(w, http.StatusBadRequest, "bad_path", "an absolute path is required")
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
	ctx := r.Context()
	fl, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	emit := func(v any) bool {
		if enc.Encode(v) != nil {
			return false
		}
		if fl != nil {
			fl.Flush()
		}
		return true
	}

	root := s.ix.scanStore(p) // the requested folder is always re-scanned
	var mu sync.Mutex
	active := map[string]*progress{}
	jobs := make(chan string)
	out := make(chan dirStats)
	var wg sync.WaitGroup
	for i := 0; i < statsWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sub := range jobs {
				pr := &progress{}
				mu.Lock()
				active[sub] = pr
				mu.Unlock()
				err := s.ix.load(ctx, sub, pr)
				var rec dirStats
				if err == nil {
					rec = s.ix.total(sub)
				}
				mu.Lock()
				delete(active, sub)
				mu.Unlock()
				if err != nil {
					return
				}
				select {
				case out <- rec:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, sub := range root.subdirs {
			select {
			case jobs <- sub:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { wg.Wait(); close(out) }()

	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
loop:
	for {
		select {
		case rec, ok := <-out:
			if !ok {
				break loop
			}
			if !emit(rec) {
				return
			}
		case <-tick.C:
			mu.Lock()
			parts := make([]dirStats, 0, len(active))
			for path, pr := range active {
				b := pr.bytes.Load()
				parts = append(parts, dirStats{Path: path, Bytes: b, Apparent: b, Files: pr.files.Load(),
					Dirs: pr.dirs.Load(), Newest: pr.newest.Load(), Denied: pr.denied.Load(), Partial: true})
			}
			mu.Unlock()
			sort.Slice(parts, func(i, j int) bool { return parts[i].Path < parts[j].Path })
			for _, part := range parts {
				if !emit(part) {
					return
				}
			}
		case <-ctx.Done():
			return
		}
	}
	if ctx.Err() != nil {
		return
	}
	if !emit(s.ix.total(p)) {
		return
	}
	emit(map[string]bool{"done": true})
}
