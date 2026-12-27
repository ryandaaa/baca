package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ryandaaa/baca/internal/reader"
)

const (
	maxFolderRows        = 20000
	maxFolderScanEntries = 100000
	maxExplorerRows      = 50000
	maxPendingFolders    = 128
)

func pathWithin(parent, candidate string) bool {
	rel, e := filepath.Rel(parent, candidate)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// Read a bounded number of entries in batches. Case-fold once rather than
// allocating inside each sort comparison. A slow external filesystem must
// never perform this operation on the UI thread.
func readExplorerFolder(ctx context.Context, path string) []explorerEntry {
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	var rows []explorerEntry
	count := 0
	for count < maxFolderScanEntries && len(rows) < maxFolderRows {
		if ctx.Err() != nil {
			return nil
		}
		entries, err := f.ReadDir(min(1024, maxFolderScanEntries-count))
		count += len(entries)
		for _, v := range entries {
			name := v.Name()
			if strings.HasPrefix(name, ".") || v.Type()&os.ModeSymlink != 0 {
				continue
			}
			if v.IsDir() || reader.ValidFile(name) {
				rows = append(rows, explorerEntry{Path: filepath.Join(path, name), Label: name, Folded: strings.ToLower(name), Folder: v.IsDir()})
				if len(rows) == maxFolderRows {
					break
				}
			}
		}
		if err != nil || len(entries) == 0 {
			break
		}
	}
	if ctx.Err() != nil {
		return nil
	}
	slices.SortFunc(rows, func(x, y explorerEntry) int {
		if x.Folder != y.Folder {
			if x.Folder {
				return -1
			}
			return 1
		}
		if order := strings.Compare(x.Folded, y.Folded); order != 0 {
			return order
		}
		return strings.Compare(x.Label, y.Label)
	})
	return rows
}

type folderRequest struct {
	path   string
	cancel context.CancelFunc
}

// A single folder scan can be running across the Explorer. Directory
// syscalls themselves may not be interruptible; a slow disk cannot cause
// an unlimited number of blocked goroutines. Refresh/collapse invalidates
// stale results rather than publishing them after the folder disappeared.
type folderScanner struct {
	launch, post func(func())
	read         func(context.Context, string) []explorerEntry
	wanted       map[string]*folderRequest
	pending      []*folderRequest
	running      *folderRequest
	stopped      bool
}

func (q *folderScanner) hasPending() bool { return len(q.wanted) > 0 }

func (q *folderScanner) request(a *App, path string) {
	if q.stopped || q.wanted[path] != nil || len(q.pending) >= maxPendingFolders {
		return
	}
	if q.wanted == nil {
		q.wanted = map[string]*folderRequest{}
	}
	r := &folderRequest{path: path}
	q.wanted[path] = r
	q.pending = append(q.pending, r)
	q.pump(a)
}
func (q *folderScanner) pump(a *App) {
	if q.stopped || q.running != nil || len(q.pending) == 0 {
		return
	}
	if q.launch == nil {
		q.launch = func(f func()) { go f() }
		q.post = a.dispatch
		q.read = readExplorerFolder
	}
	r := q.pending[0]
	q.pending[0] = nil
	q.pending = q.pending[1:]
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	q.running = r
	q.launch(func() {
		rows := q.read(ctx, r.path)
		q.post(func() {
			q.running = nil
			if !q.stopped && q.wanted[r.path] == r {
				delete(q.wanted, r.path)
				a.folderCache[r.path] = rows
				a.treeValid = false
				a.refresh()
			}
			cancel()
			q.pump(a)
		})
	})
}
func (q *folderScanner) discardUnless(keep func(string) bool) {
	for path, r := range q.wanted {
		if !keep(path) {
			delete(q.wanted, path)
			if r.cancel != nil {
				r.cancel()
			}
		}
	}
	q.pending = slices.DeleteFunc(q.pending, func(r *folderRequest) bool { return q.wanted[r.path] != r })
}
func (q *folderScanner) stop() {
	q.stopped = true
	q.discardUnless(func(string) bool { return false })
}
