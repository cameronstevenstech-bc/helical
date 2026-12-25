package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

const audioRate = 48000

var audioCtx *audio.Context

// audioExts are the formats the built-in player can decode (pure Go, no extra libraries).
var audioExts = map[string]bool{"mp3": true, "wav": true, "ogg": true, "oga": true}

// otherAudioExts are recognised as audio but cannot be played in the panel; "Open" still works.
var otherAudioExts = map[string]bool{"flac": true, "m4a": true, "aac": true, "opus": true, "wma": true, "weba": true, "aiff": true, "mid": true}

// canPlayExt: a format the panel plays, or a playlist (its tracks play one after the other).
func canPlayExt(ext string) bool { return audioExts[ext] || isM3UExt(ext) }

func isAudio(e *entry) bool {
	return e != nil && !e.Dir && (audioExts[e.Ext] || isM3UExt(e.Ext) || otherAudioExts[e.Ext])
}

// audioState is the one player the panel controls: it belongs to a single file and is dropped when the selection changes.
type audioState struct {
	path    string
	ent     entry // the file being played (kept so the player can show its name wherever you are)
	p       *audio.Player
	f       *os.File
	total   time.Duration
	err     string
	started bool // Play was pressed at least once and the file is loaded

	// a playlist: the tracks that can be played (the rest are skipped), the one that is on, and a note about the skipped
	queue []qTrack
	qi    int
	note  string
}

type qTrack struct{ path, ext, title string }

func (a *audioState) isList() bool {
	return a != nil && isM3UExt(strings.ToLower(strings.TrimPrefix(filepath.Ext(a.path), ".")))
}

func (a *audioState) close() {
	if a == nil {
		return
	}
	if a.p != nil {
		_ = a.p.Close()
	}
	if a.f != nil {
		_ = a.f.Close()
	}
	a.p, a.f = nil, nil
}

func (a *audioState) playing() bool { return a != nil && a.p != nil && a.p.IsPlaying() }

func (a *audioState) pos() time.Duration {
	if a == nil || a.p == nil {
		return 0
	}
	return a.p.Position()
}

// load opens and decodes the file once, on the first Play. A playlist is read first and its first track opened.
func (a *audioState) load(ext string) {
	if a.p != nil || a.err != "" {
		return
	}
	if isM3UExt(ext) {
		if a.queue == nil && !a.openQueue() {
			return
		}
		a.openFile(a.queue[a.qi].path, a.queue[a.qi].ext)
		return
	}
	a.openFile(a.path, ext)
}

// openQueue reads the playlist and keeps the tracks this player can play (found on disk, MP3 / WAV / OGG).
func (a *audioState) openQueue() bool {
	info, err := parseM3U(a.path)
	if err != nil {
		a.err = "Could not read the playlist: " + err.Error()
		return false
	}
	for _, t := range info.Tracks {
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(t.Path), "."))
		if t.Path != "" && audioExts[ext] {
			a.queue = append(a.queue, qTrack{t.Path, ext, t.Title})
		}
	}
	if skipped := len(info.Tracks) - len(a.queue); skipped > 0 && len(a.queue) > 0 {
		a.note = fmtN(int64(skipped)) + " of " + fmtN(int64(len(info.Tracks))) + " entries are skipped (missing, a web address, or not MP3, WAV or OGG)."
	}
	if len(a.queue) == 0 {
		a.queue = nil
		a.err = "Nothing in this playlist can be played here"
		if info.Missing > 0 {
			a.err += ": " + fmtN(int64(info.Missing)) + " of its files are missing. Use Check playlist below."
		} else {
			a.err += " (only MP3, WAV and OGG play)."
		}
		return false
	}
	return true
}

// gotoTrack switches to track i of a playlist, playing it when play is set. A track that cannot be opened is skipped.
func (a *audioState) gotoTrack(i int, play bool) {
	for tries := 0; tries < len(a.queue); tries++ {
		if a.p != nil {
			_ = a.p.Close()
		}
		if a.f != nil {
			_ = a.f.Close()
		}
		a.p, a.f, a.err, a.qi = nil, nil, "", i
		a.openFile(a.queue[i].path, a.queue[i].ext)
		if a.p != nil {
			if play {
				a.started = true
				a.p.Play()
			} else {
				a.started = false
			}
			return
		}
		if !play || i+1 >= len(a.queue) {
			return
		}
		i++
	}
}

func (a *audioState) nextTrack() {
	if a != nil && a.queue != nil && a.qi+1 < len(a.queue) {
		a.gotoTrack(a.qi+1, a.playing())
	}
}

func (a *audioState) openFile(path, ext string) {
	if !audioExts[ext] {
		a.err = "This player handles MP3, WAV and OGG. Use Open for ." + ext + " files."
		return
	}
	if audioCtx == nil && !audioAvailable() {
		a.err = "No audio output is available on this computer."
		return
	}
	if audioCtx == nil {
		audioCtx = audio.NewContext(audioRate)
	}
	rp, rerr := realFile(path)
	if rerr != nil {
		a.err = "Could not open the file: " + rerr.Error()
		return
	}
	f, err := os.Open(rp)
	if err != nil {
		a.err = "Could not open the file."
		return
	}
	var src io.ReadSeeker
	var length int64
	switch strings.ToLower(ext) {
	case "mp3":
		s, e := mp3.DecodeWithSampleRate(audioRate, f)
		src, length, err = s, 0, e
		if e == nil {
			length = s.Length()
		}
	case "wav":
		s, e := wav.DecodeWithSampleRate(audioRate, f)
		src, length, err = s, 0, e
		if e == nil {
			length = s.Length()
		}
	default: // ogg, oga
		s, e := vorbis.DecodeWithSampleRate(audioRate, f)
		src, length, err = s, 0, e
		if e == nil {
			length = s.Length()
		}
	}
	if err != nil {
		_ = f.Close()
		a.err = "This file could not be decoded."
		return
	}
	p, err := audioCtx.NewPlayer(src)
	if err != nil {
		_ = f.Close()
		a.err = "No audio output is available."
		return
	}
	a.f, a.p = f, p
	a.total = time.Duration(length) * time.Second / time.Duration(4*audioRate) // 16-bit stereo
}

func (a *audioState) toggle(ext string) {
	a.load(ext)
	if a.p == nil {
		return
	}
	if a.p.IsPlaying() {
		a.p.Pause()
		return
	}
	a.started = true
	a.p.Play()
}

func (a *audioState) stop() {
	if a == nil || a.p == nil {
		return
	}
	a.p.Pause()
	if a.queue != nil && a.qi != 0 {
		a.gotoTrack(0, false)
		return
	}
	_ = a.p.Rewind()
}

// toStart goes back to the start of the track; in a playlist, a second press near the start goes to the track before.
func (a *audioState) toStart() {
	if a == nil || a.p == nil {
		return
	}
	if a.queue != nil && a.qi > 0 && a.p.Position() < 3*time.Second {
		a.gotoTrack(a.qi-1, a.playing())
		return
	}
	_ = a.p.Rewind()
}

func (a *audioState) seekFrac(f float64) {
	if a == nil || a.p == nil || a.total <= 0 {
		return
	}
	if f < 0 {
		f = 0
	} else if f > 1 {
		f = 1
	}
	_ = a.p.Seek(time.Duration(f * float64(a.total)))
}

func fmtClock(d time.Duration) string {
	s := int(d.Seconds())
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ---- Game glue ----

// active: playing, or paused part-way through. Such a track keeps its player in the panel wherever you go.
func (a *audioState) active() bool {
	return a != nil && a.p != nil && (a.p.IsPlaying() || (a.started && a.p.Position() > 0))
}

// audSync runs every frame. It rewinds a track that has ended, drops a track nobody needs any more, and, when the
// play-persist LED is lit, switches to the song the focus has come to rest on while another one is playing.
func (g *Game) audSync(now time.Time) {
	if g.aud != nil && g.aud.started && g.aud.p != nil && !g.aud.p.IsPlaying() && g.aud.total > 0 && g.aud.p.Position() >= g.aud.total-50*time.Millisecond {
		if g.aud.queue != nil && g.aud.qi+1 < len(g.aud.queue) {
			g.aud.gotoTrack(g.aud.qi+1, true)
		} else if g.aud.queue != nil {
			g.aud.gotoTrack(0, false)
		} else {
			g.aud.started = false
			_ = g.aud.p.Rewind()
		}
	}
	e := g.cur()
	dir := ""
	if g.list != nil {
		dir = g.list.Path
	}
	if dir != g.lastAudDir { // just changed folder: arriving on a song does not switch to it
		g.lastAudDir = dir
		g.noFollow = ""
		if e != nil {
			g.noFollow = e.Path
		}
	} else if e == nil || e.Path != g.noFollow {
		g.noFollow = ""
	}
	focusAudio := isAudio(e)
	if g.aud != nil && !g.aud.active() && !(focusAudio && e.Path == g.aud.path) {
		g.aud.close()
		g.aud = nil
	}
	if !g.noFollowAud && g.aud.playing() && focusAudio && canPlayExt(e.Ext) && e.Path != g.aud.path && e.Path != g.noFollow {
		if g.followPath != e.Path {
			g.followPath, g.followSince = e.Path, now
		} else if now.Sub(g.followSince) > 300*time.Millisecond {
			old := g.aud
			g.aud = &audioState{path: e.Path, ent: *e}
			g.aud.toggle(e.Ext)
			old.close()
			g.followPath = ""
		}
	} else {
		g.followPath = ""
	}
}

// playerFor says which track the player area shows: the one that is playing, else the focused song, else a track
// paused part-way. persist is true when it is not the focused file.
func (g *Game) playerFor() (ent *entry, persist bool) {
	e := g.cur()
	a := g.aud
	switch {
	case a != nil && a.playing():
		ent = &a.ent
	case isAudio(e):
		if a != nil && a.path == e.Path {
			ent = &a.ent
		} else {
			ent = e
		}
	case a.active():
		ent = &a.ent
	}
	return ent, ent != nil && (e == nil || ent.Path != e.Path)
}

// audFor returns the state for the file shown in the player, creating it if needed.
func (g *Game) audFor(e *entry) *audioState {
	if g.aud == nil || g.aud.path != e.Path {
		g.aud.close()
		g.aud = &audioState{path: e.Path, ent: *e}
	}
	return g.aud
}

func (g *Game) audToggleSelected() {
	if e, _ := g.playerFor(); e != nil {
		g.audToggle(e)
	}
}

// audToggle plays or pauses e. Starting a song that is on the Select list with other songs plays them all, in the
// order of the Select list, from that song on: the same queue (Next, Back, on to the next when one ends) as a playlist.
func (g *Game) audToggle(e *entry) {
	a := g.audFor(e)
	if a.queue == nil && a.p == nil && !isM3UExt(e.Ext) {
		a.queue, a.qi = g.selQueue(e.Path)
	}
	a.toggle(e.Ext)
}

// selQueue: the songs this player can play on the Select list, and where path is among them; nil unless path is one
// of them and there are at least two.
func (g *Game) selQueue(path string) ([]qTrack, int) {
	var q []qTrack
	at := -1
	for _, p := range g.pickList {
		if p.Dir || !audioExts[p.Ext] {
			continue
		}
		if p.Path == path {
			at = len(q)
		}
		q = append(q, qTrack{p.Path, p.Ext, strings.TrimSuffix(p.Name, filepath.Ext(p.Name))})
	}
	if at < 0 || len(q) < 2 {
		return nil, 0
	}
	return q, at
}

// audNext and audBack are the Next and Back buttons for the keyboard (Shift+Right, Shift+Left): the track playing or
// paused, else the song in front.
func (g *Game) audNext() {
	if e, _ := g.playerFor(); e != nil && g.aud != nil && g.aud.path == e.Path {
		g.aud.nextTrack()
	}
}

func (g *Game) audBack() {
	if e, _ := g.playerFor(); e != nil && g.aud != nil && g.aud.path == e.Path {
		g.aud.toStart()
	}
}

func (a *audioState) totalDur() time.Duration {
	if a == nil {
		return 0
	}
	return a.total
}

// audioAvailable says whether there is anywhere to send sound. On Linux, Ebitengine ends the whole program when the sound
// system cannot be opened (a server, a container, a computer with no sound card), so look first: a sound device, or a
// PulseAudio / PipeWire socket. Elsewhere the system always has an output.
func audioAvailable() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	if m, _ := filepath.Glob("/dev/snd/pcm*"); len(m) > 0 {
		return true
	}
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		for _, n := range []string{"pulse/native", "pipewire-0"} {
			if _, err := os.Stat(filepath.Join(d, n)); err == nil {
				return true
			}
		}
	}
	return false
}
