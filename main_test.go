package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIndexRoundTrip(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "Brand"), 0700)
	os.WriteFile(filepath.Join(root, "Brand", "LOGO عربي.svg"), []byte("data"), 0600)
	os.WriteFile(filepath.Join(root, "100%_final.pdf"), nil, 0600)
	idx, e := scan(context.Background(), root, func(int, int) {})
	if e != nil || len(idx.Entries) != 3 {
		t.Fatalf("%v %+v", e, idx)
	}
	p := filepath.Join(t.TempDir(), "index.gz")
	if e = save(p, idx); e != nil {
		t.Fatal(e)
	}
	if e = save(p, idx); e != nil {
		t.Fatal(e)
	}
	got, e := load(p)
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{"logo", "عربي", "SVG"} {
		r, n := search(got, q, "files", 300)
		if n != 1 || len(r) != 1 {
			t.Fatal(q, n)
		}
	}
	_, n := search(got, "brand", "folders", 300)
	if n != 1 {
		t.Fatal(n)
	}
	_, n = search(got, "%_", "all", 300)
	if n != 1 {
		t.Fatal(n)
	}
}
func TestCancelAndInvalid(t *testing.T) {
	c, cancel := context.WithCancel(context.Background())
	cancel()
	_, e := scan(c, t.TempDir(), func(int, int) {})
	if e != context.Canceled {
		t.Fatal(e)
	}
	_, e = scan(context.Background(), "/missing/folderfinder-test", func(int, int) {})
	if e == nil {
		t.Fatal("expected error")
	}
}
func TestSymlinkDoesNotRecurse(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "child"), 0700)
	if e := os.Symlink(root, filepath.Join(root, "child", "loop")); e != nil {
		t.Skip(e)
	}
	i, e := scan(context.Background(), root, func(int, int) {})
	if e != nil || len(i.Entries) != 2 {
		t.Fatalf("%v %d", e, len(i.Entries))
	}
}
func TestLimits(t *testing.T) {
	i := Index{}
	for n := 0; n < 1000; n++ {
		i.Entries = append(i.Entries, Entry{Name: "logo", Lower: "logo"})
	}
	r, n := search(i, "logo", "all", 300)
	if n != 1000 || len(r) != 300 {
		t.Fatal(n, len(r))
	}
	_, n = search(i, " ", "all", 300)
	if n != 0 {
		t.Fatal(n)
	}
}
func TestMillionSearch(t *testing.T) {
	i := Index{}
	for n := 0; n < 1000000; n++ {
		name := fmt.Sprintf("Artwork_%07d.pdf", n)
		i.Entries = append(i.Entries, Entry{Name: name, Lower: strings.ToLower(name), Path: "/archive/" + name})
	}
	start := time.Now()
	r, n := search(i, "99999", "all", 300)
	t.Logf("1 million names: %s, %d matches", time.Since(start), n)
	if n != 19 || len(r) != 19 {
		t.Fatal(n)
	}
}

func TestPortableIndexMovedRoot(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "Brand"), 0700)
	os.WriteFile(filepath.Join(root, "Brand", "LOGO.svg"), nil, 0600)
	idx, e := scan(context.Background(), root, func(int, int) {})
	if e != nil {
		t.Fatal(e)
	}
	p, _ := indexPath(root)
	if e = save(p, idx); e != nil {
		t.Fatal(e)
	}
	raw, e := load(p)
	if e != nil || raw.Root != "" || filepath.IsAbs(raw.Entries[1].Path) {
		t.Fatalf("not portable: %+v %v", raw, e)
	}
	moved := filepath.Join(t.TempDir(), "different-mount")
	if e = os.Rename(root, moved); e != nil {
		t.Fatal(e)
	}
	a := &App{}
	if e = a.selectRoot(moved); e != nil {
		t.Fatal(e)
	}
	r, n := search(a.index, "logo", "all", 300)
	if n != 1 || r[0].Path != filepath.Join(moved, "Brand", "LOGO.svg") {
		t.Fatal(r, n)
	}
	fresh, e := scan(context.Background(), moved, func(int, int) {})
	if e != nil || len(fresh.Entries) != 2 {
		t.Fatalf("indexed own metadata: %d %v", len(fresh.Entries), e)
	}
	empty := t.TempDir()
	if e = a.selectRoot(empty); e != nil {
		t.Fatal(e)
	}
	if a.snapshot().Busy || a.snapshot().Indexed != 0 {
		t.Fatal("selection must not scan")
	}
	if _, e = os.Stat(filepath.Join(empty, ".folderfinder")); !os.IsNotExist(e) {
		t.Fatal("selection wrote metadata")
	}
}
