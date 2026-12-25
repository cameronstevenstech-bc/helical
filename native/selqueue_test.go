package main

import "testing"

func TestSelQueue(t *testing.T) {
	g := &Game{pickList: []entry{
		{Name: "b.mp3", Path: "/m/b.mp3", Ext: "mp3"},
		{Name: "notes.txt", Path: "/m/notes.txt", Ext: "txt"},
		{Name: "a.ogg", Path: "/m/a.ogg", Ext: "ogg"},
		{Name: "Sub", Path: "/m/Sub", Dir: true},
		{Name: "c.wav", Path: "/m/c.wav", Ext: "wav"},
	}}
	q, at := g.selQueue("/m/a.ogg")
	if len(q) != 3 || at != 1 || q[0].path != "/m/b.mp3" || q[2].title != "c" {
		t.Fatalf("queue %+v at %d", q, at)
	}
	if q, _ := g.selQueue("/m/other.mp3"); q != nil {
		t.Error("a song not on the Select list starts no queue")
	}
	g.pickList = g.pickList[:2] // one song only
	if q, _ := g.selQueue("/m/b.mp3"); q != nil {
		t.Error("one song is not a queue")
	}
}
