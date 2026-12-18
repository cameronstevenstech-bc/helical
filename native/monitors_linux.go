//go:build linux

package main

import (
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/xproto"
)

// screenRects asks X11 (RandR) where each monitor is: position and size in the desktop, rotation included.
// Ebitengine 2.8 gives monitor sizes but not positions. nil when X11 cannot say.
func screenRects() []rectI {
	c, err := xgb.NewConn()
	if err != nil {
		return nil
	}
	defer c.Close()
	if randr.Init(c) != nil {
		return nil
	}
	root := xproto.Setup(c).DefaultScreen(c).Root
	r, err := randr.GetMonitors(c, root, true).Reply()
	if err != nil {
		return nil
	}
	var out []rectI
	for _, m := range r.Monitors {
		if m.Width > 0 && m.Height > 0 {
			ri := rectI{int(m.X), int(m.Y), int(m.Width), int(m.Height)}
			if m.Primary {
				out = append([]rectI{ri}, out...)
			} else {
				out = append(out, ri)
			}
		}
	}
	return out
}
