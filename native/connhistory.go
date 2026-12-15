package main

// History in the Connect boxes (Cameron, 15 Dec 2026): the servers typed before, offered again with ↑/↓ and as a
// short list under the field, filtered by what is typed. Each box shows its own kind (SFTP, FTPS with an account,
// FTPS anonymously). A name is kept only once the server answered (connected, or refused: a wrong password, a
// certificate to accept, a host key, an FTP refusal), so typing mistakes that reached nothing are not offered back.
// The last 50 are kept, newest first. No passwords, nothing else. Forget in the Servers menu removes a name here too.

import (
	"errors"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const historyMax = 50

var historyFile = func() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "helical", "connect_history")
}

var historyMu sync.Mutex

func readHistory() []string {
	f := historyFile()
	if f == "" {
		return nil
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func writeHistory(list []string) {
	f := historyFile()
	if f == "" || os.MkdirAll(filepath.Dir(f), 0o700) != nil {
		return
	}
	tmp := f + ".tmp"
	if os.WriteFile(tmp, []byte(strings.Join(list, "\n")+"\n"), 0o600) == nil {
		if os.Rename(tmp, f) != nil {
			_ = os.Remove(tmp)
		}
	}
}

// historyAdd puts a connection name at the top of the history.
func historyAdd(conn string) {
	historyMu.Lock()
	defer historyMu.Unlock()
	out := []string{conn}
	for _, c := range readHistory() {
		if c != conn && len(out) < historyMax {
			out = append(out, c)
		}
	}
	writeHistory(out)
}

// historyRemove takes a connection name out of the history.
func historyRemove(conn string) {
	historyMu.Lock()
	defer historyMu.Unlock()
	old := readHistory()
	var out []string
	for _, c := range old {
		if c != conn {
			out = append(out, c)
		}
	}
	if len(out) != len(old) {
		writeHistory(out)
	}
}

// connProto is the Connect box a connection name belongs to: "sftp", "ftps" or "ftps-anon".
func connProto(conn string) string {
	if !isFTPSConn(conn) {
		return "sftp"
	}
	rest := strings.TrimPrefix(conn, ftpsPrefix)
	if u, _, ok := strings.Cut(rest, "@"); !ok || isAnonymous(u) {
		return "ftps-anon"
	}
	return "ftps"
}

// historyText is what a connection name looks like typed in its box.
func historyText(conn string) string {
	rest := strings.TrimPrefix(conn, ftpsPrefix)
	if connProto(conn) == "ftps-anon" {
		if _, h, ok := strings.Cut(rest, "@"); ok {
			return h
		}
	}
	return rest
}

// historyFor lists, newest first, the history of one box, as typed in it.
func historyFor(proto string) []string {
	historyMu.Lock()
	list := readHistory()
	historyMu.Unlock()
	var out []string
	for _, c := range list {
		if connProto(c) == proto {
			out = append(out, historyText(c))
		}
	}
	return out
}

// historyFilter keeps the entries that contain filter (any case).
func historyFilter(list []string, filter string) []string {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return list
	}
	var out []string
	for _, t := range list {
		if strings.Contains(strings.ToLower(t), filter) {
			out = append(out, t)
		}
	}
	return out
}

// historyConn turns an entry of a box back into its connection name.
func historyConn(proto, text string) string {
	c, _ := serverConn(text, proto)
	return c
}

// serverAnswered says whether a failed connection got as far as the server answering.
func serverAnswered(conn string, err error) bool {
	var ln *loginNeeded
	var hu *hostUnknown
	var hc *hostChanged
	var cu *certUntrusted
	var cc *certChanged
	var te *textproto.Error
	var ss *serverSaid
	switch {
	case errors.As(err, &ln):
		return !isFTPSConn(conn) || ln.Reason == "wrong" // FTPS asks for the password before connecting
	case errors.As(err, &hu), errors.As(err, &hc), errors.As(err, &cu), errors.As(err, &cc), errors.As(err, &te), errors.As(err, &ss):
		return true
	}
	return false
}

// serverSaid is a refusal put into words by Helical from the server's own answer.
type serverSaid struct{ msg string }

func (e *serverSaid) Error() string { return e.msg }
