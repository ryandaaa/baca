package app

import (
	"github.com/egoist/mygo"
	"github.com/ryandaaa/baca/internal/reader"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (a *App) choose(folder bool) {
	if a.sync {
		return
	}
	opts := mygo.OpenDialogOptions{Parent: a.win, Title: "Open file", Multiple: !folder, Directory: folder}
	if folder {
		opts.Title = "Open folder"
	} else {
		var ex []string
		for _, x := range reader.Formats {
			ex = append(ex, x, strings.ToUpper(x))
		}
		opts.Filters = []mygo.FileFilter{{Name: "Documents and books", Extensions: ex}, {Name: "All files", Extensions: []string{"*"}}}
	}
	paths, e := mygo.Dialog.Open(opts)
	if e != nil {
		a.message = e.Error()
		a.refresh()
		return
	}
	for _, p := range paths {
		if folder {
			a.addRoot(p)
		} else {
			a.open(p)
		}
	}
}
func (a *App) addRoot(p string) {
	p, e := filepath.Abs(p)
	if e != nil {
		return
	}
	s, e := os.Stat(p)
	if e != nil || !s.IsDir() {
		return
	}
	if !slices.Contains(a.Roots, p) && len(a.Roots) < 24 {
		a.Roots = append(a.Roots, p)
	}
	a.expanded[p] = true
	delete(a.folderCache, p)
	a.Collapsed = false
	a.save()
	a.refresh()
}
func (a *App) children(p string) []explorerEntry {
	if rows, ok := a.folderCache[p]; ok {
		return rows
	}
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	entries, _ := f.ReadDir(2000)
	var rows []explorerEntry
	for _, v := range entries {
		if strings.HasPrefix(v.Name(), ".") || v.Type()&os.ModeSymlink != 0 {
			continue
		}
		if v.IsDir() || reader.ValidFile(v.Name()) {
			rows = append(rows, explorerEntry{Path: filepath.Join(p, v.Name()), Label: v.Name(), Folder: v.IsDir()})
		}
	}
	slices.SortFunc(rows, func(x, y explorerEntry) int {
		if x.Folder != y.Folder {
			if x.Folder {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(x.Label), strings.ToLower(y.Label))
	})
	a.folderCache[p] = rows
	return rows
}
func (a *App) tree() []explorerEntry {
	var out []explorerEntry
	var visit func(explorerEntry, int)
	visit = func(e explorerEntry, depth int) {
		if len(out) >= 2400 || depth > 24 {
			return
		}
		e.Depth = depth
		out = append(out, e)
		if e.Folder && a.expanded[e.Path] {
			for _, ch := range a.children(e.Path) {
				visit(ch, depth+1)
			}
		}
	}
	for _, p := range a.Roots {
		visit(explorerEntry{Path: p, Label: filepath.Base(p), Folder: true}, 0)
	}
	if q := strings.ToLower(strings.TrimSpace(a.explorerQuery)); q != "" {
		out = slices.DeleteFunc(out, func(x explorerEntry) bool { return !strings.Contains(strings.ToLower(x.Label), q) })
	}
	return out
}
