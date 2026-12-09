package main

import (
	"errors"
	"net/http"
)

// handleHash computes one checksum of one file, only when the page asks for it (a button click).
func (s *server) handleHash(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method", "GET only")
		return
	}
	p, err := cleanAny(r.URL.Query().Get("path"))
	if err != nil || p == "" {
		writeErr(w, http.StatusBadRequest, "bad_path", "an absolute path is required")
		return
	}
	algo := r.URL.Query().Get("algo")
	if newHash(algo) == nil {
		writeErr(w, http.StatusBadRequest, "bad_algo", "unknown checksum type")
		return
	}
	sum, n, err := hashFile(r.Context(), p, algo)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if errors.Is(err, errEncrypted) {
			writeErr(w, http.StatusUnprocessableEntity, "encrypted", "this file is password protected")
			return
		}
		if !writeRemoteErr(w, err) {
			mapErr(w, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"algo": algo, "hash": sum, "bytes": n})
}
