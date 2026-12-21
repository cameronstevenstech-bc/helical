package main

import "strings"

// writeProblem explains why a folder cannot be written to, in words a person can act on, instead of a bare
// "permission denied". goTo, when set, is a folder that holds what the person was probably looking for (the drive
// mounted somewhere else), offered as a "Go there" button.
type writeProblem struct {
	title, body string
	goTo        string
}

// checkWritable runs before an action writes into dir (Paste, Zip, New folder or file, Rename). When dir cannot be
// written to it shows why and reports false. Servers and archives are left to their own messages.
func (g *Game) checkWritable(dir, action string) bool {
	if dir == "" || isRemote(dir) {
		return true
	}
	if _, _, ok := splitVirtual(dir); ok {
		return true
	}
	wp := diagnoseWrite(dir)
	if wp == nil {
		return true
	}
	title := "Can't " + action + " here"
	if wp.title != "" {
		title = wp.title
	}
	if wp.goTo != "" {
		to := wp.goTo
		g.modal = &modalState{title: title, body: wp.body, ok: "Go there", cancel: "Close",
			fn: func() { g.navigate(to, "", false) }}
	} else {
		g.modal = &modalState{title: title, body: wp.body, ok: "OK", cancel: "-"}
	}
	return false
}

// fatBadChars reports the characters in name that FAT and exFAT drives (most USB sticks and SD cards) do not allow.
func fatBadChars(name string) string {
	bad := ""
	for _, r := range name {
		if strings.ContainsRune(`:?*"<>|\`, r) && !strings.ContainsRune(bad, r) {
			bad += string(r)
		}
	}
	return bad
}

// mountsUnder are the usual places a drive is mounted on Linux; an empty folder there with nothing mounted on it is
// almost always a drive that is not plugged in or was mounted somewhere else.
func mountsUnder(dir string) bool {
	for _, p := range []string{"/mnt/", "/media/", "/run/media/"} {
		if strings.HasPrefix(dir+"/", p) && dir+"/" != p {
			return true
		}
	}
	return false
}

func quotePath(p string) string {
	if strings.ContainsAny(p, " '\"$`\\") {
		return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
	}
	return p
}
