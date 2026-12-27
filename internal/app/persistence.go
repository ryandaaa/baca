package app

import (
	"encoding/json"
	"github.com/ryandaaa/baca/internal/reader"
	"os"
	"path/filepath"
)

func newApp(dir string) *App {
	a := &App{dir: dir, active: -1, expanded: map[string]bool{}, folderCache: map[string][]explorerEntry{}, State: State{Sidebar: 264, UIScale: 100, DefaultFont: 19, DefaultMeasure: 640, DefaultLine: 1.7, Annotations: map[string][]reader.Annotation{}}, category: "All"}
	if dir != "" {
		raw, e := os.ReadFile(filepath.Join(dir, "state.json"))
		if e == nil && len(raw) < 16<<20 {
			var state State
			if json.Unmarshal(raw, &state) == nil {
				a.State = state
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
func (a *App) save() {
	if a.dir == "" {
		return
	}
	if e := os.MkdirAll(a.dir, 0700); e != nil {
		a.message = e.Error()
		return
	}
	data, e := json.Marshal(a.State)
	if e != nil {
		return
	}
	f, e := os.CreateTemp(a.dir, "state-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return
	}
	f.Sync()
	f.Close()
	if e = os.Rename(f.Name(), filepath.Join(a.dir, "state.json")); e != nil {
		a.message = e.Error()
	}
}
