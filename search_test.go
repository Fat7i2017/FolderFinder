package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func testIndex(names ...string) Index {
	i := Index{Root: "/test"}
	for _, n := range names {
		e := Entry{Name: n, Path: n}
		prepareEntry(&e)
		i.Entries = append(i.Entries, e)
	}
	return i
}
func TestSmartSearch(t *testing.T) {
	i := testIndex("Hotel Banner.pdf", "Banner Hotel Final.pdf", "Hotel Banana.pdf", "Hotel Banners.pdf", "Baner Hotel.pdf", "Beach Poster.pdf", "HOTEL BANER.pdf")
	for _, q := range []string{"banner hotel", "HOTEL banner", "hot bann"} {
		r, n := search(i, q, "all", 300)
		if n < 3 {
			t.Fatalf("%s: %d", q, n)
		}
		if !strings.Contains(strings.ToLower(r[0].Name), "banner") {
			t.Fatalf("bad ranking %s %+v", q, r)
		}
	}
	r, _ := search(i, "hotel baner", "all", 300)
	if r[0].Name != "HOTEL BANER.pdf" {
		t.Fatal("exact should beat fuzzy", r)
	}
	r, n := search(testIndex("Poster.pdf", "Possum.pdf"), "psoter", "all", 300)
	if n != 1 || r[0].Name != "Poster.pdf" {
		t.Fatal("transpose", r, n)
	}
	_, n = search(i, "hotel nonexistent", "all", 300)
	if n != 0 {
		t.Fatal("all query terms required", n)
	}
	_, n = search(testIndex("2026.pdf"), "2027", "all", 300)
	if n != 0 {
		t.Fatal("numeric fuzzy false positive")
	}
	_, n = search(testIndex("bar.pdf"), "car", "all", 300)
	if n != 0 {
		t.Fatal("short fuzzy false positive")
	}
}
func TestSmartUnicode(t *testing.T) {
	i := testIndex("فندق سوليمار بوستر.pdf", "ÄPFEL HOTEL.pdf")
	r, n := search(i, "بوستر فندق", "all", 300)
	if n != 1 || r[0].Name != "فندق سوليمار بوستر.pdf" {
		t.Fatal(r, n)
	}
	_, n = search(i, "سوليمر", "all", 300)
	if n != 1 {
		t.Fatal("Arabic missing character", n)
	}
	_, n = search(i, "äpfel", "all", 300)
	if n != 1 {
		t.Fatal("Unicode case", n)
	}
}
func TestSmartRankingAndCap(t *testing.T) {
	i := testIndex()
	for n := 0; n < 500; n++ {
		e := Entry{Name: fmt.Sprintf("Baner %d.pdf", n), Path: fmt.Sprint(n)}
		prepareEntry(&e)
		i.Entries = append(i.Entries, e)
	}
	e := Entry{Name: "Banner.pdf", Path: "exact"}
	prepareEntry(&e)
	i.Entries = append(i.Entries, e)
	r, n := search(i, "banner", "all", 300)
	if n != 501 || len(r) != 300 || r[0].Name != "Banner.pdf" {
		t.Fatal(n, len(r), r[0])
	}
}
func TestSmartMillion(t *testing.T) {
	i := Index{}
	for n := 0; n < 1000000; n++ {
		e := Entry{Name: fmt.Sprintf("Hotel Banner %07d.pdf", n), Path: fmt.Sprint(n)}
		prepareEntry(&e)
		i.Entries = append(i.Entries, e)
	}
	for _, q := range []string{"banner hotel", "hotel baner", "xyzmissing"} {
		start := time.Now()
		_, n := search(i, q, "all", 300)
		t.Logf("1M smart %q = %d in %s", q, n, time.Since(start))
	}
}

func TestSimilarNamesExcludedAndOldIndex(t *testing.T) {
	i := testIndex("Banner.pdf", "Banana.pdf", "Banners.pdf", "Baner.pdf")
	r, _ := search(i, "banner", "all", 300)
	for _, e := range r {
		if e.Name == "Banana.pdf" {
			t.Fatal("unrelated name admitted")
		}
	}
	for j := range i.Entries {
		i.Entries[j].Tokens = nil
	}
	i.Version = 2
	p := t.TempDir() + "/old.gz"
	if e := save(p, i); e != nil {
		t.Fatal(e)
	}
	loaded, e := load(p)
	if e != nil {
		t.Fatal(e)
	}
	r, n := search(loaded, "banenr", "all", 300)
	if n != 2 || r[0].Match != "Similar name" {
		t.Fatal("old saved index fuzzy support", r, n)
	}
}
