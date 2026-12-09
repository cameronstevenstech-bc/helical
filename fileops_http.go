package main

// HTTP endpoints for New Folder and Paste (browser build). They sit behind the same per-run token, Host check
// and JSON-only rule as /api/open, so another web page cannot make this program create or copy anything.

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"time"
)

func decodeJSONBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method", "POST only")
		return false
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "content_type", "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "body too large")
		} else {
			writeErr(w, http.StatusBadRequest, "bad_json", "invalid JSON")
		}
		return false
	}
	return true
}

func (s *server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
		Date   bool   `json:"date"` // add _yyyy-MM-dd
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	name := req.Name
	if err := validName(name); err == nil && req.Date {
		name = buildName(name, "", true, time.Now())
	}
	p, err := makeDir(req.Parent, name)
	if err != nil && writeRemoteErr(w, err) {
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "mkdir_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

func (s *server) handleNewFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Parent string `json:"parent"`
		Name   string `json:"name"` // without the extension
		Ext    string `json:"ext"`
		Date   bool   `json:"date"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	p, err := makeFile(req.Parent, req.Name, req.Ext, req.Date)
	if err != nil && writeRemoteErr(w, err) {
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "newfile_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

func (s *server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
		Date bool   `json:"date"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	p, err := renameItem(req.Path, req.Name, req.Date)
	if err != nil && writeRemoteErr(w, err) {
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "rename_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

func (s *server) handlePaste(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dest    string   `json:"dest"`
		Sources []string `json:"sources"`
		Move    bool     `json:"move"` // Cut + Paste: move instead of copy
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	var res *opResult
	var err error
	if req.Move {
		res, err = moveInto(r.Context(), req.Dest, req.Sources)
	} else {
		res, err = copyInto(r.Context(), req.Dest, req.Sources)
	}
	if err != nil && res == nil && writeRemoteErr(w, err) {
		return
	}
	if err != nil && res == nil {
		writeErr(w, http.StatusBadRequest, "paste_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleZip(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dest    string   `json:"dest"`
		Sources []string `json:"sources"`
		Move    bool     `json:"move"` // Move to Zip: remove the originals once the zip is verified
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	res, err := zipInto(r.Context(), req.Dest, req.Sources, req.Move)
	if err != nil && (res == nil || len(res.Created) == 0) {
		writeErr(w, http.StatusBadRequest, "zip_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handlePlaylist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dest    string   `json:"dest"`
		Sources []string `json:"sources"`
		Name    string   `json:"name"` // without ".m3u"; empty picks the folder's name
		Date    bool     `json:"date"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	res, err := makePlaylistNamed(r.Context(), req.Dest, req.Sources, req.Name, req.Date)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "playlist_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleM3U(w http.ResponseWriter, r *http.Request) {
	if isRemote(r.URL.Query().Get("path")) {
		writeErr(w, http.StatusBadRequest, "not_on_server", "Playlists on a server cannot be opened here yet. Copy it, with its music, to this computer.")
		return
	}
	info, err := parseM3U(r.URL.Query().Get("path"))
	if err != nil {
		mapErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleM3UCheck reads a playlist and reports what is wrong with it (nothing is changed).
func (s *server) handleM3UCheck(w http.ResponseWriter, r *http.Request) {
	if isRemote(r.URL.Query().Get("path")) {
		writeErr(w, http.StatusBadRequest, "not_on_server", "Check playlist is not available on a server yet.")
		return
	}
	rep, err := checkM3U(r.URL.Query().Get("path"))
	if err != nil {
		mapErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// handleM3UFix writes a corrected copy of a playlist next to it.
func (s *server) handleM3UFix(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path             string `json:"path"`
		RemoveMissing    bool   `json:"removeMissing"`
		RemoveDuplicates bool   `json:"removeDuplicates"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if isRemote(req.Path) {
		writeErr(w, http.StatusBadRequest, "not_on_server", "Fix playlist is not available on a server yet.")
		return
	}
	res, err := fixM3U(req.Path, m3uFixOpts{RemoveMissing: req.RemoveMissing, RemoveDuplicates: req.RemoveDuplicates})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "m3u_fix_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleDeletePreview counts what a delete would remove, for the "Are you sure?" question.
func (s *server) handleDeletePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	writeJSON(w, http.StatusOK, previewDelete(r.Context(), req.Paths))
}

// handleDelete deletes for good. confirm must be true: a request without it is refused.
func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths   []string `json:"paths"`
		Confirm bool     `json:"confirm"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if !req.Confirm {
		writeErr(w, http.StatusBadRequest, "not_confirmed", "deleting needs confirm: true")
		return
	}
	res, err := deleteItems(r.Context(), req.Paths)
	if err != nil && (res == nil || len(res.Removed) == 0) {
		msg := err.Error()
		if res != nil && len(res.Skipped) > 0 {
			msg = res.Skipped[0]
		}
		writeErr(w, http.StatusBadRequest, "delete_failed", msg)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
