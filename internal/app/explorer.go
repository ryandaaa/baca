package app

import (
	"context"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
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
	a.refreshExplorerFolder(p)
	a.Collapsed = false
	a.save()
	a.refresh()
}
func (a *App) children(p string) []explorerEntry {
	if rows, ok := a.folderCache[p]; ok {
		return rows
	}
	if a.sync {
		rows := readExplorerFolder(context.Background(), p)
		a.folderCache[p] = rows
		return rows
	}
	a.folderScan.request(a, p)
	return nil
}

func (a *App) setExpanded(path string, expanded bool) {
	a.expanded[path] = expanded
	if !expanded {
		// Dropping hidden descendant caches prevents repeatedly visiting
		// large disjoint folders from retaining all their listings.
		a.refreshExplorerFolder(path)
	} else {
		a.refreshExplorerFolder(path)
	}
}
func (a *App) tree() []explorerEntry {
	q := strings.ToLower(strings.TrimSpace(a.explorerQuery))
	if a.treeValid {
		if q == "" {
			return a.treeRows
		}
		if q == a.treeFilter {
			return a.filteredTree
		}
	} else {
		clear(a.treeRows)
		a.treeRows = a.treeRows[:0]
		a.treeFilter = ""
		clear(a.filteredTree)
		a.filteredTree = nil
	}
	if !a.treeValid {
		out := a.treeRows
		visited := map[string]bool{}
		var visit func(explorerEntry, int)
		visit = func(e explorerEntry, depth int) {
			if len(out) >= maxExplorerRows || depth > 24 {
				return
			}
			e.Depth = depth
			if e.Folded == "" {
				e.Folded = strings.ToLower(e.Label)
			}
			e.Key = e.Root + "\x00" + e.Path
			out = append(out, e)
			if e.Folder && a.expanded[e.Path] {
				visited[e.Path] = true
				for _, ch := range a.children(e.Path) {
					if len(out) >= maxExplorerRows {
						break
					}
					ch.Root = e.Root
					visit(ch, depth+1)
				}
			}
		}
		for _, p := range a.Roots {
			visit(explorerEntry{Path: p, Label: filepath.Base(p), Root: p, Folder: true}, 0)
		}
		a.treeRows = out
		a.treeValid = true
		// Only folders whose rows contribute to the current tree retain cached
		// listings or queued requests. This bounds memory in large libraries.
		for path := range a.folderCache {
			if !visited[path] {
				delete(a.folderCache, path)
			}
		}
		a.folderScan.discardUnless(func(path string) bool { return visited[path] })

	}
	if q == "" {
		return a.treeRows
	}
	a.treeFilter = q
	clear(a.filteredTree)
	a.filteredTree = a.filteredTree[:0]
	for _, r := range a.treeRows {
		if strings.Contains(r.Folded, q) {
			a.filteredTree = append(a.filteredTree, r)
		}
	}
	return a.filteredTree
}

// refreshExplorerFolder clears cached directory entries only beneath this
// folder. Files, history and any open tabs are left untouched.
func (a *App) refreshExplorerFolder(path string) {
	a.treeValid = false
	a.folderScan.discardUnless(func(candidate string) bool { return !pathWithin(path, candidate) })
	for cached := range a.folderCache {
		if pathWithin(path, cached) {
			delete(a.folderCache, cached)
		}
	}
	a.refresh()
}

func (a *App) removeExplorerRoot(path string) {
	a.Roots = slices.DeleteFunc(a.Roots, func(root string) bool { return root == path })
	a.refreshExplorerFolder(path)
	a.save()
}

func (s Screen) explorerMenu(row ui.Element, entry explorerEntry) {
	a, c := s.a, s.c
	row.PopoverMenu(func(m *ui.Menu) {
		action := func(label string, run func()) {
			if m.Item(label).Chosen() {
				run()
				c.Invalidate()
				a.refresh()
			}
		}
		if entry.Folder {
			expand := "Expand folder"
			if a.expanded[entry.Path] {
				expand = "Collapse folder"
			}
			action(expand, func() { a.setExpanded(entry.Path, !a.expanded[entry.Path]) })
			action("Refresh folder", func() { a.refreshExplorerFolder(entry.Path) })
			action("Open in file manager", func() {
				if !a.sync {
					if err := mygo.Shell.OpenPath(entry.Path); err != nil {
						a.message = err.Error()
					}
				}
			})
		} else {
			action("Open document", func() { a.open(entry.Path) })
			if t := a.find(entry.Path); t != nil {
				action("Close tab", func() { a.closeTab(t) })
			}
			action("Show in file manager", func() {
				if !a.sync {
					mygo.Shell.ShowItemInFolder(entry.Path)
				}
			})
		}
		m.Separator()
		action("Copy path", func() { c.WriteClipboard(entry.Path) })
		action("Copy name", func() { c.WriteClipboard(entry.Label) })
		if entry.Folder {
			m.Separator()
			if slices.Contains(a.Roots, entry.Path) {
				action("Remove from Explorer", func() { a.removeExplorerRoot(entry.Path) })
			} else {
				action("Add to Explorer", func() { a.addRoot(entry.Path) })
			}
		}
	}, ui.PopoverMenuOptions{
		Panel: func(p ui.Element) {
			p.Background(s.paper).Radius(12).Border(1, s.line).Padding(5).Font("Onest").FontSize(13).TextColor(s.ink).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .16))
		},
		Item: func(item ui.Element) {
			item.Radius(8).Height(35).Font("Onest").FontSize(13).TextAlign(ui.Start)
		},
	})
}
