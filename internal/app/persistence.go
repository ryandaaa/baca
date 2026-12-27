package app

import (
	"encoding/json"
	"errors"
	"github.com/ryandaaa/baca/internal/reader"
	"io"
	"os"
	"path/filepath"
	"slices"
)

func newApp(dir string) *App {
	a := &App{dir: dir, active: -1, expanded: map[string]bool{}, folderCache: map[string][]explorerEntry{}, State: State{Sidebar: 264, UIScale: 100, DefaultFont: 19, DefaultMeasure: 640, DefaultLine: 1.7, Annotations: map[string][]reader.Annotation{}}, category: "All"}
	if dir != "" {
		if f, e := os.Open(filepath.Join(dir, "state.json")); e == nil {
			raw, e := io.ReadAll(io.LimitReader(f, 16<<20))
			_ = f.Close()
			if e == nil && len(raw) < 16<<20 {
				var state State
				if json.Unmarshal(raw, &state) == nil {
					a.State = state
				}
			}
		}
	}
	if a.UIScale < 100 || a.UIScale > 150 {
		a.UIScale = 100
	}
	if a.DefaultFont < 13 || a.DefaultFont > 32 {
		a.DefaultFont = 19
	}
	if a.DefaultMeasure < 360 || a.DefaultMeasure > 900 {
		a.DefaultMeasure = 640
	}
	if a.DefaultLine < 1.2 || a.DefaultLine > 2.4 {
		a.DefaultLine = 1.7
	}
	if a.Annotations == nil {
		a.Annotations = map[string][]reader.Annotation{}
	}
	if a.Sidebar < 180 || a.Sidebar > 420 {
		a.Sidebar = 264
	}
	if len(a.Roots) > 24 {
		a.Roots = a.Roots[:24]
	}
	if len(a.Recent) > 100 {
		a.Recent = a.Recent[:100]
	}
	for _, r := range a.Roots {
		a.expanded[r] = true
	}
	return a
}

// State snapshots own the mutable roots and reading-history slices.
// Annotation maps are immutable after publication; edit operations install a
// new map and replacement slice, so the writer can share the large geometry.
func (a *App) stateSnapshot() State {
	state := a.State
	state.Roots = slices.Clone(state.Roots)
	state.Recent = slices.Clone(state.Recent)
	for i := range state.Recent {
		state.Recent[i].Bookmarks = slices.Clone(state.Recent[i].Bookmarks)
	}
	return state
}
func (a *App) save() {
	if a.dir == "" {
		return
	}
	if a.sync {
		if e := writeState(a.dir, a.State); e != nil {
			a.message = e.Error()
		}
		return
	}
	if a.stateWriter == nil {
		win := a.win
		a.stateWriter = newStateWriter(func(s State) error { return writeState(a.dir, s) }, func() {
			// MyGo documents Invalidate as safe from a goroutine and coalesced.
			// No synchronous UI callback can deadlock a final state flush.
			if win != nil {
				win.Invalidate()
			}
		})
	}
	a.stateWriter.submit(a.stateSnapshot())
}
func writeState(dir string, state State) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	data, e := json.Marshal(state)
	if e != nil {
		return e
	}
	if len(data) >= 16<<20 {
		return errors.New("Reading state exceeds storage limit")
	}
	f, e := os.CreateTemp(dir, "state-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(dir, "state.json"))
}
