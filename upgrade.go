package main

import (
	"compress/gzip"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

type SavedFolder struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Favorite bool   `json:"favorite"`
}
type checkpoint struct {
	Version int
	Mode    string
	Base    time.Time
	Pending []string
	Entries []Entry
	Skipped int
}

var errPaused = errors.New("paused")

func safeRel(p string) bool {
	return p != "" && p != "." && !strings.Contains(p, "\\") &&
		filepath.IsLocal(filepath.FromSlash(p)) && filepath.ToSlash(filepath.Clean(filepath.FromSlash(p))) == p &&
		!strings.EqualFold(strings.SplitN(p, "/", 2)[0], ".folderfinder")
}
func checkpointPath(index string) string {
	return filepath.Join(filepath.Dir(index), "scan-checkpoint.gz")
}

func saveCheckpoint(path string, c checkpoint) error {
	return atomicWrite(path, func(w io.Writer) error {
		z := gzip.NewWriter(w)
		e := gob.NewEncoder(z).Encode(c)
		if ce := z.Close(); e == nil {
			e = ce
		}
		return e
	})
}
func loadCheckpoint(path string) (checkpoint, error) {
	var c checkpoint
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		f, e = os.Open(path + ".previous")
	}
	if e != nil {
		return c, e
	}
	defer f.Close()
	z, e := gzip.NewReader(f)
	if e != nil {
		return c, e
	}
	defer z.Close()
	if e = gob.NewDecoder(z).Decode(&c); e != nil {
		return c, e
	}
	if c.Version != 1 || (c.Mode != "full" && c.Mode != "add") {
		return c, errors.New("unrecognized saved scan")
	}
	for _, p := range c.Pending {
		if p != "." && !safeRel(p) {
			return c, errors.New("unsafe path in saved scan")
		}
	}
	for _, p := range c.Entries {
		if !safeRel(p.Path) {
			return c, errors.New("unsafe entry in saved scan")
		}
	}
	return c, nil
}
func clearCheckpoint(path string) error {
	for _, p := range []string{path + ".previous", path} {
		if e := os.Remove(p); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return nil
}

// Walk filenames only for existing entries in Add mode. No modification,
// removal or date refresh is made to the last committed index in that mode.
func walkJob(ctx context.Context, root string, prior Index, c *checkpoint, pause *atomic.Bool,
	progress func(int, int)) (Index, error) {
	physical, e := filepath.EvalSymlinks(root)
	if e != nil {
		return Index{}, e
	}
	known := make(map[string]struct{}, len(prior.Entries)+len(c.Entries))
	if c.Mode == "add" {
		for _, v := range prior.Entries {
			known[v.Path] = struct{}{}
		}
	}
	for _, v := range c.Entries {
		known[v.Path] = struct{}{}
	}
	dirs := c.Pending
	for len(dirs) > 0 {
		if e := ctx.Err(); e != nil {
			return Index{}, e
		}
		if pause.Load() {
			c.Pending = dirs
			return Index{}, errPaused
		}
		rel := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		dir := filepath.Join(physical, filepath.FromSlash(rel))
		// Do not follow replaced directories or symlink ancestors on resume.
		// The selected root itself may be a real user-chosen mount or alias.
		if rel != "." && c.Version == 1 {
			resolved, err := filepath.EvalSymlinks(dir)
			if err != nil || resolved != dir {
				c.Skipped++
				continue
			}
		}
		items, e := os.ReadDir(dir)
		if e != nil {
			if rel == "." {
				return Index{}, e
			}
			c.Skipped++
			continue
		}
		for _, d := range items {
			if e := ctx.Err(); e != nil {
				return Index{}, e
			}
			p := d.Name()
			if rel != "." {
				p = rel + "/" + p
			}
			if !safeRel(p) {
				if !strings.EqualFold(p, ".folderfinder") {
					c.Skipped++
				}
				continue
			}
			if d.IsDir() {
				dirs = append(dirs, p)
			}
			if _, ok := known[p]; ok {
				continue
			}
			v := Entry{Name: d.Name(), Path: p, Folder: d.IsDir()}
			if inf, e := d.Info(); e == nil {
				v.Modified = inf.ModTime().Unix()
				v.HasModified = true
			}
			c.Entries = append(c.Entries, v)
			known[p] = struct{}{}
			if len(c.Entries)%1000 == 0 {
				progress(len(c.Entries), c.Skipped)
			}
		}
		progress(len(c.Entries), c.Skipped)
	}
	c.Pending = nil
	if pause.Load() {
		return Index{}, errPaused
	}
	if e := ctx.Err(); e != nil {
		return Index{}, e
	}
	idx := Index{Version: 2, Root: root, Dates: true, Updated: time.Now(), Skipped: c.Skipped}
	if c.Mode == "add" {
		if len(c.Entries) == 0 {
			return prior, nil
		}
		idx.Dates = prior.Dates
		idx.Entries = append(make([]Entry, 0, len(prior.Entries)+len(c.Entries)), prior.Entries...)
	}
	for _, v := range c.Entries {
		prepareEntry(&v)
		idx.Entries = append(idx.Entries, v)
	}
	for _, v := range idx.Entries {
		if !v.HasModified {
			idx.MissingDates++
		}
	}
	sort.SliceStable(idx.Entries, func(i, j int) bool { return idx.Entries[i].Lower < idx.Entries[j].Lower })
	return idx, nil
}

func prefsPath() string {
	if dir, e := os.UserConfigDir(); e == nil && dir != "" {
		return filepath.Join(dir, "FolderFinder", "folders.json")
	}
	return ""
}
func newApp(path string) *App {
	a := &App{prefsFile: path}
	if path != "" {
		f, e := os.Open(path)
		if os.IsNotExist(e) {
			f, e = os.Open(path + ".previous")
		}
		if e == nil {
			defer f.Close()
			_ = json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&a.folders)
		}
	}
	return a
}
func (a *App) putFolder(path string, favorite *bool) error {
	var f *SavedFolder
	out := make([]SavedFolder, 0, len(a.folders)+1)
	for _, item := range a.folders {
		same := item.Path == path
		if same {
			copy := item
			f = &copy
			continue
		}
		out = append(out, item)
	}
	if f == nil {
		f = &SavedFolder{Path: path, Name: filepath.Base(path)}
	}
	if favorite != nil {
		f.Favorite = *favorite
	}
	out = append([]SavedFolder{*f}, out...)
	seen := 0
	list := out[:0]
	for _, v := range out {
		if v.Favorite || seen < 12 {
			list = append(list, v)
			if !v.Favorite {
				seen++
			}
		}
	}
	a.folders = list
	if a.prefsFile != "" {
		return atomicWrite(a.prefsFile, func(w io.Writer) error { return json.NewEncoder(w).Encode(a.folders) })
	}
	return nil
}
func (a *App) favorite(path string, on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if path == "" || path != a.index.Root {
		return errors.New("Load the folder before changing its favorite status")
	}
	return a.putFolder(path, &on)
}
func (a *App) setPause() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.state.Busy || a.pause == nil || a.state.Saving {
		return errors.New("There is no scan to pause right now")
	}
	a.pause.Store(true)
	a.state.Pausing = true
	return nil
}
func (a *App) stopScan() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state.Saving {
		return errors.New("Wait for the index or checkpoint to finish saving")
	}
	if a.state.Busy && a.cancel != nil {
		a.cancel()
		return nil
	}
	if a.state.Paused {
		if e := clearCheckpoint(checkpointPath(a.storage)); e != nil {
			return e
		}
		a.state = State{Result: "Paused scan discarded. Previous index kept."}
	}
	return nil
}
func (a *App) startJob(root, mode string) error {
	if mode != "full" && mode != "add" && mode != "resume" {
		return errors.New("Choose a valid scan action")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state.Busy {
		return errors.New("A scan is already running")
	}
	if root == "" || root != a.index.Root {
		return errors.New("Load this folder before indexing")
	}
	path := a.storage
	expected, e := indexPath(root)
	if e != nil {
		return e
	}
	if expected != path {
		return errors.New("Reload this folder before indexing")
	}
	cp := checkpointPath(path)
	prior := a.index
	c := checkpoint{Version: 1, Mode: mode, Base: prior.Updated, Pending: []string{"."}}
	if mode == "add" && prior.Version != 2 {
		return errors.New("Build an index before adding new items")
	}
	if mode == "resume" {
		c, e = loadCheckpoint(cp)
		if e != nil {
			return fmt.Errorf("Cannot resume this scan: %w", e)
		}
		if !c.Base.Equal(prior.Updated) {
			return errors.New("The index changed after this scan was paused. Discard the paused scan and start again.")
		}
	} else if a.state.Paused {
		return errors.New("Resume or discard the paused scan first")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("Cannot save an index here: %w", err)
	}
	probe, err := os.CreateTemp(filepath.Dir(path), "write-check-")
	if err != nil {
		return fmt.Errorf("Cannot save an index here: %w", err)
	}
	probe.Close()
	os.Remove(probe.Name())
	ctx, cancel := context.WithCancel(context.Background())
	p := &atomic.Bool{}
	a.pause = p
	a.cancel = cancel
	a.state = State{Busy: true, Mode: c.Mode, Count: len(c.Entries), Skipped: c.Skipped}
	go func() {
		defer cancel()
		idx, e := walkJob(ctx, root, prior, &c, p, func(n, s int) { a.mu.Lock(); a.state.Count = n; a.state.Skipped = s; a.mu.Unlock() })
		a.mu.Lock()
		// An arriving pause remains actionable up to the commit boundary.
		if ctx.Err() != nil {
			e = ctx.Err()
		} else if e == nil && p.Load() {
			e = errPaused
		}
		pausing := errors.Is(e, errPaused)
		committing := e == nil
		a.state.Saving = pausing || committing
		a.mu.Unlock()
		if pausing {
			e = saveCheckpoint(cp, c)
		}
		if committing && !(c.Mode == "add" && len(c.Entries) == 0) {
			e = save(path, idx)
		}
		var cleanErr error
		if committing && e == nil || errors.Is(e, context.Canceled) {
			cleanErr = clearCheckpoint(cp)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.state.Busy = false
		a.state.Pausing = false
		a.state.Saving = false
		a.pause = nil
		a.cancel = nil
		if e != nil {
			if _, check := loadCheckpoint(cp); check == nil {
				a.state.Paused = true
			}
			if errors.Is(e, context.Canceled) {
				a.state.Result = "Scan cancelled. Previous index kept."
			} else {
				a.state.Error = e.Error()
			}
		} else if pausing {
			a.state.Paused = true
			a.state.Result = "Progress saved. You can quit and resume later."
		} else {
			a.index = idx
			a.state.Result = fmt.Sprintf("%d items indexed.", len(idx.Entries))
			if c.Mode == "add" {
				a.state.Result = fmt.Sprintf("%d new items added.", len(c.Entries))
			}
		}
		if cleanErr != nil {
			a.state.Error = "Could not clear the saved checkpoint: " + cleanErr.Error()
		}
	}()
	return nil
}
