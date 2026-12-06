package main

import (
	"container/heap"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}
func prepareEntry(e *Entry) { e.Lower = strings.ToLower(e.Name); e.Tokens = words(e.Lower) }

// Conservative typo tolerance: no fuzzy matching of short words or numbers.
func typoLimit(s string) int {
	n := utf8.RuneCountInString(s)
	if n < 4 || n > 64 {
		return 0
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return 0
		}
	}
	if n >= 8 {
		return 2
	}
	return 1
}

// Bounded optimal-string-alignment distance includes adjacent transpositions.
func distance(a, b string, max int) int {
	ar, br := []rune(a), []rune(b)
	n, m := len(ar), len(br)
	if n-m > max || m-n > max {
		return max + 1
	}
	if m > 128 {
		return max + 1
	}
	var older, prev, cur [130]int
	for j := 0; j <= m; j++ {
		prev[j] = j
	}
	for i := 1; i <= n; i++ {
		cur[0] = i
		best := cur[0]
		for j := 1; j <= m; j++ {
			cost := 0
			if ar[i-1] != br[j-1] {
				cost = 1
			}
			v := prev[j] + 1
			if cur[j-1]+1 < v {
				v = cur[j-1] + 1
			}
			if prev[j-1]+cost < v {
				v = prev[j-1] + cost
			}
			if i > 1 && j > 1 && ar[i-1] == br[j-2] && ar[i-2] == br[j-1] && older[j-2]+1 < v {
				v = older[j-2] + 1
			}
			cur[j] = v
			if v < best {
				best = v
			}
		}
		if best > max {
			return max + 1
		}
		older, prev, cur = prev, cur, older
	}
	return prev[m]
}

type term struct {
	text  string
	typos int
}

func relevance(e Entry, q string, terms []term) int {
	if e.Lower == q {
		return 0
	}
	if strings.TrimSuffix(e.Lower, filepath.Ext(e.Lower)) == q {
		return 1
	}
	if strings.Contains(e.Lower, q) {
		return 10
	}
	score := 20
	for _, t := range terms {
		if strings.Contains(e.Lower, t.text) {
			whole := false
			for _, w := range e.Tokens {
				if w == t.text {
					whole = true
					break
				}
			}
			if !whole {
				score += 3
			}
			continue
		}
		if t.typos == 0 {
			return -1
		}
		best := t.typos + 1
		for _, w := range e.Tokens {
			if d := distance(t.text, w, t.typos); d < best {
				best = d
				if d == 1 {
					break
				}
			}
		}
		if best > t.typos {
			return -1
		}
		score += 100 + best*10
	}
	return score
}

type ranked struct {
	entry Entry
	score int
}

func better(a, b ranked) bool {
	if a.score != b.score {
		return a.score < b.score
	}
	if len(a.entry.Lower) != len(b.entry.Lower) {
		return len(a.entry.Lower) < len(b.entry.Lower)
	}
	if a.entry.Lower != b.entry.Lower {
		return a.entry.Lower < b.entry.Lower
	}
	return a.entry.Path < b.entry.Path
}

type matches []ranked

func (h matches) Len() int           { return len(h) }
func (h matches) Less(i, j int) bool { return better(h[j], h[i]) }
func (h matches) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *matches) Push(x any)        { *h = append(*h, x.(ranked)) }
func (h *matches) Pop() any          { a := *h; x := a[len(a)-1]; *h = a[:len(a)-1]; return x }
func search(idx Index, q, kind string, limit int) ([]Entry, int) {
	return searchFiltered(idx, q, kind, limit, Filters{})
}
func searchFiltered(idx Index, q, kind string, limit int, filters Filters) ([]Entry, int) {
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Entry{}
	if (q == "" && !filters.active()) || limit <= 0 || utf8.RuneCountInString(q) > 256 {
		return out, 0
	}
	// Whitespace-separated words can appear in any order; punctuation stays literal.
	pieces := strings.Fields(q)
	if len(pieces) > 16 {
		return out, 0
	}
	terms := make([]term, 0, len(pieces))
	for _, s := range pieces {
		terms = append(terms, term{s, typoLimit(s)})
	}
	h := &matches{}
	heap.Init(h)
	total := 0
	for _, e := range idx.Entries {
		if kind == "files" && e.Folder || kind == "folders" && !e.Folder {
			continue
		}
		if !filters.matches(e) {
			continue
		}
		score := relevance(e, q, terms)
		if score < 0 {
			continue
		}
		total++
		r := ranked{e, score}
		if h.Len() < limit {
			heap.Push(h, r)
		} else if better(r, (*h)[0]) {
			(*h)[0] = r
			heap.Fix(h, 0)
		}
	}
	out = make([]Entry, h.Len())
	for i := len(out) - 1; i >= 0; i-- {
		r := heap.Pop(h).(ranked)
		if r.score >= 100 {
			r.entry.Match = "Similar name"
		}
		r.entry.Path = filepath.Join(idx.Root, filepath.FromSlash(r.entry.Path))
		out[i] = r.entry
	}
	return out, total
}
