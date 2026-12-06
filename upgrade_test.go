package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func awaitScan(t *testing.T, a *App) State {
	t.Helper()
	end := time.Now().Add(10 * time.Second)
	for time.Now().Before(end) {
		s := a.snapshot()
		if !s.Busy {
			if s.Error != "" {
				t.Fatal(s.Error)
			}
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
	return State{}
}
func writeTest(t *testing.T, p string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte("test"), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestRecentFavoritesAndLegacyAdd(t *testing.T) {
	root := t.TempDir()
	settings := filepath.Join(t.TempDir(), "prefs.json")
	old := filepath.Join(root, "Original", "old.txt")
	writeTest(t, old)
	loaded, e := scan(context.Background(), root, func(int, int) {})
	if e != nil {
		t.Fatal(e)
	}
	p, _ := indexPath(root)
	if e = save(p, loaded); e != nil {
		t.Fatal(e)
	}
	a := newApp(settings)
	if e = a.selectRoot(root); e != nil {
		t.Fatal(e)
	}
	if !a.snapshot().HasIndex {
		t.Fatal("legacy snapshot not opened")
	}
	if e = a.favorite(root, true); e != nil {
		t.Fatal(e)
	}
	b := newApp(settings)
	if list := b.snapshot().Folders; len(list) != 1 || !list[0].Favorite || list[0].Path != root {
		t.Fatal(list)
	}
	if e = b.selectRoot(root); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(old); e != nil {
		t.Fatal(e)
	}
	writeTest(t, filepath.Join(root, "Original", "new-nested", "fresh.txt"))
	if e = b.startJob(root, "add"); e != nil {
		t.Fatal(e)
	}
	if s := awaitScan(t, b); s.Indexed != 4 || s.Result != "2 new items added." {
		t.Fatal(s)
	}
	if _, n := search(b.index, "old.txt", "files", 300); n != 1 {
		t.Fatal("add mode removed an old entry")
	}
	if _, n := search(b.index, "fresh.txt", "files", 300); n != 1 {
		t.Fatal("missing nested addition")
	}
	if e = b.startJob(root, "add"); e != nil {
		t.Fatal(e)
	}
	if s := awaitScan(t, b); s.Indexed != 4 || s.Result != "0 new items added." {
		t.Fatal(s)
	}
	if e = b.startJob(root, "full"); e != nil {
		t.Fatal(e)
	}
	if s := awaitScan(t, b); s.Indexed != 3 {
		t.Fatal(s)
	}
	if _, n := search(b.index, "old.txt", "files", 300); n != 0 {
		t.Fatal("full rebuild kept deleted item")
	}
}
func TestCheckpointAcrossProcessRestart(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 3; i++ {
		writeTest(t, filepath.Join(root, fmt.Sprintf("dir%d", i), "inside.txt"))
	}
	a := newApp(filepath.Join(t.TempDir(), "prefs.json"))
	if e := a.selectRoot(root); e != nil {
		t.Fatal(e)
	}
	c := checkpoint{Version: 1, Mode: "full", Pending: []string{"."}}
	var pause atomic.Bool
	_, e := walkJob(context.Background(), root, Index{}, &c, &pause, func(n, _ int) {
		if n == 3 {
			pause.Store(true)
		}
	})
	if e != errPaused || len(c.Pending) != 3 || len(c.Entries) != 3 {
		t.Fatalf("%v %+v", e, c)
	}
	cp := checkpointPath(a.storage)
	if e = saveCheckpoint(cp, c); e != nil {
		t.Fatal(e)
	}
	a = newApp("")
	if e = a.selectRoot(root); e != nil {
		t.Fatal(e)
	}
	if s := a.snapshot(); !s.Paused || s.Count != 3 || s.HasIndex {
		t.Fatal(s)
	}
	if e = a.startJob(root, "resume"); e != nil {
		t.Fatal(e)
	}
	if s := awaitScan(t, a); s.Indexed != 6 || !s.HasIndex || s.Paused {
		t.Fatal(s)
	}
	if _, e = os.Stat(cp); !os.IsNotExist(e) {
		t.Fatal("checkpoint should be removed")
	}
}
