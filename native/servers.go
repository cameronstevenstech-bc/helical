package main

// Servers (SFTP) in the native build: the Servers button's menu, connecting, the password and fingerprint steps.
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
		who := s.User + "@" + s.Host
		if s.Port != 22 {
			who += ":" + strconv.Itoa(s.Port)
		}
		state := "used before"
		switch {
		case s.Connected:
			state = "connected"
		case s.Config:
			state = "from ~/.ssh/config"
		}
		label := s.Conn + "  ·  " + state
		if who != s.Conn {
			label = s.Conn + "  ·  " + who + "  ·  " + state
		}
		if s.Connected {
			rows = append(rows, ctxItem{label: label, fn: func() { g.navigate(s.Path, "", false) }})
		} else {
			rows = append(rows, ctxItem{label: label, fn: func() { g.connectTo(s.Conn) }})
		}
	}
	var extra []ctxItem
	for _, s := range list {
		s := s
		if s.Connected {
			extra = append(extra, ctxItem{label: "Disconnect " + s.Conn, fn: func() { g.disconnect(s.Conn) }})
		} else if !s.Config {
			extra = append(extra, ctxItem{label: "Forget " + s.Conn, fn: func() { forgetServer(s.Conn); g.toast("Forgot " + s.Conn) }})
		}
	}
	if len(extra) > 0 {
		rows = append(rows, ctxItem{sep: true})
		rows = append(rows, extra...)
	}
	if len(rows) > 0 {
		rows = append(rows, ctxItem{sep: true})
	}
	rows = append(rows, ctxItem{label: "Connect to a server…", fn: g.startConnect})
	m := &ctxMenu{x: x, y: y, head: "Servers (SFTP)", items: rows, focus: -1}
	if viaKey {
		m.focus = m.step(-1, 1)
	}
	g.cm = m
	g.filterFocus = false
	ebiten.ScheduleFrame()
}

// startConnect asks for a server to connect to.
func (g *Game) startConnect() {
	g.np = &namePrompt{kind: "connect", title: "Connect to a server", label: "Server", okText: "Connect",
		whereLead: "SFTP", parent: "name, user@name or user@name:port",
		note: "SFTP is the file part of SSH: a Raspberry Pi, a Linux machine, most web hosts.", focus: fName}
}

// connectTo connects (asking for what is needed) and opens the server's home folder.
func (g *Game) connectTo(conn string) {
	conn = strings.TrimSpace(strings.TrimPrefix(conn, remotePrefix))
	if i := strings.IndexByte(conn, '/'); i >= 0 {
		conn = conn[:i]
	}
	if c, rp, ok := splitRemote(remotePrefix + conn); !ok || c != conn || rp != "/" {
		g.toast("Type a server as name, user@name or user@name:port")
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
	switch {
	case errors.As(err, &ln):
		who := ln.User + "@" + ln.Host
		if ln.Port != 22 {
			who += ":" + strconv.Itoa(ln.Port)
		}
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
	if g.list != nil && strings.HasPrefix(g.list.Path, remotePrefix+conn+"/") {
		g.home()
	}
}
