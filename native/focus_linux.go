//go:build linux

package main

import (
	"os"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// Taking the keyboard when used. A window manager gives a window the keyboard when it is clicked, but not when the
// wheel is turned over it, so the next keys go to whatever had them before. When Helical is scrolled or clicked
// without having the keyboard, it asks the window manager to make it the active window, the way a taskbar does
// (the freedesktop _NET_ACTIVE_WINDOW request). Ebitengine has no call for this, so it is done over X11 directly;
// on Linux, Ebitengine's window is always an X11 window (through XWayland on a Wayland desktop). The window
// manager may still refuse; then nothing changes.

var focusReq struct {
	mu   sync.Mutex
	busy bool
}

func requestFocus() {
	focusReq.mu.Lock()
	if focusReq.busy {
		focusReq.mu.Unlock()
		return
	}
	focusReq.busy = true
	focusReq.mu.Unlock()
	go func() {
		defer func() {
			focusReq.mu.Lock()
			focusReq.busy = false
			focusReq.mu.Unlock()
		}()
		if err := activateOwnWindow(); err != nil {
			dbg.printf("focus request: %v", err)
		} else {
			dbg.printf("focus request sent")
		}
	}()
}

func activateOwnWindow() error {
	c, err := xgb.NewConn()
	if err != nil {
		return err
	}
	defer c.Close()
	root := xproto.Setup(c).DefaultScreen(c).Root
	atom := func(name string) (xproto.Atom, error) {
		r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, err
		}
		return r.Atom, nil
	}
	clientList, err := atom("_NET_CLIENT_LIST")
	if err != nil {
		return err
	}
	pidAtom, err := atom("_NET_WM_PID")
	if err != nil {
		return err
	}
	active, err := atom("_NET_ACTIVE_WINDOW")
	if err != nil {
		return err
	}
	win, err := ownWindow(c, root, clientList, pidAtom, uint32(os.Getpid()))
	if err != nil || win == 0 {
		return err
	}
	// data: source 2 (a pager or taskbar acting for the user), time 0, no currently active window of ours.
	ev := xproto.ClientMessageEvent{Format: 32, Window: win, Type: active,
		Data: xproto.ClientMessageDataUnionData32New([]uint32{2, 0, 0, 0, 0})}
	return xproto.SendEventChecked(c, false, root,
		xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(ev.Bytes())).Check()
}

// ownWindow finds Helical's top-level window among the window manager's client list by its process id.
func ownWindow(c *xgb.Conn, root xproto.Window, clientList, pidAtom xproto.Atom, pid uint32) (xproto.Window, error) {
	r, err := xproto.GetProperty(c, false, root, clientList, xproto.AtomWindow, 0, 4096).Reply()
	if err != nil {
		return 0, err
	}
	for i := 0; i+4 <= len(r.Value); i += 4 {
		w := xproto.Window(xgb.Get32(r.Value[i:]))
		p, err := xproto.GetProperty(c, false, w, pidAtom, xproto.AtomCardinal, 0, 1).Reply()
		if err == nil && p.ValueLen == 1 && len(p.Value) >= 4 && xgb.Get32(p.Value) == pid {
			return w, nil
		}
	}
	return 0, errNoOwnWindow
}

type focusErr string

func (e focusErr) Error() string { return string(e) }

const errNoOwnWindow = focusErr("Helical's window is not in the window manager's list")
