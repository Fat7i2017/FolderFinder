package main

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"embed"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed ui.html ui.js icon.svg
var assets embed.FS

type Entry struct {
	Modified    int64    `json:"modified"`
	HasModified bool     `json:"hasModified"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Folder      bool     `json:"folder"`
	Lower       string   `json:"-"`
	Tokens      []string `json:"-"`
	Match       string   `json:"match,omitempty"`
}
type Index struct {
	Dates        bool
	MissingDates int
	Version      int
	Root         string
	Updated      time.Time
	Entries      []Entry
	Skipped      int
}
type State struct {
	Paused   bool          `json:"paused"`
	Pausing  bool          `json:"pausing"`
	Saving   bool          `json:"saving"`
	Mode     string        `json:"mode"`
	Result   string        `json:"result"`
	HasIndex bool          `json:"hasIndex"`
	Folders  []SavedFolder `json:"folders"`

	Dates        bool   `json:"dates"`
	MissingDates int    `json:"missingDates"`
	Busy         bool   `json:"busy"`
	Count        int    `json:"count"`
	Skipped      int    `json:"skipped"`
	Error        string `json:"error"`
	Root         string `json:"root"`
	Updated      string `json:"updated"`
	Indexed      int    `json:"indexed"`
}
type App struct {
	mu        sync.RWMutex
	index     Index
	state     State
	cancel    context.CancelFunc
	storage   string
	pause     *atomic.Bool
	prefsFile string
	folders   []SavedFolder
}

func scan(ctx context.Context, root string, progress func(int, int)) (Index, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return Index{}, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return Index{}, err
	}
	if !info.IsDir() {
		return Index{}, errors.New("Choose a folder, not a file")
	}
	idx := Index{Version: 2, Root: root, Updated: time.Now(), Dates: true}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e != nil {
			idx.Skipped++
			return nil
		}
		if path == root {
			return nil
		}
		if path == filepath.Join(root, ".folderfinder") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entry := Entry{Name: d.Name(), Path: filepath.ToSlash(rel), Folder: d.IsDir()}
		if info, err := d.Info(); err == nil {
			entry.Modified = info.ModTime().Unix()
			entry.HasModified = true
		} else {
			idx.MissingDates++
		}
		prepareEntry(&entry)
		idx.Entries = append(idx.Entries, entry)
		if len(idx.Entries)%1000 == 0 {
			progress(len(idx.Entries), idx.Skipped)
		}
		return nil
	})
	if err != nil {
		return Index{}, err
	}
	progress(len(idx.Entries), idx.Skipped)
	sort.Slice(idx.Entries, func(i, j int) bool { return idx.Entries[i].Lower < idx.Entries[j].Lower })
	return idx, nil
}
func save(path string, idx Index) error {
	idx.Root = ""
	return atomicWrite(path, func(w io.Writer) error {
		z := gzip.NewWriter(w)
		err := gob.NewEncoder(z).Encode(idx)
		if e := z.Close(); err == nil {
			err = e
		}
		return err
	})
}

func atomicWrite(path string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "index-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	err = write(f)
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	// Keep a previous working copy during replacement (Windows cannot rename over an existing file).
	backup := path + ".previous"
	hadOld := false
	if _, e := os.Stat(path); e == nil {
		if e = os.Remove(backup); e != nil && !os.IsNotExist(e) {
			return e
		}
		if e = os.Rename(path, backup); e != nil {
			return e
		}
		hadOld = true
	}
	if err = os.Rename(tmp, path); err != nil {
		if hadOld {
			_ = os.Rename(backup, path)
		}
		return err
	}
	_ = os.Remove(backup)
	return nil
}
func load(path string) (Index, error) {
	f, e := os.Open(path)
	if e != nil {
		return Index{}, e
	}
	defer f.Close()
	z, e := gzip.NewReader(f)
	if e != nil {
		return Index{}, e
	}
	defer z.Close()
	var idx Index
	e = gob.NewDecoder(z).Decode(&idx)
	if e == nil && idx.Version != 2 {
		e = errors.New("Unsupported index version")
	}
	if e == nil {
		for i := range idx.Entries {
			v := idx.Entries[i]
			prepareEntry(&idx.Entries[i])
			if !safeRel(v.Path) {
				return Index{}, errors.New("Index contains an unsafe or incompatible path; rebuild on this computer")
			}
		}
	}
	return idx, e
}
func indexPath(root string) (string, error) {
	dir := filepath.Join(root, ".folderfinder")
	if info, e := os.Lstat(dir); e == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("The .folderfinder directory must not be a symbolic link")
	}
	return filepath.Join(dir, "index.gz"), nil
}
func (a *App) selectRoot(root string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state.Busy {
		return errors.New("Cancel or finish the scan before switching folders")
	}
	if root == "" {
		return errors.New("Enter a folder path")
	}
	root, e := filepath.Abs(root)
	if e != nil {
		return e
	}
	info, e := os.Stat(root)
	if e != nil {
		return e
	}
	if !info.IsDir() {
		return errors.New("Choose a folder")
	}
	path, e := indexPath(root)
	if e != nil {
		return e
	}
	idx, e := load(path)
	if os.IsNotExist(e) {
		idx, e = load(path + ".previous")
	}
	a.storage = path
	a.state = State{}
	a.index = Index{Root: root}
	if cp, err := loadCheckpoint(checkpointPath(path)); err == nil {
		a.state.Paused = true
		a.state.Mode = cp.Mode
		a.state.Count = len(cp.Entries)
		a.state.Skipped = cp.Skipped
	} else if !os.IsNotExist(err) {
		a.state.Paused = true
		a.state.Error = "Cannot read paused scan. Discard it to start again."
	}
	if pe := a.putFolder(root, nil); pe != nil && a.state.Error == "" {
		a.state.Error = "Could not save recent folders: " + pe.Error()
	}
	if e != nil {
		if os.IsNotExist(e) {
			return nil
		}
		a.state.Error = "Cannot read this folder's saved index: " + e.Error()
		return errors.New(a.state.Error)
	}
	idx.Root = root
	a.index = idx
	return nil
}
func (a *App) snapshot() State {
	a.mu.RLock()
	defer a.mu.RUnlock()
	s := a.state
	s.Root = a.index.Root
	s.Indexed = len(a.index.Entries)
	s.HasIndex = a.index.Version == 2
	s.Folders = append([]SavedFolder{}, a.folders...)
	s.Dates = a.index.Dates
	s.MissingDates = a.index.MissingDates
	if !a.index.Updated.IsZero() {
		s.Updated = a.index.Updated.Format(time.RFC3339)
	}
	return s
}
func chooseFolder() (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", `Add-Type -AssemblyName System.Windows.Forms; $f=New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description='Choose folder to index'; if($f.ShowDialog() -eq 'OK'){[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Write-Output $f.SelectedPath}`)
	case "darwin":
		cmd = exec.Command("osascript", "-e", `POSIX path of (choose folder with prompt "Choose folder to index")`)
	default:
		return "", errors.New("Enter the folder path below")
	}
	b, e := cmd.Output()
	return strings.TrimSpace(string(b)), e
}
func openURL(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
func reveal(path string) error {
	if _, e := os.Stat(path); e != nil {
		return errors.New("This item is no longer available. Connect the drive or rebuild the index")
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", "/select,", path).Start()
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(path)).Start()
	}
}
func main() {
	noBrowser := flag.Bool("no-browser", false, "Do not launch browser")
	flag.Parse()
	a := newApp(prefsPath())
	var e error
	tokenBytes := make([]byte, 24)
	if _, e = rand.Read(tokenBytes); e != nil {
		panic(e)
	}
	token := hex.EncodeToString(tokenBytes)
	prefix := "/" + token + "/"
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	addr := ln.Addr().String()
	mux := http.NewServeMux()
	var server *http.Server
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+addr {
			http.Error(w, "Forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; img-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		route := strings.TrimPrefix(r.URL.Path, prefix)
		if route == "icon.svg" && r.Method == "GET" {
			b, _ := assets.ReadFile("icon.svg")
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write(b)
			return
		}
		if route == "ui.js" && r.Method == http.MethodGet {
			b, _ := assets.ReadFile("ui.js")
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write(b)
			return
		}
		if route == "" && r.Method == http.MethodGet {
			b, _ := assets.ReadFile("ui.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(b)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		fail := func(e error) { w.WriteHeader(400); reply(map[string]string{"error": e.Error()}) }
		if route == "status" && r.Method == "GET" {
			reply(a.snapshot())
			return
		}
		if route == "search" && r.Method == "GET" {
			a.mu.RLock()
			idx := a.index
			a.mu.RUnlock()
			filters, err := parseFilters(r.URL.Query().Get("type"), r.URL.Query().Get("ext"), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
			if err != nil {
				fail(err)
				return
			}
			if (filters.From != 0 || filters.To != 0) && !idx.Dates {
				fail(errors.New("This saved index has no modified dates. Rebuild it manually to enable date filters."))
				return
			}
			rows, total := searchFiltered(idx, r.URL.Query().Get("q"), r.URL.Query().Get("kind"), 300, filters)
			reply(map[string]any{"rows": rows, "total": total})
			return
		}
		if r.Method != "POST" {
			http.Error(w, "Method not allowed", 405)
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			http.Error(w, "JSON required", http.StatusUnsupportedMediaType)
			return
		}
		var body struct {
			Path     string `json:"path"`
			Mode     string `json:"mode"`
			Favorite bool   `json:"favorite"`
		}
		if route == "scan" || route == "reveal" || route == "select" || route == "favorite" {
			if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&body); e != nil {
				fail(e)
				return
			}
		}
		switch route {
		case "choose":
			p, e := chooseFolder()
			if e != nil {
				fail(errors.New("Folder picker closed or unavailable. You can paste a folder path instead."))
				return
			}
			reply(map[string]string{"path": p})
		case "select":
			if e := a.selectRoot(strings.TrimSpace(body.Path)); e != nil {
				fail(e)
				return
			}
			reply(a.snapshot())
		case "scan":
			if e := a.startJob(strings.TrimSpace(body.Path), body.Mode); e != nil {
				fail(e)
				return
			}
			reply(map[string]bool{"ok": true})
		case "favorite":
			if e := a.favorite(body.Path, body.Favorite); e != nil {
				fail(e)
				return
			}
			reply(a.snapshot())
		case "pause":
			if e := a.setPause(); e != nil {
				fail(e)
				return
			}
			reply(a.snapshot())
		case "cancel":
			if e := a.stopScan(); e != nil {
				fail(e)
				return
			}
			reply(a.snapshot())
		case "reveal":
			a.mu.RLock()
			found := false
			for _, v := range a.index.Entries {
				if filepath.Join(a.index.Root, filepath.FromSlash(v.Path)) == body.Path {
					found = true
					break
				}
			}
			a.mu.RUnlock()
			if !found {
				fail(errors.New("Item is not in this index"))
				return
			}
			if e := reveal(body.Path); e != nil {
				fail(e)
				return
			}
			reply(map[string]bool{"ok": true})
		case "quit":
			if a.snapshot().Busy {
				fail(errors.New("Pause the scan and wait for its progress to save before quitting."))
				return
			}
			reply(map[string]bool{"ok": true})
			go func() { time.Sleep(100 * time.Millisecond); _ = server.Close() }()
		default:
			http.NotFound(w, r)
		}
	})
	server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	url := "http://" + addr + prefix
	fmt.Println("Folder Finder:", url, "\nIndex:", a.storage, "\nUse Quit in the app to stop.")
	if !*noBrowser {
		openURL(url)
	}
	_ = server.Serve(ln)
}
