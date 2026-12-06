package main

import (
	"testing"
	"time"
)

func TestFilters(t *testing.T) {
	i := testIndex("Hotel Banner.PDF", "Hotel Banner.ai", "Hotel Poster.png", "Hotel Folder", "Hotel Unknown.pdf")
	i.Entries[3].Folder = true
	for j := 0; j < 4; j++ {
		i.Entries[j].HasModified = true
		i.Entries[j].Modified = time.Date(2026, 11, 16, 23, 59, 59, 0, time.Local).Unix()
	}
	f, e := parseFilters("pdf", "", "2026-11-16", "2026-11-16")
	if e != nil {
		t.Fatal(e)
	}
	r, n := searchFiltered(i, "hotel", "all", 300, f)
	if n != 1 || r[0].Name != "Hotel Banner.PDF" {
		t.Fatal(r, n)
	}
	f, _ = parseFilters("", ".AI, *.png", "", "")
	_, n = searchFiltered(i, "", "all", 300, f)
	if n != 2 {
		t.Fatal("filter only", n)
	}
	f, _ = parseFilters("images", ".ai", "", "")
	_, n = searchFiltered(i, "hotel", "all", 300, f)
	if n != 0 {
		t.Fatal("filters must intersect", n)
	}
	f, _ = parseFilters("", "", "2026-11-17", "")
	_, n = searchFiltered(i, "hotel", "all", 300, f)
	if n != 0 {
		t.Fatal("date boundary", n)
	}
	f, _ = parseFilters("", "", "", "2026-11-15")
	_, n = searchFiltered(i, "hotel", "all", 300, f)
	if n != 0 {
		t.Fatal("inclusive end", n)
	}
	if _, e = parseFilters("", "", "2026-11-17", "2026-11-16"); e == nil {
		t.Fatal("inverted range")
	}
	if _, e = parseFilters("nope", "", "", ""); e == nil {
		t.Fatal("bad category")
	}
	if _, e = parseFilters("", "", "bad", ""); e == nil {
		t.Fatal("bad date")
	}
}

func TestOldIndexDateAvailability(t *testing.T) {
	root := t.TempDir()
	old := testIndex("a.pdf")
	old.Version = 2
	p, _ := indexPath(root)
	if e := save(p, old); e != nil {
		t.Fatal(e)
	}
	a := &App{}
	if e := a.selectRoot(root); e != nil {
		t.Fatal(e)
	}
	if a.snapshot().Dates {
		t.Fatal("old dates falsely reported available")
	}
	if a.snapshot().Busy {
		t.Fatal("must never auto scan")
	}
}
