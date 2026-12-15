//go:build linux

package main

import (
	"errors"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// x11Paste reads text from the clipboard over X11 itself, so pasting needs no clipboard program installed.
// Helical's window is always an X11 window on Linux (through XWayland on a Wayland desktop, whose clipboard KDE and
// GNOME share with X11 programs). It asks the clipboard's owner for UTF-8 text on a small hidden window of its own
// and waits up to two seconds for the answer. Large answers sent in parts (INCR) are not read: a box line is short.
func x11Paste() (string, error) {
	c, err := xgb.NewConn()
	if err != nil {
		return "", err
	}
	defer c.Close()
	atom := func(name string) xproto.Atom {
		r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0
		}
		return r.Atom
	}
	clip, utf8, prop := atom("CLIPBOARD"), atom("UTF8_STRING"), atom("HELICAL_PASTE")
	if clip == 0 || utf8 == 0 || prop == 0 {
		return "", errors.New("the X11 clipboard is not available")
	}
	owner, err := xproto.GetSelectionOwner(c, clip).Reply()
	if err != nil || owner.Owner == 0 {
		return "", errors.New("the clipboard is empty")
	}
	scr := xproto.Setup(c).DefaultScreen(c)
	win, err := xproto.NewWindowId(c)
	if err != nil {
		return "", err
	}
	if err := xproto.CreateWindowChecked(c, 0, win, scr.Root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly,
		scr.RootVisual, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange}).Check(); err != nil {
		return "", err
	}
	defer xproto.DestroyWindow(c, win)
	try := func(target xproto.Atom) (string, bool, error) {
		xproto.ConvertSelection(c, win, clip, target, prop, xproto.TimeCurrentTime)
		evs := make(chan xgb.Event, 1)
		go func() {
			for {
				ev, err := c.WaitForEvent()
				if ev == nil && err == nil {
					close(evs)
					return
				}
				if sn, ok := ev.(xproto.SelectionNotifyEvent); ok && sn.Requestor == win {
					evs <- sn
					return
				}
			}
		}()
		select {
		case ev, ok := <-evs:
			if !ok {
				return "", false, errors.New("the X11 connection closed")
			}
			if ev.(xproto.SelectionNotifyEvent).Property == 0 {
				return "", false, nil // the owner has no text of this kind
			}
		case <-time.After(2 * time.Second):
			return "", false, errors.New("the clipboard did not answer")
		}
		r, err := xproto.GetProperty(c, true, win, prop, xproto.GetPropertyTypeAny, 0, 1<<14).Reply()
		if err != nil {
			return "", false, err
		}
		return string(r.Value), true, nil
	}
	for _, target := range []xproto.Atom{utf8, xproto.AtomString} {
		s, ok, err := try(target)
		if err != nil {
			return "", err
		}
		if ok {
			return s, nil
		}
	}
	return "", errors.New("the clipboard holds no text")
}
