package main

// FTPS: servers reached by FTP over TLS (native build, 1.1.0-beta.3). Paths are ftps://user@host[:port]/folder.
// Everything after connecting (listing, preview, Open, copy both ways, New folder and file, Rename, Delete) is the
// same code as SFTP in remote.go, through the rfs interface; this file provides an rfs for FTPS.
//
// Rules:
//   - always encrypted: explicit TLS (AUTH TLS) on any port but 990, implicit TLS on 990; plain FTP is never used;
//   - the server's certificate is always checked against the system's trusted authorities and the server's name;
//     a certificate that fails the check is a hard stop with a clear message, never silently accepted;
//   - no user in the name means anonymous login, as in ftp:// web links; "anonymous" asks for no password;
//   - the password stays in memory, as for SFTP.
//
// FTP runs one command at a time on a connection, and a transfer blocks it. So listings and changes use one shared
// connection (one at a time), and every file read or written gets a short-lived connection of its own; a copy from
// one folder on a server to another on the same server therefore works.

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/textproto"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlaffaye/ftp"
)

// anonymousUser is the account name that needs no password.
const anonymousUser = "anonymous"

// ftpsRootCAs replaces the system's trusted authorities in tests. nil means the system's.
var ftpsRootCAs *x509.CertPool

// certUntrusted is a server whose certificate could not be checked the usual way (for example a NAS with a
// self-signed one). Like a new SSH server, it can be trusted by its fingerprint, once, by the person.
type certUntrusted struct {
	Conn, Host  string
	Fingerprint string // SHA-256 of the certificate the server showed
	Subject     string
	Issuer      string
	Reason      string
	Expires     time.Time
}

func (e *certUntrusted) Error() string {
	return "the certificate of " + e.Host + " could not be checked (" + e.Reason + "); its fingerprint is " + e.Fingerprint
}

// ftpsSpec works out user, host and port from an FTPS connection name.
func ftpsSpec(conn string) (hostSpec, error) {
	s := hostSpec{Conn: conn, Port: 21}
	rest := strings.TrimPrefix(conn, ftpsPrefix)
	if i := strings.LastIndexByte(rest, '@'); i >= 0 {
		s.User, rest = rest[:i], rest[i+1:]
	}
	if s.User == "" {
		s.User = anonymousUser
	}
	host, port := rest, ""
	if strings.HasPrefix(rest, "[") {
		if j := strings.IndexByte(rest, ']'); j > 0 {
			host, port = rest[1:j], strings.TrimPrefix(rest[j+1:], ":")
		}
	} else if strings.Count(rest, ":") == 1 {
		host, port, _ = strings.Cut(rest, ":")
	}
	if host == "" {
		return s, errors.New("no server name")
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return s, errors.New("the port must be a number from 1 to 65535")
		}
		s.Port = n
	}
	s.Host = host
	return s, nil
}

// isAnonymous says whether a login needs no password.
func isAnonymous(user string) bool {
	return strings.EqualFold(user, anonymousUser) || strings.EqualFold(user, "ftp")
}

// drainConn closes a data connection gently: after its last bytes it says it is done sending, then reads and drops
// whatever the server still sends (with TLS 1.3, session tickets arrive after the handshake and an upload never
// reads them) until the server closes, at most two seconds. Closing with unread data would make the system reset
// the connection, and the server would lose the end of an upload (seen with vsftpd: "426 Failure reading network
// stream").
type drainConn struct{ net.Conn }

func (d drainConn) Close() error {
	if tc, ok := d.Conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	_ = d.Conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.Copy(io.Discard, d.Conn)
	return d.Conn.Close()
}

// ftpsLogin holds what is needed to open another connection to the same server.
type ftpsLogin struct {
	spec  hostSpec
	pw    string
	addr  string // host (or the address found for a .local name) and port
	tlsc  *tls.Config
	debug io.Writer
}

func (l *ftpsLogin) dial() (*ftp.ServerConn, error) {
	opts := []ftp.DialOption{ftp.DialWithTimeout(15 * time.Second), ftp.DialWithShutTimeout(10 * time.Second)}
	if l.spec.Port == 990 {
		opts = append(opts, ftp.DialWithTLS(l.tlsc))
	} else {
		opts = append(opts, ftp.DialWithExplicitTLS(l.tlsc))
	}
	if l.debug != nil {
		opts = append(opts, ftp.DialWithDebugOutput(l.debug))
	}
	// Helical makes the connections itself: the first is the control connection (plain until AUTH TLS, or TLS
	// from the start on port 990), every later one a data connection, always TLS, resuming the control's session
	// (servers such as Rebex and FileZilla Server insist on that) and closed gently (drainConn).
	var dialed atomic.Int32
	d := &net.Dialer{Timeout: 15 * time.Second}
	opts = append(opts, ftp.DialWithDialFunc(func(network, addr string) (net.Conn, error) {
		raw, err := d.Dial(network, addr)
		if err != nil {
			return nil, err
		}
		if dialed.Add(1) == 1 {
			if l.spec.Port == 990 {
				tc := tls.Client(raw, l.tlsc)
				if err := tc.Handshake(); err != nil {
					raw.Close()
					return nil, err
				}
				return tc, nil
			}
			return raw, nil
		}
		return tls.Client(drainConn{raw}, l.tlsc), nil
	}))
	c, err := ftp.Dial(l.addr, opts...)
	if err != nil {
		return nil, err
	}
	pw := l.pw
	if isAnonymous(l.spec.User) && pw == "" {
		pw = "anonymous@"
	}
	if err := c.Login(l.spec.User, pw); err != nil {
		_ = c.Quit()
		return nil, err
	}
	return c, nil
}

// ftpsConnect opens (or reopens) an FTPS connection. pw may be empty for anonymous login; otherwise a password is
// asked for first. trust is a certificate fingerprint the person has just accepted (a self-signed server).
func ftpsConnect(conn, pw, trust string) error {
	spec, err := ftpsSpec(conn)
	if err != nil {
		return err
	}
	remotes.Lock()
	old := remotes.m[conn]
	remotes.Unlock()
	if pw == "" && old != nil {
		pw = old.pw
	}
	if pw == "" && !isAnonymous(spec.User) {
		return &loginNeeded{Conn: conn, User: spec.User, Host: spec.Host, Port: spec.Port}
	}
	host := spec.Host
	if _, lerr := net.LookupHost(host); lerr != nil && strings.HasSuffix(strings.ToLower(host), ".local") {
		if ip := getentHost(host); ip != "" {
			host = ip
		}
	}
	pinKey := net.JoinHostPort(spec.Host, strconv.Itoa(spec.Port))
	accepted := "" // the fingerprint that passed, when it passed by being pinned or just trusted
	tlsc := &tls.Config{
		ServerName:         spec.Host,
		RootCAs:            ftpsRootCAs,
		MinVersion:         tls.VersionTLS12,
		ClientSessionCache: tls.NewLRUClientSessionCache(16), // data connections resume the control's session
		// The certificate is checked here rather than by Go's default (InsecureSkipVerify only hands the check to
		// VerifyConnection, which runs on every connection, the data connections included): first the usual way,
		// against the trusted authorities and the server's name; failing that, against the one fingerprint this
		// computer trusts for this server (accepted by the person once, as for SSH), or the one just accepted.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			return checkFTPSCert(conn, spec, pinKey, trust, cs, &accepted)
		},
	}
	login := &ftpsLogin{spec: spec, pw: pw, addr: net.JoinHostPort(host, strconv.Itoa(spec.Port)), tlsc: tlsc}
	if dbg != nil {
		login.debug = &ftpDebug{} // with -debug: the conversation with the server, the password left out
		dbg.printf("ftps: connecting to %s as %s (port %d, %s TLS)", login.addr, spec.User, spec.Port,
			map[bool]string{true: "implicit", false: "explicit"}[spec.Port == 990])
	}
	c, err := login.dial()
	if err != nil {
		dbg.printf("ftps: connect failed: %v", err)
		return ftpsConnectErr(conn, spec, pw, err)
	}
	if accepted != "" && accepted == trust {
		if err := pinFTPSCert(pinKey, trust); err != nil {
			_ = c.Quit()
			return fmt.Errorf("could not remember the certificate: %v", err)
		}
	}
	f := &ftpsRFS{login: login, c: c}
	home, err := c.CurrentDir()
	if err != nil || !strings.HasPrefix(home, "/") {
		home = "/"
	}
	f.home = home
	rc := &rconn{spec: spec, pw: pw, sc: f, home: home, dead: make(chan struct{})}
	rc.ping = f.noop
	go rc.keepAlive()
	return addConn(conn, rc, old)
}

// ftpsConnectErr turns a failed connection into what the Servers dialog understands.
func ftpsConnectErr(conn string, spec hostSpec, pw string, err error) error {
	var cu *certUntrusted
	var cc *certChanged
	if errors.As(err, &cu) {
		return cu
	}
	if errors.As(err, &cc) {
		return cc
	}
	var te *textproto.Error
	if errors.As(err, &te) {
		switch {
		case (te.Code == ftp.StatusNotLoggedIn || te.Code == ftp.StatusInvalidCredentials) && !isAnonymous(spec.User):
			ln := &loginNeeded{Conn: conn, User: spec.User, Host: spec.Host, Port: spec.Port}
			if pw != "" {
				ln.Reason = "wrong"
			}
			return ln
		case te.Code == ftp.StatusNotLoggedIn || te.Code == ftp.StatusInvalidCredentials:
			return &serverSaid{spec.Host + " does not allow anonymous login"}
		case te.Code >= 500 && te.Code < 600 && te.Code != ftp.StatusNotLoggedIn:
			if strings.Contains(strings.ToUpper(te.Msg), "AUTH") || te.Code == ftp.StatusNotImplemented ||
				te.Code == ftp.StatusBadCommand || te.Code == ftp.StatusNotImplementedParameter {
				return &serverSaid{spec.Host + " does not offer FTPS (FTP with encryption), so Helical will not connect: " + te.Msg}
			}
		}
		return &serverSaid{"could not connect to " + spec.Host + ": " + te.Msg}
	}
	return fmt.Errorf("could not connect to %s: %v", spec.Host, err)
}

// certChanged is a server whose certificate is not the one trusted before. It is refused.
type certChanged struct {
	Conn, Host  string
	Fingerprint string // what it shows now
	File        string // where the trusted one is kept
}

func (e *certChanged) Error() string {
	return "not connected: the certificate of " + e.Host + " has changed since you trusted it (now " + e.Fingerprint +
		"). Someone may be pretending to be it, or it was given a new certificate. If you know it was, remove its line from " + e.File
}

// ftpsCertsFile keeps the certificates trusted by hand: one "host:port fingerprint" per line.
var ftpsCertsFile = func() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "helical", "ftps_certs")
}

var pinMu sync.Mutex

func pinnedFTPSCert(key string) string {
	pinMu.Lock()
	defer pinMu.Unlock()
	f := ftpsCertsFile()
	if f == "" {
		return ""
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		if k, fp, ok := strings.Cut(strings.TrimSpace(l), " "); ok && k == key {
			return strings.TrimSpace(fp)
		}
	}
	return ""
}

func pinFTPSCert(key, fp string) error {
	pinMu.Lock()
	defer pinMu.Unlock()
	f := ftpsCertsFile()
	if f == "" {
		return errors.New("no settings folder")
	}
	var keep []string
	if b, err := os.ReadFile(f); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, key+" ") {
				keep = append(keep, l)
			}
		}
	}
	keep = append(keep, key+" "+fp)
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(keep, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// checkFTPSCert is the certificate check for every FTPS connection (see ftpsConnect).
func checkFTPSCert(conn string, spec hostSpec, key, trust string, cs tls.ConnectionState, accepted *string) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("the server showed no certificate")
	}
	leaf := cs.PeerCertificates[0]
	inter := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		inter.AddCert(c)
	}
	_, verr := leaf.Verify(x509.VerifyOptions{Roots: ftpsRootCAs, Intermediates: inter, DNSName: spec.Host})
	if verr == nil {
		return nil
	}
	sum := sha256.Sum256(leaf.Raw)
	fp := colonHex(sum[:])
	pinned := pinnedFTPSCert(key)
	switch {
	case fp == pinned:
		*accepted = fp
		return nil
	case pinned != "":
		return &certChanged{Conn: conn, Host: spec.Host, Fingerprint: fp, File: ftpsCertsFile()}
	case trust != "" && fp == trust:
		*accepted = fp
		return nil
	}
	cu := &certUntrusted{Conn: conn, Host: spec.Host, Reason: certReason(verr), Fingerprint: fp,
		Subject: leaf.Subject.CommonName, Issuer: leaf.Issuer.CommonName, Expires: leaf.NotAfter}
	if cu.Subject == "" && len(leaf.DNSNames) > 0 {
		cu.Subject = leaf.DNSNames[0]
	}
	return cu
}

func certReason(err error) string {
	var ua x509.UnknownAuthorityError
	var hn x509.HostnameError
	var inv x509.CertificateInvalidError
	switch {
	case errors.As(err, &hn):
		return "it was issued for a different name"
	case errors.As(err, &inv) && inv.Reason == x509.Expired:
		return "it has expired or is not valid yet"
	case errors.As(err, &ua):
		return "it is not signed by an authority this computer trusts; it may be self-signed"
	}
	return "it did not pass the check"
}

func colonHex(b []byte) string {
	const hx = "0123456789ABCDEF"
	out := make([]byte, 0, len(b)*3)
	for i, c := range b {
		if i > 0 {
			out = append(out, ':')
		}
		out = append(out, hx[c>>4], hx[c&15])
	}
	return string(out)
}

// ftpsLost says whether err means an FTP connection is gone.
func ftpsLost(err error) bool {
	var te *textproto.Error
	if errors.As(err, &te) {
		return te.Code == ftp.StatusNotAvailable // 421: the server is closing the connection
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	m := err.Error()
	return strings.Contains(m, "connection reset") || strings.Contains(m, "broken pipe")
}

// ftpsFriendly turns FTP refusals into fs.ErrNotExist or fs.ErrPermission where they clearly are one; nil otherwise.
func ftpsFriendly(err error) error {
	var te *textproto.Error
	if !errors.As(err, &te) {
		return nil
	}
	m := strings.ToLower(te.Msg)
	switch te.Code {
	case ftp.StatusNotLoggedIn, ftp.StatusFileActionIgnored:
		if strings.Contains(m, "exist") || strings.Contains(m, "no such") || strings.Contains(m, "not found") {
			return fs.ErrNotExist
		}
		return fs.ErrPermission
	case ftp.StatusFileUnavailable:
		if strings.Contains(m, "permission") || strings.Contains(m, "denied") || strings.Contains(m, "not allowed") {
			return fs.ErrPermission
		}
		if strings.Contains(m, "exist") && !strings.Contains(m, "not exist") && !strings.Contains(m, "n't exist") {
			return fs.ErrExist
		}
		return fs.ErrNotExist
	case ftp.StatusBadFileName:
		return fs.ErrPermission
	}
	return nil
}

// ---------- the files on an FTPS server ----------

type ftpsRFS struct {
	login *ftpsLogin
	home  string
	mu    sync.Mutex // one command at a time on c
	c     *ftp.ServerConn
}

// ftpInfo is an FTP listing entry as an fs.FileInfo.
type ftpInfo struct {
	name string
	size int64
	mod  time.Time
	mode fs.FileMode
}

func (f ftpInfo) Name() string       { return f.name }
func (f ftpInfo) Size() int64        { return f.size }
func (f ftpInfo) Mode() fs.FileMode  { return f.mode }
func (f ftpInfo) ModTime() time.Time { return f.mod }
func (f ftpInfo) IsDir() bool        { return f.mode.IsDir() }
func (f ftpInfo) Sys() any           { return nil }

func entryInfo(name string, e *ftp.Entry) ftpInfo {
	fi := ftpInfo{name: name, mod: e.Time, mode: 0o644}
	switch e.Type {
	case ftp.EntryTypeFolder:
		fi.mode = fs.ModeDir | 0o755
	case ftp.EntryTypeLink:
		fi.mode = fs.ModeSymlink | 0o777
	default:
		if e.Size > 1<<62 {
			fi.size = 1 << 62
		} else {
			fi.size = int64(e.Size)
		}
	}
	return fi
}

// noop keeps an idle connection open (servers drop idle ones). Skipped while a command is running.
func (f *ftpsRFS) noop() error {
	if !f.mu.TryLock() {
		return nil
	}
	defer f.mu.Unlock()
	return f.c.NoOp()
}

// Getwd answers with the starting folder after one round trip, so it also tells whether the connection is alive.
func (f *ftpsRFS) Getwd() (string, error) {
	f.mu.Lock()
	err := f.c.NoOp()
	f.mu.Unlock()
	if err != nil {
		return "", err
	}
	return f.home, nil
}

// Close ends the connection. If a command is still waiting for a server that stopped answering, the connection is
// closed under it anyway (that command then fails), so Disconnect never hangs.
func (f *ftpsRFS) Close() error {
	if f.mu.TryLock() {
		defer f.mu.Unlock()
	}
	return f.c.Quit()
}

// ReadDir lists a folder ("." and ".." left out).
func (f *ftpsRFS) ReadDir(p string) ([]fs.FileInfo, error) {
	f.mu.Lock()
	es, err := f.c.List(p)
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := make([]fs.FileInfo, 0, len(es))
	for _, e := range es {
		name := path.Base(e.Name) // some servers answer with full paths
		if name == "." || name == ".." || name == "/" || name == "" {
			continue
		}
		out = append(out, entryInfo(name, e))
	}
	return out, nil
}

// entry finds one item: by MLST where the server has it, otherwise in its folder's listing.
func (f *ftpsRFS) entry(p string) (*ftp.Entry, error) {
	p = path.Clean("/" + p)
	if p == "/" {
		return &ftp.Entry{Name: "/", Type: ftp.EntryTypeFolder}, nil
	}
	f.mu.Lock()
	e, err := f.c.GetEntry(p)
	f.mu.Unlock()
	var te *textproto.Error
	if err == nil && e != nil {
		return e, nil
	}
	if err != nil && !(errors.As(err, &te) && (te.Code == ftp.StatusNotImplemented || te.Code == ftp.StatusBadCommand || te.Code == ftp.StatusNotImplementedParameter)) {
		if fe := ftpsFriendly(err); fe != nil {
			return nil, fe
		}
		if connLost(err) {
			return nil, err
		}
	}
	// No MLST: ask the item itself, because a folder's listing may leave out hidden names (vsftpd does) and
	// Helical's own hidden part files must be found. SIZE answers for files, CWD for folders.
	f.mu.Lock()
	defer f.mu.Unlock()
	if n, serr := f.c.FileSize(p); serr == nil {
		e := &ftp.Entry{Name: path.Base(p), Type: ftp.EntryTypeFile, Size: uint64(max(n, 0))}
		if f.c.IsGetTimeSupported() {
			if t, terr := f.c.GetTime(p); terr == nil {
				e.Time = t
			}
		}
		if e.Time.IsZero() { // no MDTM: the listing has a date (and says if it is a link)
			if es, lerr := f.c.List(path.Dir(p)); lerr == nil {
				for _, le := range es {
					if path.Base(le.Name) == e.Name {
						e.Time = le.Time
						if le.Type == ftp.EntryTypeLink {
							e.Type, e.Target = le.Type, le.Target
						}
					}
				}
			}
		}
		return e, nil
	} else if connLost(serr) {
		return nil, serr
	}
	if f.c.ChangeDir(p) == nil {
		_ = f.c.ChangeDir(f.home)
		e := &ftp.Entry{Name: path.Base(p), Type: ftp.EntryTypeFolder}
		if es, lerr := f.c.List(path.Dir(p)); lerr == nil {
			for _, le := range es {
				if path.Base(le.Name) == e.Name {
					e.Time = le.Time
					if le.Type == ftp.EntryTypeLink {
						e.Type, e.Target = le.Type, le.Target
					}
				}
			}
		}
		return e, nil
	}
	return nil, fs.ErrNotExist
}

func (f *ftpsRFS) Lstat(p string) (fs.FileInfo, error) {
	e, err := f.entry(p)
	if err != nil {
		return nil, err
	}
	return entryInfo(path.Base(path.Clean("/"+p)), e), nil
}

// Stat follows a link: a link that can be opened as a folder is a folder, otherwise a file of the size the server
// gives for it.
func (f *ftpsRFS) Stat(p string) (fs.FileInfo, error) {
	fi, err := f.Lstat(p)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		return fi, err
	}
	info := ftpInfo{name: fi.Name(), mod: fi.ModTime(), mode: 0o644}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.c.ChangeDir(p) == nil {
		_ = f.c.ChangeDir(f.home)
		info.mode = fs.ModeDir | 0o755
		return info, nil
	}
	n, err := f.c.FileSize(p)
	if err != nil {
		return nil, fs.ErrNotExist // a link to nothing
	}
	info.size = n
	return info, nil
}

// Open reads a file over a connection of its own.
func (f *ftpsRFS) Open(p string) (io.ReadCloser, error) {
	c, err := f.login.dial()
	if err != nil {
		return nil, err
	}
	r, err := c.Retr(p)
	if err != nil {
		_ = c.Quit()
		return nil, err
	}
	return &ftpReader{r: r, c: c}, nil
}

type ftpReader struct {
	r *ftp.Response
	c *ftp.ServerConn
}

func (r *ftpReader) Read(b []byte) (int, error) { return r.r.Read(b) }
func (r *ftpReader) Close() error {
	err := r.r.Close()
	_ = r.c.Quit()
	return err
}

// CreateExcl writes a new file over a connection of its own. FTP cannot refuse to overwrite, so the name is
// checked first; Helical writes to a hidden temporary name and checks again before renaming, as for SFTP.
func (f *ftpsRFS) CreateExcl(p string) (io.WriteCloser, error) {
	if _, err := f.Lstat(p); err == nil {
		return nil, fs.ErrExist
	}
	c, err := f.login.dial()
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	w := &ftpWriter{pw: pw, done: make(chan error, 1)}
	go func() {
		err := c.Stor(p, pr)
		_ = pr.CloseWithError(errOr(err, io.ErrClosedPipe))
		_ = c.Quit()
		w.done <- err
	}()
	return w, nil
}

func errOr(err, def error) error {
	if err != nil {
		return err
	}
	return def
}

type ftpWriter struct {
	pw   *io.PipeWriter
	done chan error
}

func (w *ftpWriter) Write(b []byte) (int, error) { return w.pw.Write(b) }
func (w *ftpWriter) Close() error {
	_ = w.pw.Close()
	select {
	case err := <-w.done:
		return err
	case <-time.After(2 * time.Minute):
		return errors.New("the server did not confirm the upload")
	}
}

func (f *ftpsRFS) Mkdir(p string) error {
	if _, err := f.Lstat(p); err == nil {
		return fs.ErrExist
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.c.MakeDir(p)
}

func (f *ftpsRFS) Remove(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.c.Delete(p)
}

func (f *ftpsRFS) RemoveDirectory(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.c.RemoveDir(p)
}

func (f *ftpsRFS) Rename(a, b string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.c.Rename(a, b)
}

func (f *ftpsRFS) ReadLink(p string) (string, error) {
	e, err := f.entry(p)
	if err != nil {
		return "", err
	}
	if e.Type != ftp.EntryTypeLink || e.Target == "" {
		return "", errors.New("the server does not say where this link points")
	}
	return e.Target, nil
}

var errFTPSNoLinks = errors.New("links cannot be made on an FTPS server")

func (f *ftpsRFS) Symlink(string, string) error { return errFTPSNoLinks }

// Chtimes keeps a copied file's date where the server allows setting it (MFMT); otherwise the date of the copy is
// the server's, and nothing fails.
func (f *ftpsRFS) Chtimes(p string, t time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.c.IsSetTimeSupported() {
		_ = f.c.SetTime(p, t)
	}
	return nil
}

// ftpDebug writes the FTP conversation to the -debug log, a line at a time, with the password replaced and at most
// ftpDebugMax lines in all (a big listing would otherwise fill it).
type ftpDebug struct {
	mu  sync.Mutex
	buf []byte
}

const ftpDebugMax = 3000

var ftpDebugLines int

func (d *ftpDebug) Write(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.buf = append(d.buf, b...)
	for {
		i := bytes.IndexByte(d.buf, '\n')
		if i < 0 {
			if len(d.buf) > 4096 { // not text (or no line ends): drop it
				d.buf = d.buf[:0]
			}
			return len(b), nil
		}
		line := strings.TrimRight(string(d.buf[:i]), "\r")
		d.buf = d.buf[i+1:]
		if strings.HasPrefix(strings.ToUpper(line), "PASS ") {
			line = "PASS (left out)"
		}
		if ftpDebugLines++; ftpDebugLines <= ftpDebugMax {
			dbg.printf("ftp: %s", line)
		} else if ftpDebugLines == ftpDebugMax+1 {
			dbg.printf("ftp: (no more lines logged)")
		}
	}
}
