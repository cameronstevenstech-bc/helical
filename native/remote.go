package main

// Folders on a server, over SFTP (1.1) and, in the native build, FTPS (1.1.0-beta.3, ftps.go). This copy has
// moved on from the browser build's (frozen at 1.0): every server operation goes through the rfs interface, which
// SFTP and FTPS both provide.
//
// A server path looks like sftp://name/home/me/Music. "name" is a Host from ~/.ssh/config, or user@host[:port]
// typed by the person. The path after it is the path on the server (always with forward slashes).
//
// Rules:
//   - a password is asked for when it is needed and kept in memory only, for this run; it is never written to disk
//   - the first time a server is met its fingerprint is shown and must be accepted; it is then saved in
//     helical's own known_hosts file (~/.ssh/known_hosts is read too, never written). A server whose key has
//     changed is refused, with no way round it in the program
//   - nothing is overwritten: a taken name gets "(copy)", uploads go to a hidden temporary name and are renamed
//     into place only once complete and the size checked
//   - links are copied as links, never followed
//   - Move, Zip, Flatten, playlists and folder sizes are not available on a server yet; they say so

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	hexenc "encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

const remotePrefix = "sftp://"

// ftpsPrefix marks a server reached by FTPS (ftps.go). Its connection names keep the prefix ("ftps://user@host"),
// so an SFTP and an FTPS connection to the same machine never share a name, and the protocol shows in the path bar.
const ftpsPrefix = "ftps://"

func isRemote(p string) bool {
	return strings.HasPrefix(p, remotePrefix) || strings.HasPrefix(p, ftpsPrefix)
}

// isFTPSConn says whether a connection name is an FTPS one.
func isFTPSConn(conn string) bool { return strings.HasPrefix(conn, ftpsPrefix) }

// splitRemote turns sftp://name/a/b into ("name", "/a/b") and ftps://name/a/b into ("ftps://name", "/a/b").
// The bare server is its root folder "/".
func splitRemote(p string) (conn, rp string, ok bool) {
	if !isRemote(p) || strings.ContainsRune(p, 0) {
		return "", "", false
	}
	pre := remotePrefix
	if strings.HasPrefix(p, ftpsPrefix) {
		pre = ftpsPrefix
	}
	rest := p[len(pre):]
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		conn, rp = rest[:i], rest[i:]
	} else {
		conn, rp = rest, "/"
	}
	if conn == "" || len(conn) > 300 || strings.ContainsAny(conn, " \t\r\n\\?#/") {
		return "", "", false
	}
	if pre == ftpsPrefix {
		conn = ftpsPrefix + conn
	}
	return conn, path.Clean(rp), true
}

// remoteJoin is the inverse of splitRemote.
func remoteJoin(conn, rp string) string {
	pre := remotePrefix
	if isFTPSConn(conn) {
		pre = ""
	}
	rp = path.Clean("/" + rp)
	if rp == "/" {
		return pre + conn + "/"
	}
	return pre + conn + rp
}

// remoteName is the last part of a server path ("name" for its root).
func remoteName(p string) string {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return p
	}
	if rp == "/" {
		return conn
	}
	return path.Base(rp)
}

// ---------- errors the page understands ----------

// loginNeeded says the server needs a password (or a first connection).
type loginNeeded struct {
	Conn, User, Host string
	Port             int
	Reason           string // "" or "wrong": the last password was refused
}

func (e *loginNeeded) Error() string { return "a password is needed for " + e.Conn }

// hostUnknown is the first meeting with a server: its fingerprint must be accepted.
type hostUnknown struct {
	Conn, Host  string
	Fingerprint string
	KeyType     string
}

func (e *hostUnknown) Error() string {
	return "this server is new: check its fingerprint " + e.Fingerprint
}

// hostChanged is a server whose key is not the one saved before. It is refused.
type hostChanged struct {
	Conn, Host  string
	Fingerprint string
	File        string // the known_hosts file that holds the old key
}

func (e *hostChanged) Error() string {
	return "the server's identity has changed since you last connected (new fingerprint " + e.Fingerprint +
		"). This can mean someone is pretending to be it, or it was reinstalled. Not connected. If you know it was reinstalled, remove its old line from " + e.File
}

var errNotOnServer = errors.New("not available for folders on a server yet")

// ---------- ~/.ssh/config ----------

type sshBlock struct {
	patterns []string
	opts     map[string][]string // lower-case keyword -> values in order
}

// readSSHConfig reads the Host blocks of an ssh config file. Match blocks and Include are skipped (said plainly in
// the docs): the common Host/HostName/User/Port/IdentityFile lines are what is needed here.
func readSSHConfig(file string) []sshBlock {
	b, err := os.ReadFile(file)
	if err != nil || len(b) > 1<<20 {
		return nil
	}
	var out []sshBlock
	cur := &sshBlock{patterns: []string{"*"}, opts: map[string][]string{}} // lines before any Host apply to all
	skipping := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val := line, ""
		if i := strings.IndexAny(line, " \t="); i >= 0 {
			key, val = line[:i], strings.TrimSpace(strings.TrimLeft(line[i:], " \t="))
		}
		val = strings.Trim(val, `"`)
		switch strings.ToLower(key) {
		case "host":
			out = append(out, *cur)
			cur = &sshBlock{patterns: strings.Fields(val), opts: map[string][]string{}}
			skipping = false
			continue
		case "match":
			out = append(out, *cur)
			cur = &sshBlock{opts: map[string][]string{}}
			skipping = true
			continue
		}
		if !skipping {
			k := strings.ToLower(key)
			cur.opts[k] = append(cur.opts[k], val)
		}
	}
	return append(out, *cur)
}

func (b sshBlock) matches(alias string) bool {
	hit := false
	for _, p := range b.patterns {
		neg := strings.HasPrefix(p, "!")
		if ok, _ := path.Match(strings.ToLower(strings.TrimPrefix(p, "!")), strings.ToLower(alias)); ok {
			if neg {
				return false
			}
			hit = true
		}
	}
	return hit
}

// sshConfigFile is a variable so tests can point it elsewhere.
var sshConfigFile = func() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".ssh", "config")
}

// sshConfigHosts lists the plain Host names (no wildcards) in ~/.ssh/config, in file order.
func sshConfigHosts() []string {
	var out []string
	seen := map[string]bool{}
	for _, b := range readSSHConfig(sshConfigFile()) {
		for _, p := range b.patterns {
			if p == "" || strings.ContainsAny(p, "*?!") || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// sshConfigLookup returns the first value of each keyword for alias, as ssh does (the first match wins).
func sshConfigLookup(alias string) map[string]string {
	got := map[string]string{}
	for _, b := range readSSHConfig(sshConfigFile()) {
		if !b.matches(alias) {
			continue
		}
		for k, vs := range b.opts {
			if _, done := got[k]; !done && len(vs) > 0 {
				got[k] = vs[0]
			}
		}
	}
	return got
}

// ---------- where a name points ----------

type hostSpec struct {
	Conn  string // as it appears in paths
	Alias string // the ~/.ssh/config Host, if any
	Host  string // what is dialled
	User  string
	Port  int
	Keys  []string // private key files to try
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") || p == "~" {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

func localUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		n := u.Username
		if i := strings.LastIndexAny(n, `\/`); i >= 0 { // Windows: DOMAIN\name
			n = n[i+1:]
		}
		return n
	}
	return os.Getenv("USER")
}

// resolveSpec works out user, host and port for a connection name.
func resolveSpec(conn string) (hostSpec, error) {
	if isFTPSConn(conn) {
		return ftpsSpec(conn)
	}
	s := hostSpec{Conn: conn, Port: 22}
	rest := conn
	if i := strings.LastIndexByte(rest, '@'); i >= 0 {
		s.User, rest = rest[:i], rest[i+1:]
	}
	host, port := rest, ""
	if strings.HasPrefix(rest, "[") { // [::1]:2222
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
	cfg := sshConfigLookup(host)
	if hn := cfg["hostname"]; hn != "" {
		s.Alias, s.Host = host, strings.ReplaceAll(hn, "%h", host)
	}
	if s.User == "" {
		s.User = cfg["user"]
	}
	if s.User == "" {
		s.User = localUser()
	}
	if port == "" && cfg["port"] != "" {
		if n, err := strconv.Atoi(cfg["port"]); err == nil && n > 0 && n < 65536 {
			s.Port = n
		}
	}
	if f := cfg["identityfile"]; f != "" {
		s.Keys = append(s.Keys, expandHome(f))
	}
	if h, err := os.UserHomeDir(); err == nil {
		for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			s.Keys = append(s.Keys, filepath.Join(h, ".ssh", n))
		}
	}
	return s, nil
}

// dialHost connects to host:port. A name ending in .local that the normal lookup cannot find (programs built
// without cgo on Linux cannot use mDNS) is looked up again with getent, which asks the system's resolver.
func dialHost(host string, port int) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	c, err := d.Dial("tcp", addr)
	if err == nil {
		return c, nil
	}
	var dnsErr *net.DNSError
	if runtime.GOOS == "linux" && strings.HasSuffix(strings.ToLower(host), ".local") && errors.As(err, &dnsErr) {
		if ip := getentHost(host); ip != "" {
			return d.Dial("tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
		}
		return nil, fmt.Errorf("%s could not be found on your network. Try its IP address instead (on the Pi: hostname -I)", host)
	}
	if errors.As(err, &dnsErr) {
		return nil, fmt.Errorf("%s could not be found. Check the name, or use its IP address", host)
	}
	var op *net.OpError
	if errors.As(err, &op) && strings.Contains(err.Error(), "refused") {
		return nil, fmt.Errorf("%s answered but nothing is listening on port %d. Is SSH turned on? (On a Raspberry Pi: sudo raspi-config, Interface Options, SSH)", host, port)
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return nil, fmt.Errorf("%s did not answer. Is it switched on and on this network?", host)
	}
	return nil, err
}

func getentHost(host string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "getent", "ahostsv4", host).Output()
	if err != nil {
		out, err = exec.CommandContext(ctx, "getent", "hosts", host).Output()
		if err != nil {
			return ""
		}
	}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) > 0 && net.ParseIP(f[0]) != nil {
			return f[0]
		}
	}
	return ""
}

// ---------- host keys ----------

// knownHostsFile is helical's own list of accepted servers. A variable so tests can point it elsewhere.
var knownHostsFile = func() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "helical", "known_hosts")
}

var userKnownHosts = func() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".ssh", "known_hosts")
}

func fingerprint(k ssh.PublicKey) string { return ssh.FingerprintSHA256(k) }

// Preferred host key types when none is known yet: the same order OpenSSH uses (ED25519 first). The library's own
// default puts ED25519 last, which would show a different fingerprint from the one ssh shows for the same server.
var defaultHostKeyAlgos = []string{
	ssh.KeyAlgoED25519,
	ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521,
	ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
}

// probeKey is a throwaway key used only to ask a known_hosts file which key types it holds for a server.
var probeKey = sync.OnceValue(func() ssh.PublicKey {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil
	}
	return s.PublicKey()
})

// hostKeyAlgos asks for the key types already saved for this server first (as OpenSSH does), so a server known to
// ssh is checked against the key ssh saved, then the usual order.
func hostKeyAlgos(hostport string, remote net.Addr) []string {
	var files []string
	for _, f := range []string{userKnownHosts(), knownHostsFile()} {
		if f != "" {
			if _, err := os.Stat(f); err == nil {
				files = append(files, f)
			}
		}
	}
	var known []string
	if pk := probeKey(); pk != nil && len(files) > 0 {
		if cb, err := knownhosts.New(files...); err == nil {
			var ke *knownhosts.KeyError
			if err := cb(hostport, remote, pk); errors.As(err, &ke) {
				for _, w := range ke.Want {
					switch t := w.Key.Type(); t {
					case ssh.KeyAlgoRSA:
						known = append(known, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
					default:
						known = append(known, t)
					}
				}
			}
		}
	}
	out, seen := []string{}, map[string]bool{}
	for _, a := range append(known, defaultHostKeyAlgos...) {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}

var khMu sync.Mutex

// hostKeyCheck accepts a key found in either known_hosts file, saves a new key only when its fingerprint is the
// one the person accepted (trust), and refuses a changed key.
func hostKeyCheck(spec hostSpec, trust string) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		khMu.Lock()
		defer khMu.Unlock()
		own := knownHostsFile()
		var files []string
		for _, f := range []string{userKnownHosts(), own} {
			if f != "" {
				if _, err := os.Stat(f); err == nil {
					files = append(files, f)
				}
			}
		}
		fp := fingerprint(key)
		if len(files) > 0 {
			cb, err := knownhosts.New(files...)
			if err != nil {
				return fmt.Errorf("a known_hosts file could not be read: %v", err)
			}
			err = cb(hostname, remote, key)
			if err == nil {
				return nil
			}
			var ke *knownhosts.KeyError
			if !errors.As(err, &ke) {
				return err
			}
			if len(ke.Want) > 0 {
				// a different key of the SAME type is a changed server; a key of another type (the server offered a
				// type we had not saved) is treated as changed too, which is the safe choice
				return &hostChanged{Conn: spec.Conn, Host: spec.Host, Fingerprint: fp, File: ke.Want[0].Filename}
			}
		}
		if trust == "" || trust != fp {
			return &hostUnknown{Conn: spec.Conn, Host: spec.Host, Fingerprint: fp, KeyType: key.Type()}
		}
		if own == "" {
			return errors.New("there is nowhere to save the server's fingerprint")
		}
		if err := os.MkdirAll(filepath.Dir(own), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(own, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		names := []string{knownhosts.Normalize(hostname)}
		if spec.Alias != "" && spec.Alias != spec.Host {
			names = append(names, knownhosts.Normalize(net.JoinHostPort(spec.Alias, strconv.Itoa(spec.Port))))
		}
		_, werr := fmt.Fprintln(f, knownhosts.Line(names, key))
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		return werr
	}
}

// ---------- connections ----------

type rconn struct {
	spec hostSpec
	pw   string // kept in memory for this run only, to reconnect after a drop
	cli  *ssh.Client
	sc   rfs // the server's files: SFTP (sftpRFS) or FTPS (ftpsRFS)
	ping func() error
	home string
	dead chan struct{}
}

// rfs is what Helical needs from a server's files. SFTP and FTPS both provide it.
type rfs interface {
	Lstat(p string) (fs.FileInfo, error)
	Stat(p string) (fs.FileInfo, error)
	ReadDir(p string) ([]fs.FileInfo, error)
	Open(p string) (io.ReadCloser, error)
	CreateExcl(p string) (io.WriteCloser, error)
	Mkdir(p string) error
	Remove(p string) error
	RemoveDirectory(p string) error
	Rename(a, b string) error
	ReadLink(p string) (string, error)
	Symlink(target, p string) error
	Chtimes(p string, t time.Time) error
	Getwd() (string, error)
	Close() error
}

// sftpRFS is an SFTP session as an rfs.
type sftpRFS struct{ *sftp.Client }

func (s sftpRFS) ReadDir(p string) ([]fs.FileInfo, error) { return s.Client.ReadDir(p) }
func (s sftpRFS) Open(p string) (io.ReadCloser, error)    { return s.Client.Open(p) }
func (s sftpRFS) CreateExcl(p string) (io.WriteCloser, error) {
	return s.Client.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
}
func (s sftpRFS) Chtimes(p string, t time.Time) error { return s.Client.Chtimes(p, t, t) }

var remotes = struct {
	sync.Mutex
	m map[string]*rconn
}{m: map[string]*rconn{}}

func authMethods(spec hostSpec, pw string) ([]ssh.AuthMethod, func()) {
	var ms []ssh.AuthMethod
	cleanup := func() {}
	var signers []ssh.Signer
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" && runtime.GOOS != "windows" {
		if c, err := net.DialTimeout("unix", sock, 2*time.Second); err == nil {
			if ss, err := agent.NewClient(c).Signers(); err == nil {
				signers = append(signers, ss...)
			}
			cleanup = func() { c.Close() }
		}
	}
	for _, k := range spec.Keys {
		b, err := os.ReadFile(k)
		if err != nil || len(b) > 64<<10 {
			continue
		}
		if s, err := ssh.ParsePrivateKey(b); err == nil { // a key with a passphrase is left to the agent
			signers = append(signers, s)
		}
	}
	if len(signers) > 0 {
		ms = append(ms, ssh.PublicKeys(signers...))
	}
	if pw != "" {
		ms = append(ms, ssh.Password(pw), ssh.KeyboardInteractive(func(_, _ string, qs []string, echos []bool) ([]string, error) {
			ans := make([]string, len(qs))
			for i := range qs {
				if !echos[i] {
					ans[i] = pw
				}
			}
			return ans, nil
		}))
	}
	return ms, cleanup
}

// remoteConnect opens (or reopens) the connection called conn. pw may be empty: keys and the ssh agent are tried
// first. trust is a fingerprint the person has just accepted.
func remoteConnect(conn, pw, trust string) error {
	if isFTPSConn(conn) {
		return ftpsConnect(conn, pw, trust)
	}
	spec, err := resolveSpec(conn)
	if err != nil {
		return err
	}
	remotes.Lock()
	old := remotes.m[conn]
	remotes.Unlock()
	if pw == "" && old != nil {
		pw = old.pw
	}
	methods, cleanup := authMethods(spec, pw)
	defer cleanup()
	if len(methods) == 0 {
		return &loginNeeded{Conn: conn, User: spec.User, Host: spec.Host, Port: spec.Port}
	}
	nc, err := dialHost(spec.Host, spec.Port)
	if err != nil {
		return err
	}
	hostport := net.JoinHostPort(spec.Host, strconv.Itoa(spec.Port))
	cfg := &ssh.ClientConfig{
		User:              spec.User,
		Auth:              methods,
		HostKeyCallback:   hostKeyCheck(spec, trust),
		HostKeyAlgorithms: hostKeyAlgos(hostport, nc.RemoteAddr()),
		Timeout:           15 * time.Second,
	}
	_ = nc.SetDeadline(time.Now().Add(20 * time.Second))
	cc, chans, reqs, err := ssh.NewClientConn(nc, hostport, cfg)
	if err != nil {
		nc.Close()
		var hu *hostUnknown
		var hc *hostChanged
		switch {
		case errors.As(err, &hu):
			return hu
		case errors.As(err, &hc):
			return hc
		case strings.Contains(err.Error(), "unable to authenticate"):
			ln := &loginNeeded{Conn: conn, User: spec.User, Host: spec.Host, Port: spec.Port}
			if pw != "" {
				ln.Reason = "wrong"
			}
			return ln
		}
		return fmt.Errorf("could not connect to %s: %v", spec.Host, err)
	}
	_ = nc.SetDeadline(time.Time{})
	cli := ssh.NewClient(cc, chans, reqs)
	sc, err := sftp.NewClient(cli)
	if err != nil {
		cli.Close()
		return fmt.Errorf("%s does not offer SFTP: %v", spec.Host, err)
	}
	home, err := sc.Getwd()
	if err != nil || !strings.HasPrefix(home, "/") {
		home = "/"
	}
	rc := &rconn{spec: spec, pw: pw, cli: cli, sc: sftpRFS{sc}, home: home, dead: make(chan struct{})}
	rc.ping = func() error {
		_, _, err := cli.SendRequest("keepalive@openssh.com", true, nil)
		return err
	}
	go func() { _ = cli.Wait(); close(rc.dead) }()
	go rc.keepAlive()
	return addConn(conn, rc, old)
}

// addConn records a new connection (unless another one was made meanwhile) and closes the one it replaces.
func addConn(conn string, rc, old *rconn) error {
	remotes.Lock()
	if prev := remotes.m[conn]; prev != nil && prev != old {
		remotes.Unlock()
		rc.close() // someone else connected meanwhile; keep theirs
		return nil
	}
	remotes.m[conn] = rc
	remotes.Unlock()
	if old != nil {
		old.close()
	}
	rememberServer(conn)
	return nil
}

func (rc *rconn) keepAlive() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-rc.dead:
			return
		case <-t.C:
			if err := rc.ping(); err != nil {
				rc.close()
				return
			}
		}
	}
}

func (rc *rconn) alive() bool {
	select {
	case <-rc.dead:
		return false
	default:
		return true
	}
}

func (rc *rconn) close() {
	if rc.sc != nil {
		rc.sc.Close()
	}
	if rc.cli != nil {
		rc.cli.Close()
	}
	if rc.cli == nil { // FTPS: nothing else says the connection is gone
		rc.markDead()
	}
}

var deadMu sync.Mutex

func (rc *rconn) markDead() {
	deadMu.Lock()
	defer deadMu.Unlock()
	select {
	case <-rc.dead:
	default:
		close(rc.dead)
	}
}

// remoteClient returns the open connection for conn. A connection that dropped is reopened once with the password
// given earlier in this run; one never opened is tried with keys and the ssh agent, which may need no password.
func remoteClient(conn string) (*rconn, error) {
	remotes.Lock()
	rc := remotes.m[conn]
	remotes.Unlock()
	if rc != nil && rc.alive() {
		return rc, nil
	}
	pw := ""
	if rc != nil {
		pw = rc.pw
	}
	if err := remoteConnect(conn, pw, ""); err != nil {
		var ln *loginNeeded
		if rc == nil && errors.As(err, &ln) {
			ln.Reason = "" // nothing was typed yet, so nothing was "wrong"
		}
		return nil, err
	}
	remotes.Lock()
	rc = remotes.m[conn]
	remotes.Unlock()
	if rc == nil {
		return nil, errors.New("not connected")
	}
	return rc, nil
}

// connLost says whether err means the connection itself is gone (the server rebooted, the network dropped).
func connLost(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sftp.ErrSSHFxConnectionLost) || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) || ftpsLost(err) {
		return true
	}
	m := err.Error()
	return strings.Contains(m, "failed to send packet") || strings.Contains(m, "connection lost") || strings.Contains(m, "use of closed network connection")
}

// kill closes a connection that has stopped answering and waits briefly until it is seen as dead.
func (rc *rconn) kill() {
	rc.close()
	select {
	case <-rc.dead:
	case <-time.After(3 * time.Second):
	}
}

// withRemote runs f on the connection for conn. If the connection turns out to be lost, it is reopened (with the
// password from this run) and f runs once more.
func withRemote(conn string, f func(rc *rconn) error) error {
	rc, err := remoteClient(conn)
	if err != nil {
		return err
	}
	err = f(rc)
	if !connLost(err) {
		return err
	}
	rc.kill()
	if rc, err = remoteClient(conn); err != nil {
		return err
	}
	return f(rc)
}

// liveClient returns a connection that has just answered (reopened if it was lost).
func liveClient(conn string) (*rconn, error) {
	var out *rconn
	err := withRemote(conn, func(rc *rconn) error {
		out = rc
		_, e := rc.sc.Getwd() // one round trip
		return e
	})
	return out, err
}

// remoteDisconnect closes a connection and forgets its password.
func remoteDisconnect(conn string) {
	remotes.Lock()
	rc := remotes.m[conn]
	delete(remotes.m, conn)
	remotes.Unlock()
	if rc != nil {
		rc.pw = ""
		rc.close()
	}
}

func remoteDisconnectAll() {
	remotes.Lock()
	var all []string
	for k := range remotes.m {
		all = append(all, k)
	}
	remotes.Unlock()
	for _, k := range all {
		remoteDisconnect(k)
	}
}

func remoteConnected(conn string) bool {
	remotes.Lock()
	defer remotes.Unlock()
	rc := remotes.m[conn]
	return rc != nil && rc.alive()
}

// ---------- the server list ----------

type serverInfo struct {
	Conn      string `json:"conn"`
	Path      string `json:"path"` // where to go: the home folder on the server
	Host      string `json:"host"`
	User      string `json:"user"`
	Port      int    `json:"port"`
	Connected bool   `json:"connected"`
	Config    bool   `json:"config"` // from ~/.ssh/config
}

// recentFile keeps the names of servers connected to before (no passwords, nothing else).
var recentFile = func() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "helical", "servers.txt")
}

var recentMu sync.Mutex

func recentServers() []string {
	recentMu.Lock()
	defer recentMu.Unlock()
	f := recentFile()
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
			full := remotePrefix + l
			if isFTPSConn(l) {
				full = l
			}
			if _, _, ok := splitRemote(full); ok {
				out = append(out, l)
			}
		}
	}
	return out
}

func rememberServer(conn string) {
	list := recentServers()
	recentMu.Lock()
	defer recentMu.Unlock()
	f := recentFile()
	if f == "" {
		return
	}
	out := []string{conn}
	for _, c := range list {
		if c != conn && len(out) < 12 {
			out = append(out, c)
		}
	}
	if os.MkdirAll(filepath.Dir(f), 0o700) != nil {
		return
	}
	tmp := f + ".tmp"
	if os.WriteFile(tmp, []byte(strings.Join(out, "\n")+"\n"), 0o600) == nil {
		if os.Rename(tmp, f) != nil {
			_ = os.Remove(tmp)
		}
	}
}

// forgetServer removes a name from the recent list, and drops its connection if one is still held (a connection
// that has died stays listed until then, so forgetting it would otherwise seem to do nothing).
func forgetServer(conn string) {
	remoteDisconnect(conn)
	historyRemove(conn)
	list := recentServers()
	recentMu.Lock()
	defer recentMu.Unlock()
	f := recentFile()
	if f == "" {
		return
	}
	var out []string
	for _, c := range list {
		if c != conn {
			out = append(out, c)
		}
	}
	tmp := f + ".tmp"
	if os.WriteFile(tmp, []byte(strings.Join(out, "\n")+"\n"), 0o600) == nil {
		if os.Rename(tmp, f) != nil {
			_ = os.Remove(tmp)
		}
	}
}

// serverList is what the Servers dialog shows: connected and recent servers first, then ~/.ssh/config hosts.
func serverList() []serverInfo {
	var out []serverInfo
	seen := map[string]bool{}
	add := func(conn string, fromCfg bool) {
		if seen[conn] {
			return
		}
		seen[conn] = true
		spec, err := resolveSpec(conn)
		if err != nil {
			return
		}
		si := serverInfo{Conn: conn, Path: remoteJoin(conn, "/"), Host: spec.Host, User: spec.User, Port: spec.Port, Config: fromCfg}
		remotes.Lock()
		if rc := remotes.m[conn]; rc != nil && rc.alive() {
			si.Connected, si.Path = true, remoteJoin(conn, rc.home)
		}
		remotes.Unlock()
		out = append(out, si)
	}
	remotes.Lock()
	var live []string
	for k := range remotes.m {
		live = append(live, k)
	}
	remotes.Unlock()
	sort.Strings(live)
	for _, c := range live {
		add(c, false)
	}
	cfg := map[string]bool{}
	for _, h := range sshConfigHosts() {
		cfg[h] = true
	}
	for _, c := range recentServers() {
		add(c, cfg[c])
	}
	for _, h := range sshConfigHosts() {
		add(h, true)
	}
	return out
}

// remoteHome is the folder a connection starts in.
func remoteHome(conn string) (string, error) {
	rc, err := liveClient(conn)
	if err != nil {
		return "", err
	}
	return remoteJoin(conn, rc.home), nil
}

// ---------- reading ----------

func remoteFriendly(err error) error {
	if err == nil {
		return nil
	}
	var se *sftp.StatusError
	if errors.As(err, &se) {
		switch se.FxCode() {
		case sftp.ErrSSHFxNoSuchFile:
			return fs.ErrNotExist
		case sftp.ErrSSHFxPermissionDenied:
			return fs.ErrPermission
		}
	}
	if fe := ftpsFriendly(err); fe != nil {
		return fe
	}
	if errors.Is(err, os.ErrNotExist) {
		return fs.ErrNotExist
	}
	if errors.Is(err, os.ErrPermission) {
		return fs.ErrPermission
	}
	return err
}

// remoteList lists one folder on a server.
func remoteList(p string, showHidden bool, limit int) (es []entry, skipped int, trunc bool, err error) {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return nil, 0, false, errors.New("not a server path")
	}
	var rc *rconn
	var fis []fs.FileInfo
	err = withRemote(conn, func(c *rconn) error {
		rc = c
		var e error
		fis, e = c.sc.ReadDir(rp)
		return e
	})
	if err != nil {
		return nil, 0, false, remoteFriendly(err)
	}
	es = []entry{}
	for _, fi := range fis {
		name := fi.Name()
		if name == "." || name == ".." {
			continue
		}
		full := path.Join(rp, name)
		e := entry{Name: name, Path: remoteJoin(conn, full), Hidden: strings.HasPrefix(name, ".")}
		if !showHidden && e.Hidden {
			continue
		}
		info := fi
		if fi.Mode()&os.ModeSymlink != 0 {
			e.Link = true
			if t, err := rc.sc.Stat(full); err == nil {
				info = t
			}
		}
		e.Dir = info.IsDir()
		if !e.Dir {
			if !info.Mode().IsRegular() && !e.Link {
				skipped++
				continue
			}
			e.Size = info.Size()
			e.Ext = extOf(name)
		}
		e.Mod = info.ModTime().UnixMilli()
		es = append(es, e)
	}
	sortEntries(es)
	if limit > 0 && len(es) > limit {
		es, trunc = es[:limit], true
	}
	return es, skipped, trunc, nil
}

// remoteStat is Stat on a server path (links followed).
func remoteStat(p string) (fs.FileInfo, error) {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return nil, errors.New("not a server path")
	}
	var fi fs.FileInfo
	err := withRemote(conn, func(rc *rconn) error {
		var e error
		fi, e = rc.sc.Stat(rp)
		return e
	})
	return fi, remoteFriendly(err)
}

// remoteCrumbs is the path bar for a server folder: the server, then each folder.
func remoteCrumbs(p string) []crumb {
	conn, rp, _ := splitRemote(p)
	out := []crumb{{Name: conn, Path: remoteJoin(conn, "/")}}
	cur := "/"
	for _, part := range strings.Split(rp, "/") {
		if part == "" {
			continue
		}
		cur = path.Join(cur, part)
		out = append(out, crumb{Name: part, Path: remoteJoin(conn, cur)})
	}
	return out
}

// remoteParent is the folder above p ("" at the top of the server).
func remoteParent(p string) string {
	conn, rp, ok := splitRemote(p)
	if !ok || rp == "/" {
		return ""
	}
	return remoteJoin(conn, path.Dir(rp))
}

// ---------- temporary copies (preview, Open, checksums) ----------

type fetched struct {
	mu    sync.Mutex
	local string
	size  int64
	mod   time.Time
}

var fetches = struct {
	sync.Mutex
	m map[string]*fetched
}{m: map[string]*fetched{}}

// remoteFetch returns a local temporary copy of a file on a server, downloading it if it is not cached or has
// changed. The copy has the same file name, so its extension still says what it is.
func remoteFetch(p string) (string, error) {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return "", errors.New("not a server path")
	}
	var rc *rconn
	var fi fs.FileInfo
	err := withRemote(conn, func(c *rconn) error {
		rc = c
		var e error
		fi, e = c.sc.Stat(rp)
		return e
	})
	if err != nil {
		return "", remoteFriendly(err)
	}
	if !fi.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	fetches.Lock()
	f := fetches.m[p]
	if f == nil {
		f = &fetched{}
		fetches.m[p] = f
	}
	fetches.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.local != "" && f.size == fi.Size() && f.mod.Equal(fi.ModTime()) {
		if _, err := os.Stat(f.local); err == nil {
			return f.local, nil
		}
	}
	base := cacheDir()
	if base == "" {
		return "", errors.New("no temporary folder")
	}
	sum := sha256.Sum256([]byte(p))
	dir := filepath.Join(base, "sftp-"+hexenc.EncodeToString(sum[:8]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := path.Base(rp)
	if validName(name) != nil {
		name = "file" + path.Ext(rp)
	}
	local := filepath.Join(dir, name)
	in, err := rc.sc.Open(rp)
	if err != nil {
		return "", remoteFriendly(err)
	}
	defer in.Close()
	tmp, err := os.CreateTemp(dir, ".part-*")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(tmp, in)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil && n != fi.Size() {
		err = errors.New("the file changed while it was being fetched")
	}
	if err == nil {
		_ = os.Remove(local)
		err = os.Rename(tmp.Name(), local)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	_ = os.Chtimes(local, fi.ModTime(), fi.ModTime())
	f.local, f.size, f.mod = local, fi.Size(), fi.ModTime()
	return local, nil
}

// ---------- New folder, New file, Rename ----------

// remoteDir checks that p is a folder on a server and returns its connection and path.
func remoteDir(p string) (*rconn, string, string, error) {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return nil, "", "", errors.New("choose a folder first")
	}
	var rc *rconn
	var fi fs.FileInfo
	err := withRemote(conn, func(c *rconn) error {
		rc = c
		var e error
		fi, e = c.sc.Stat(rp)
		return e
	})
	if err != nil {
		var ln *loginNeeded
		var hu *hostUnknown
		var hc *hostChanged
		if errors.As(err, &ln) || errors.As(err, &hu) || errors.As(err, &hc) {
			return nil, "", "", err
		}
		return nil, "", "", errors.New("that folder could not be opened")
	}
	if !fi.IsDir() {
		return nil, "", "", errors.New("that is not a folder")
	}
	return rc, conn, rp, nil
}

func remoteExists(sc rfs, rp string) bool { _, err := sc.Lstat(rp); return err == nil }

func remoteMakeDir(parent, name string) (string, error) {
	rc, conn, rp, err := remoteDir(parent)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	full := path.Join(rp, name)
	if remoteExists(rc.sc, full) {
		return "", errors.New("“" + name + "” already exists here")
	}
	if err := rc.sc.Mkdir(full); err != nil {
		if errors.Is(remoteFriendly(err), fs.ErrPermission) {
			return "", errors.New("you do not have permission to add a folder here")
		}
		return "", err
	}
	return remoteJoin(conn, full), nil
}

func remoteMakeFile(parent, name string) (string, error) {
	rc, conn, rp, err := remoteDir(parent)
	if err != nil {
		return "", err
	}
	full := path.Join(rp, name)
	if remoteExists(rc.sc, full) {
		return "", errors.New("“" + name + "” already exists here")
	}
	f, err := rc.sc.CreateExcl(full)
	if err != nil {
		if errors.Is(remoteFriendly(err), fs.ErrPermission) {
			return "", errors.New("you do not have permission to add a file here")
		}
		return "", errors.New("“" + name + "” could not be made: " + err.Error())
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return remoteJoin(conn, full), nil
}

func remoteRename(p, newName string, date bool) (string, error) {
	conn, rp, ok := splitRemote(p)
	if !ok || rp == "/" {
		return "", errors.New("choose an item first")
	}
	rc, err := liveClient(conn)
	if err != nil {
		return "", err
	}
	fi, err := rc.sc.Lstat(rp)
	if err != nil {
		return "", errors.New("that item could not be found")
	}
	stem, ext := newName, ""
	if !fi.IsDir() {
		stem, ext = splitExt(strings.TrimSpace(newName))
	}
	name := buildName(stem, ext, date, time.Now())
	if err := validName(name); err != nil {
		return "", err
	}
	dest := path.Join(path.Dir(rp), name)
	if dest == rp {
		return p, nil
	}
	if remoteExists(rc.sc, dest) && !strings.EqualFold(dest, rp) {
		return "", errors.New("“" + name + "” already exists here")
	}
	if err := rc.sc.Rename(rp, dest); err != nil {
		if errors.Is(remoteFriendly(err), fs.ErrPermission) {
			return "", errors.New("you do not have permission to rename this")
		}
		return "", err
	}
	return remoteJoin(conn, dest), nil
}

// ---------- Delete ----------

func remoteDeleteRefusal(p string) string {
	conn, rp, ok := splitRemote(p)
	if !ok {
		return "it is not a valid server path"
	}
	if rp == "/" {
		return "it is the top of the server"
	}
	remotes.Lock()
	rc := remotes.m[conn]
	remotes.Unlock()
	if rc != nil && rp == path.Clean(rc.home) {
		return "it is your home folder on the server"
	}
	return ""
}

func remotePreviewDelete(ctx context.Context, p string, pv *delPreview, n *int) {
	conn, rp, _ := splitRemote(p)
	rc, err := liveClient(conn)
	if err != nil {
		return
	}
	fi, err := rc.sc.Lstat(rp)
	if err != nil {
		return
	}
	if !fi.IsDir() {
		pv.Files++
		pv.Bytes += fi.Size()
		return
	}
	// Folders are read one by one, links counted and never followed.
	var walk func(dir string, fi fs.FileInfo) bool
	walk = func(dir string, fi fs.FileInfo) bool {
		if ctx.Err() != nil {
			return false
		}
		if *n++; *n > delPreviewCap {
			pv.Capped = true
			return false
		}
		if !fi.IsDir() {
			pv.Files++
			pv.Bytes += fi.Size()
			return true
		}
		pv.Dirs++
		kids, err := rc.sc.ReadDir(dir)
		if err != nil {
			return true
		}
		for _, k := range kids {
			if k.Name() == "." || k.Name() == ".." {
				continue
			}
			if !walk(path.Join(dir, k.Name()), k) {
				return false
			}
		}
		return true
	}
	walk(rp, fi)
}

// remoteRemoveAll deletes rp and everything below it. Links are removed, never followed.
func remoteRemoveAll(ctx context.Context, sc rfs, rp string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fi, err := sc.Lstat(rp)
	if err != nil {
		return remoteFriendly(err)
	}
	if !fi.IsDir() {
		return remoteFriendly(sc.Remove(rp))
	}
	kids, err := sc.ReadDir(rp)
	if err != nil {
		return remoteFriendly(err)
	}
	for _, k := range kids {
		if k.Name() == "." || k.Name() == ".." {
			continue
		}
		if err := remoteRemoveAll(ctx, sc, path.Join(rp, k.Name())); err != nil {
			return err
		}
	}
	return remoteFriendly(sc.RemoveDirectory(rp))
}

func remoteDelete(ctx context.Context, p string) error {
	conn, rp, _ := splitRemote(p)
	rc, err := liveClient(conn)
	if err != nil {
		return err
	}
	return remoteRemoveAll(ctx, rc.sc, rp)
}

// ---------- copying to and from a server ----------

// A tree side: the local disk or one server. Only what copying needs.
type xfs interface {
	Lstat(p string) (fs.FileInfo, error)
	ReadDir(p string) ([]fs.FileInfo, error)
	Open(p string) (io.ReadCloser, error)
	Readlink(p string) (string, error)
	Join(a, b string) string
}

type xsink interface {
	xfs
	Mkdir(p string) error
	CreateExcl(p string) (io.WriteCloser, error)
	Symlink(target, p string) error
	Rename(a, b string) error
	Remove(p string) error
	Chtimes(p string, t time.Time) error
}

type localFS struct{}

func (localFS) Lstat(p string) (fs.FileInfo, error) { return os.Lstat(p) }
func (localFS) ReadDir(p string) ([]fs.FileInfo, error) {
	des, err := os.ReadDir(p)
	out := make([]fs.FileInfo, 0, len(des))
	for _, d := range des {
		if fi, e := d.Info(); e == nil {
			out = append(out, fi)
		}
	}
	return out, err
}
func (localFS) Open(p string) (io.ReadCloser, error) { return os.Open(p) }
func (localFS) Readlink(p string) (string, error)    { return os.Readlink(p) }
func (localFS) Join(a, b string) string              { return filepath.Join(a, b) }
func (localFS) Mkdir(p string) error                 { return os.Mkdir(p, 0o755) }
func (localFS) Symlink(t, p string) error            { return os.Symlink(t, p) }
func (localFS) Rename(a, b string) error             { return os.Rename(a, b) }
func (localFS) Remove(p string) error                { return os.Remove(p) }
func (localFS) Chtimes(p string, t time.Time) error  { return os.Chtimes(p, t, t) }
func (localFS) CreateExcl(p string) (io.WriteCloser, error) {
	return os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
}

type sftpFS struct{ sc rfs } // a server (SFTP or FTPS) as one side of a copy

func (s sftpFS) Lstat(p string) (fs.FileInfo, error) {
	fi, err := s.sc.Lstat(p)
	return fi, remoteFriendly(err)
}
func (s sftpFS) ReadDir(p string) ([]fs.FileInfo, error) {
	fis, err := s.sc.ReadDir(p)
	out := fis[:0]
	for _, fi := range fis {
		if fi.Name() != "." && fi.Name() != ".." {
			out = append(out, fi)
		}
	}
	return out, remoteFriendly(err)
}
func (s sftpFS) Open(p string) (io.ReadCloser, error) {
	f, err := s.sc.Open(p)
	return f, remoteFriendly(err)
}
func (s sftpFS) Readlink(p string) (string, error)   { return s.sc.ReadLink(p) }
func (s sftpFS) Join(a, b string) string             { return path.Join(a, b) }
func (s sftpFS) Mkdir(p string) error                { return remoteFriendly(s.sc.Mkdir(p)) }
func (s sftpFS) Symlink(t, p string) error           { return s.sc.Symlink(t, p) }
func (s sftpFS) Rename(a, b string) error            { return s.sc.Rename(a, b) }
func (s sftpFS) Remove(p string) error               { return s.sc.Remove(p) }
func (s sftpFS) Chtimes(p string, t time.Time) error { return s.sc.Chtimes(p, t) }
func (s sftpFS) CreateExcl(p string) (io.WriteCloser, error) {
	f, err := s.sc.CreateExcl(p)
	return f, remoteFriendly(err)
}

// xUnique is uniqueName for any sink.
func xUnique(d xsink, dir, name string, isDir bool) (string, bool) {
	taken := func(n string) bool { _, err := d.Lstat(d.Join(dir, n)); return err == nil }
	if !taken(name) {
		return name, false
	}
	stem, ext := name, ""
	if !isDir {
		if e := path.Ext(name); e != "" && e != name {
			stem, ext = strings.TrimSuffix(name, e), e
		}
	}
	for i := 1; i < 10000; i++ {
		suffix := " (copy)"
		if i > 1 {
			suffix = " (copy " + strconv.Itoa(i) + ")"
		}
		if n := stem + suffix + ext; !taken(n) {
			return n, true
		}
	}
	return name + " (copy)", true
}

// xCopy copies one node from src to dst (a new name), recursing into folders.
func (c *copier) xCopy(src xfs, sp string, dst xsink, dp string, fi fs.FileInfo) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if c.n++; c.n > maxOpEntries {
		return errors.New("too many files in one paste; copy in smaller parts")
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		t, err := src.Readlink(sp)
		if err != nil {
			return err
		}
		if err := dst.Symlink(t, dp); err != nil {
			return fmt.Errorf("link not copied (%s)", friendly(err))
		}
		c.res.Items++
		return nil
	case fi.IsDir():
		if err := dst.Mkdir(dp); err != nil {
			return err
		}
		c.res.Items++
		kids, err := src.ReadDir(sp)
		if err != nil {
			c.res.skip("%s: %s", fi.Name(), friendly(err))
			return nil
		}
		sort.Slice(kids, func(i, j int) bool { return kids[i].Name() < kids[j].Name() })
		for _, k := range kids {
			if err := c.xCopy(src, src.Join(sp, k.Name()), dst, dst.Join(dp, k.Name()), k); err != nil {
				if c.ctx.Err() != nil || c.n > maxOpEntries {
					return err
				}
				c.res.skip("%s: %s", k.Name(), friendly(err))
			}
		}
		_ = dst.Chtimes(dp, fi.ModTime())
		return nil
	case fi.Mode().IsRegular():
		return c.xFile(src, sp, dst, dp, fi)
	}
	c.res.skip("%s: not a regular file (device, socket or pipe), skipped", fi.Name())
	return nil
}

// xFile copies one file through a hidden temporary name, checks its size, then renames it into place.
func (c *copier) xFile(src xfs, sp string, dst xsink, dp string, fi fs.FileInfo) error {
	in, err := src.Open(sp)
	if err != nil {
		return err
	}
	defer in.Close()
	dir, base := path.Dir(filepath.ToSlash(dp)), path.Base(filepath.ToSlash(dp))
	tmp := dst.Join(fromSlashFor(dst, dir), "."+base+".helical-part")
	_ = dst.Remove(tmp) // a part file left by an earlier, interrupted copy of the same thing
	out, err := dst.CreateExcl(tmp)
	if err != nil {
		return err
	}
	var n int64
	for {
		if err = c.ctx.Err(); err != nil {
			break
		}
		var k int
		k, err = in.Read(c.buf)
		if k > 0 {
			if _, werr := out.Write(c.buf[:k]); werr != nil {
				err = werr
				break
			}
			n += int64(k)
		}
		if err == io.EOF {
			err = nil
			break
		}
		if err != nil {
			break
		}
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if got, serr := dst.Lstat(tmp); serr != nil || got.Size() != fi.Size() || n != fi.Size() {
			err = errors.New("the copy is not complete (the file may have changed while it was copied)")
		}
	}
	if err == nil {
		if _, lerr := dst.Lstat(dp); lerr == nil {
			err = errors.New("something with that name appeared while copying")
		} else {
			err = dst.Rename(tmp, dp)
		}
	}
	if err != nil {
		_ = dst.Remove(tmp) // never leave a half-written file behind
		return err
	}
	_ = dst.Chtimes(dp, fi.ModTime())
	c.res.Items++
	c.res.Bytes += n
	return nil
}

func fromSlashFor(d xsink, p string) string {
	if _, ok := d.(localFS); ok {
		return filepath.FromSlash(p)
	}
	return p
}

// sourceSide returns the tree side and the path inside it for one pasted source.
func sourceSide(raw string) (xfs, string, string, error) {
	if isRemote(raw) {
		conn, rp, ok := splitRemote(raw)
		if !ok {
			return nil, "", "", errors.New("not a valid server path")
		}
		rc, err := liveClient(conn)
		if err != nil {
			return nil, "", "", err
		}
		if rp == "/" {
			return nil, "", "", errors.New("the top of a server cannot be copied")
		}
		return sftpFS{rc.sc}, rp, path.Base(rp), nil
	}
	src, err := cleanAbs(raw)
	if err != nil || src == "" {
		return nil, "", "", errors.New("not a full path")
	}
	if arch, inner, ok := splitVirtual(src); ok && inner != "" {
		if ix, ierr := archiveIndex(arch); ierr == nil && ix.dirs[inner] != nil {
			return nil, "", "", errors.New("copy the folder out of the archive first, then copy it to the server")
		}
		rp, err := realFile(src)
		if err != nil {
			return nil, "", "", err
		}
		return localFS{}, rp, path.Base(inner), nil
	}
	return localFS{}, src, filepath.Base(src), nil
}

// copyTopRemoteSource copies a file or folder from a server into the local folder dir (Paste on this computer).
func (c *copier) copyTopRemoteSource(dir, src string) error {
	side, sp, name, err := sourceSide(src)
	if err != nil {
		return err
	}
	fi, err := side.Lstat(sp)
	if err != nil {
		return err
	}
	dst := localFS{}
	n, renamed := xUnique(dst, dir, name, fi.IsDir())
	if err := c.xCopy(side, sp, dst, filepath.Join(dir, n), fi); err != nil {
		return err
	}
	c.done(filepath.Join(dir, n), renamed)
	return nil
}

// copyIntoRemote pastes sources (on this computer, in archives, or on any server) into a folder on a server.
func copyIntoRemote(ctx context.Context, dest string, sources []string) (*opResult, error) {
	rc, conn, rdir, err := remoteDir(dest)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, errors.New("nothing to paste")
	}
	if len(sources) > maxOpSources {
		return nil, errors.New("too many items to paste at once")
	}
	c := &copier{ctx: ctx, res: &opResult{Created: []string{}}, buf: make([]byte, 1<<20)}
	dst := sftpFS{rc.sc}
	seen := map[string]bool{}
	for _, raw := range sources {
		if ctx.Err() != nil {
			return c.res, ctx.Err()
		}
		if seen[raw] || raw == "" {
			continue
		}
		seen[raw] = true
		label := filepath.Base(raw)
		if isRemote(raw) {
			label = remoteName(raw)
		}
		err := func() error {
			side, sp, name, err := sourceSide(raw)
			if err != nil {
				return err
			}
			fi, err := side.Lstat(sp)
			if err != nil {
				return err
			}
			if sconn, srp, ok := splitRemote(raw); ok && sconn == conn && fi.IsDir() &&
				(rdir == srp || strings.HasPrefix(rdir, strings.TrimSuffix(srp, "/")+"/")) {
				return errors.New("a folder cannot be pasted into itself")
			}
			n, renamed := xUnique(dst, rdir, name, fi.IsDir())
			if err := c.xCopy(side, sp, dst, path.Join(rdir, n), fi); err != nil {
				return err
			}
			c.done(remoteJoin(conn, path.Join(rdir, n)), renamed)
			return nil
		}()
		if err != nil {
			if ctx.Err() != nil {
				return c.res, ctx.Err()
			}
			c.res.skip("%s: %s", label, friendly(err))
		}
	}
	return c.res, nil
}

// anyRemote says whether p or any of ps is on a server.
func anyRemote(p string, ps []string) bool {
	if isRemote(p) {
		return true
	}
	for _, q := range ps {
		if isRemote(q) {
			return true
		}
	}
	return false
}
