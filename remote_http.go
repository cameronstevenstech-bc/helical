package main

// HTTP endpoints for servers (browser build): the Servers list, connect (password and fingerprint), disconnect.
// They sit behind the same per-run token, Host check and JSON-only rule as everything else under /api/.

import (
	"errors"
	"net/http"
)

// cleanAny validates an incoming path: a server path (normalised) or an absolute path on this computer.
func cleanAny(p string) (string, error) {
	if isRemote(p) {
		conn, rp, ok := splitRemote(p)
		if !ok {
			return "", errors.New("not a valid server path")
		}
		return remoteJoin(conn, rp), nil
	}
	return cleanAbs(p)
}

// writeRemoteErr answers with what the page needs to ask for a password or a fingerprint. It returns false when
// err is not one of those, so the caller reports it as usual.
func writeRemoteErr(w http.ResponseWriter, err error) bool {
	var ln *loginNeeded
	var hu *hostUnknown
	var hc *hostChanged
	switch {
	case errors.As(err, &ln):
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "need_login", "message": "Log in to " + ln.Host,
			"conn": ln.Conn, "user": ln.User, "host": ln.Host, "port": ln.Port, "reason": ln.Reason})
	case errors.As(err, &hu):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "host_unknown", "message": hu.Error(),
			"conn": hu.Conn, "host": hu.Host, "fingerprint": hu.Fingerprint, "keyType": hu.KeyType})
	case errors.As(err, &hc):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "host_changed", "message": hc.Error(),
			"conn": hc.Conn, "host": hc.Host, "fingerprint": hc.Fingerprint, "file": hc.File})
	case errors.Is(err, errNotOnServer):
		writeErr(w, http.StatusBadRequest, "not_on_server", "This is not available for folders on a server yet.")
	default:
		return false
	}
	return true
}

func (s *server) handleServers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method", "GET only")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": serverList()})
}

func validConn(c string) bool {
	conn, rp, ok := splitRemote(remotePrefix + c)
	return ok && conn == c && rp == "/"
}

// handleServerConnect connects. Password and trust are optional: keys and the ssh agent are tried first, and the
// page sends the fingerprint back only after the person has accepted it.
func (s *server) handleServerConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Conn     string `json:"conn"`
		Password string `json:"password"`
		Trust    string `json:"trust"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if !validConn(req.Conn) {
		writeErr(w, http.StatusBadRequest, "bad_server", "type a server as name, or user@name, or user@name:port")
		return
	}
	if err := remoteConnect(req.Conn, req.Password, req.Trust); err != nil {
		if !writeRemoteErr(w, err) {
			writeErr(w, http.StatusBadGateway, "connect_failed", err.Error())
		}
		return
	}
	home, err := remoteHome(req.Conn)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "connect_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": home})
}

func (s *server) handleServerDisconnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Conn   string `json:"conn"`
		Forget bool   `json:"forget"` // also remove it from the recent list
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if !validConn(req.Conn) {
		writeErr(w, http.StatusBadRequest, "bad_server", "unknown server")
		return
	}
	remoteDisconnect(req.Conn)
	if req.Forget {
		forgetServer(req.Conn)
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": serverList()})
}

// handleRemoteList is /api/list for a folder on a server.
func (s *server) handleRemoteList(w http.ResponseWriter, r *http.Request, raw string) {
	p, err := cleanAny(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_path", err.Error())
		return
	}
	if r.URL.Query().Get("flatten") == "1" {
		writeErr(w, http.StatusBadRequest, "not_on_server", "Flatten is not available for folders on a server yet.")
		return
	}
	es, skipped, trunc, err := remoteList(p, r.URL.Query().Get("hidden") == "1", s.limit())
	if err != nil {
		if !writeRemoteErr(w, err) {
			mapErr(w, err)
		}
		return
	}
	resp := &listResp{Path: p, Crumbs: remoteCrumbs(p), Entries: es, Skipped: skipped, Truncated: trunc}
	if parent := remoteParent(p); parent != "" {
		resp.Parent, resp.HasParent = parent, true
	}
	writeJSON(w, http.StatusOK, resp)
}

// openRemote opens a file from a server in its usual program, from a temporary downloaded copy.
func (s *server) openRemote(w http.ResponseWriter, raw string, reveal bool) {
	p, err := cleanAny(raw)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_path", err.Error())
		return
	}
	if reveal {
		writeErr(w, http.StatusBadRequest, "not_on_server", "Show in folder works for files on this computer only.")
		return
	}
	if !s.cfg.AllowExec && blockedExts[extOf(remoteName(p))] {
		writeErr(w, http.StatusConflict, "blocked", "this file type can run code, so it is not opened from a server")
		return
	}
	rp, err := realFile(p)
	if err == nil {
		err = shellOpen(rp)
	}
	if err != nil {
		if !writeRemoteErr(w, err) {
			writeErr(w, http.StatusInternalServerError, "open_failed", err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
