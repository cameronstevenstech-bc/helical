package main

// Servers (SFTP and FTPS) in the native build: the Servers button's menu, connecting, the password and fingerprint
// steps, and the refusal of an FTPS server whose certificate cannot be checked.
// The connection itself, server paths and every file operation on a server live in remote.go, which both builds
// share. A password is kept in memory only; a new server's fingerprint must be accepted with the button (Enter alone
// does not trust a server); a changed fingerprint is refused.

import (
	"errors"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
)

// onUI runs fn on the game's own thread at the next frame (results of work done in the background).
func (g *Game) onUI(fn func()) {
	g.uiCh <- fn
	ebiten.ScheduleFrame()
}

// onServer says whether the folder on screen is on a server.
func (g *Game) onServer() bool { return g.list != nil && isRemote(g.list.Path) }

const notOnServer = " is not available on a server yet"

// openServers shows the Servers menu under its button.
func (g *Game) openServers(x, y float64, viaKey bool) {
	var rows []ctxItem
	list := serverList()
	for _, s := range list {
		s := s
		who := serverWho(s.Conn, s.User, s.Host, s.Port)
		state := "used before"
		switch {
		case s.Connected:
			state = "connected"
		case s.Config:
			state = "from ~/.ssh/config"
		}
		label := s.Conn + "  ·  " + state
		if who != strings.TrimPrefix(s.Conn, ftpsPrefix) {
			label = s.Conn + "  ·  " + who + "  ·  " + state
		}
		if s.Connected {
			rows = append(rows, ctxItem{label: label, fn: func() { g.navigate(s.Path, "", false) }})
		} else {
			rows = append(rows, ctxItem{label: label, fn: func() { g.connectTo(s.Conn, "sftp") }})
		}
	}
	var extra []ctxItem
	for _, s := range list {
		s := s
		if s.Connected {
			extra = append(extra, ctxItem{label: "Disconnect " + s.Conn, fn: func() { g.disconnect(s.Conn) }})
		} else if !s.Config {
			extra = append(extra, ctxItem{label: "Forget " + s.Conn, fn: func() { g.askForget(s.Conn) }})
		}
	}
	if len(extra) > 0 {
		rows = append(rows, ctxItem{sep: true})
		rows = append(rows, extra...)
	}
	if len(rows) > 0 {
		rows = append(rows, ctxItem{sep: true})
	}
	rows = append(rows, ctxItem{label: "Connect to an SFTP server…", fn: func() { g.startConnect("sftp") }},
		ctxItem{label: "Connect to an FTPS server…", fn: func() { g.startConnect("ftps") }},
		ctxItem{label: "Connect to an FTPS server, anonymously…", fn: func() { g.startConnect("ftps-anon") }})
	m := &ctxMenu{x: x, y: y, head: "Servers (SFTP, FTPS)", items: rows, focus: -1}
	if viaKey {
		m.focus = m.step(-1, 1)
	}
	g.cm = m
	g.filterFocus = false
	ebiten.ScheduleFrame()
}

// startConnect asks for a server to connect to. proto is "sftp", "ftps" (with an account) or "ftps-anon".
func (g *Game) startConnect(proto string) {
	np := &namePrompt{kind: "connect", title: "Connect to an SFTP server", label: "Server", okText: "Connect",
		whereLead: "SFTP", parent: "name, user@name or user@name:port", conn: proto,
		note: "SFTP is the file part of SSH: a Raspberry Pi, a Linux machine, most web hosts.", focus: fName,
		hist: historyFor(proto)}
	switch proto {
	case "ftps":
		np.title, np.whereLead, np.parent = "Connect to an FTPS server", "FTPS", "user@name or user@name:port"
		np.note = "FTP with encryption. The server's certificate is always checked."
	case "ftps-anon":
		np.title, np.whereLead, np.parent = "Connect to an FTPS server, anonymously", "FTPS", "name or name:port"
		np.note = "For public servers: no account, no password. Still encrypted."
	}
	g.np = np
}

// connectHint is what to type, for each kind of connection.
func connectHint(proto string) string {
	switch proto {
	case "ftps":
		return "Type the server as user@name or user@name:port."
	case "ftps-anon":
		return "Type the server as name or name:port."
	}
	return "Type a server as name, user@name or user@name:port."
}

// serverConn turns what was typed into a connection name ("" and a hint if it is not one). A typed sftp:// or
// ftps:// decides the protocol, whichever box it was typed in.
func serverConn(typed, proto string) (string, string) {
	t := strings.TrimSpace(typed)
	switch {
	case strings.HasPrefix(t, ftpsPrefix):
		t, proto = strings.TrimPrefix(t, ftpsPrefix), "ftps"
		if !strings.Contains(strings.SplitN(t, "/", 2)[0], "@") {
			proto = "ftps-anon"
		}
	case strings.HasPrefix(t, remotePrefix):
		t, proto = strings.TrimPrefix(t, remotePrefix), "sftp"
	}
	if i := strings.IndexByte(t, '/'); i >= 0 {
		t = t[:i]
	}
	full, conn := remotePrefix+t, t
	switch proto {
	case "ftps":
		if u, _, ok := strings.Cut(t, "@"); !ok || u == "" {
			return "", "Type user@name. No account? Use the anonymous choice."
		}
		conn = ftpsPrefix + t
		full = conn
	case "ftps-anon":
		if i := strings.LastIndexByte(t, '@'); i >= 0 {
			t = t[i+1:] // a name typed before @ is not used: anonymous is the account
		}
		conn = ftpsPrefix + anonymousUser + "@" + t
		full = conn
	}
	if t == "" {
		return "", connectHint(proto)
	}
	if c, rp, ok := splitRemote(full); !ok || c != conn || rp != "/" {
		return "", connectHint(proto)
	}
	if _, err := resolveSpec(conn); err != nil {
		return "", connectHint(proto)
	}
	return conn, ""
}

// connectTo connects (asking for what is needed) and opens the server's home folder.
func (g *Game) connectTo(typed, proto string) {
	conn, hint := serverConn(typed, proto)
	if conn == "" {
		g.toast(hint)
		return
	}
	g.toast("Connecting to " + conn + "…")
	g.connect(conn, "", "", func(home string) { g.navigate(home, "", false) })
}

// connect tries to connect in the background, then carries on with whatever the server needs next.
func (g *Game) connect(conn, pw, trust string, then func(home string)) {
	g.connecting = true
	go func() {
		err := remoteConnect(conn, pw, trust)
		home := ""
		if err == nil {
			home, err = remoteHome(conn)
		}
		g.onUI(func() {
			g.connecting = false
			if err == nil || serverAnswered(conn, err) {
				historyAdd(conn)
			}
			if err == nil {
				g.toast("Connected to " + conn)
				then(home)
				return
			}
			if !g.serverStep(err, pw, then) {
				g.toast(err.Error())
			}
		})
	}()
}

// serverStep shows what the server needs next (a password, or a fingerprint to accept), or the refusal of a changed
// server. It returns false when err is none of those. then runs once connected, with the server's home folder.
func (g *Game) serverStep(err error, pw string, then func(home string)) bool {
	var ln *loginNeeded
	var hu *hostUnknown
	var hc *hostChanged
	var cu *certUntrusted
	var cc *certChanged
	switch {
	case errors.As(err, &cu):
		fp := cu.Fingerprint
		who := "“" + cu.Subject + "”"
		if cu.Issuer == cu.Subject || cu.Issuer == "" {
			who += ", signed by itself"
		} else {
			who += ", issued by “" + cu.Issuer + "”"
		}
		g.modal = &modalState{title: "New certificate: " + cu.Host, ok: "Trust and connect", danger: true,
			body: "The certificate of " + cu.Host + " cannot be checked the usual way: " + cu.Reason + ". Home servers and NAS boxes often have one like this.\n\n" +
				"It is for " + who + ", valid until " + cu.Expires.Format("2 Jan 2006") + ". Its SHA-256 fingerprint is:\n\n" + fp +
				"\n\nTo be sure it is really that server, compare it with the fingerprint the server's settings show for its certificate.\n\nOnce trusted it is remembered, and a server that later shows a different certificate is refused.",
			fn: func() { g.toast("Connecting to " + cu.Host + "…"); g.connect(cu.Conn, pw, fp, then) }}
	case errors.As(err, &cc):
		g.modal = &modalState{title: "Not connected: " + cc.Host + "’s certificate has changed", ok: "OK", danger: true,
			body: "The server's certificate is not the one you trusted. Someone may be pretending to be it, or it was given a new certificate.\n\nIt now shows " + cc.Fingerprint +
				"\n\nIf you know it has a new certificate, remove its line from " + cc.File + ", then connect again.",
			fn: func() {}}
	case errors.As(err, &ln):
		who := serverWho(ln.Conn, ln.User, ln.Host, ln.Port)
		np := &namePrompt{kind: "password", title: "Log in to " + ln.Host, label: "Password", okText: "Log in",
			whereLead: "As", parent: who, mask: true, conn: ln.Conn, then: then,
			note: "Kept in memory until you quit or disconnect. Never saved.", focus: fName}
		if ln.Reason == "wrong" {
			np.err = "That password was not accepted. Try again."
		}
		g.np = np
	case errors.As(err, &hu):
		kt := keyKind(hu.KeyType)
		fp := hu.Fingerprint
		g.modal = &modalState{title: "New server: " + hu.Host, ok: "Trust and connect", danger: true,
			body: "This is the first time this computer connects to " + hu.Host + ". Its " + strings.ToUpper(kt) + " fingerprint is:\n\n" + fp +
				"\n\nTo be sure it is really that computer, compare it with what the server shows for: ssh-keygen -lf /etc/ssh/ssh_host_" + kt + "_key.pub\n\nOnce trusted it is remembered, and a server that later shows a different fingerprint is refused.",
			fn: func() { g.toast("Connecting to " + hu.Host + "…"); g.connect(hu.Conn, pw, fp, then) }}
	case errors.As(err, &hc):
		g.modal = &modalState{title: "Not connected: " + hc.Host + " has changed", ok: "OK", danger: true,
			body: "The server's identity is not the one this computer remembers. Someone may be pretending to be it, or it was reinstalled.\n\nIt now shows " + hc.Fingerprint +
				"\n\nIf you know it was reinstalled, remove its old line from " + hc.File + ", then connect again.",
			fn: func() {}}
	default:
		return false
	}
	ebiten.ScheduleFrame()
	return true
}

// serverWho is user@host, with the port when it is not the protocol's usual one (22 for SFTP, 21 for FTPS).
func serverWho(conn, user, host string, port int) string {
	who, def := user+"@"+host, 22
	if isFTPSConn(conn) {
		def = 21
	}
	if port != def {
		who += ":" + strconv.Itoa(port)
	}
	return who
}

// keyKind turns an SSH key type into the word used in the server's key file name.
func keyKind(t string) string {
	switch {
	case t == "ssh-ed25519":
		return "ed25519"
	case strings.HasPrefix(t, "ecdsa"):
		return "ecdsa"
	case t == "ssh-rsa":
		return "rsa"
	}
	return strings.TrimPrefix(t, "ssh-")
}

// disconnect closes a connection (its password is forgotten) and leaves its folders.
func (g *Game) disconnect(conn string) {
	remoteDisconnect(conn)
	g.toast("Disconnected from " + conn + ". Its password is forgotten.")
	if g.list != nil && strings.HasPrefix(g.list.Path, remoteJoin(conn, "/")) {
		g.home()
	}
}

// askForget asks before forgetting a server (Cameron, 15 Dec): it leaves the Servers menu and the Connect boxes'
// history. Enter alone means No.
func (g *Game) askForget(conn string) {
	g.modal = &modalState{title: "Forget this server?", ok: "Yes", cancel: "No", danger: true,
		body: conn + "\n\nIt will no longer be listed in the Servers menu or offered in the Connect boxes. Nothing on the server changes, and you can connect to it again any time.",
		fn:   func() { forgetServer(conn); g.toast("Forgot " + conn) }}
}
