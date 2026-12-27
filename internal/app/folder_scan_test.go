package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestExplorerLargeActualDirectory(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 6000; i++ {
		if e := os.WriteFile(filepath.Join(root, fmt.Sprintf("File %05d.pdf", i)), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	for _, name := range []string{"b Folder", "A Folder"} {
		if e := os.Mkdir(filepath.Join(root, name), 0700); e != nil {
			t.Fatal(e)
		}
	}
	for _, name := range []string{".hidden.pdf", "unsupported.exe"} {
		if e := os.WriteFile(filepath.Join(root, name), nil, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Symlink(filepath.Join(root, "File 00000.pdf"), filepath.Join(root, "alias.pdf")); e != nil {
		t.Fatal(e)
	}
	rows := readExplorerFolder(context.Background(), root)
	if len(rows) != 6002 || !rows[0].Folder || rows[0].Label != "A Folder" || rows[len(rows)-1].Label != "File 05999.pdf" {
		t.Fatalf("large directory incomplete or unsorted, n=%d", len(rows))
	}
	a := newApp("")
	a.sync = true
	a.Roots = []string{root}
	a.expanded[root] = true
	a.folderCache[root] = rows
	if len(a.tree()) != 6003 {
		t.Fatal("old tree cap still hides documents")
	}
	a.explorerQuery = "File 05999"
	if got := a.tree(); len(got) != 1 || got[0].Label != "File 05999.pdf" {
		t.Fatalf("large library search failed: %v", got)
	}
}

func TestExplorerAsyncScanRefreshAndCollapse(t *testing.T) {
	a := newApp("")
	root := t.TempDir()
	a.Roots = []string{root}
	a.expanded[root] = true
	var tasks []func()
	var posts []func()
	var reads int
	a.folderScan.launch = func(f func()) { tasks = append(tasks, f) }
	a.folderScan.post = func(f func()) { posts = append(posts, f) }
	a.folderScan.read = func(ctx context.Context, path string) []explorerEntry {
		reads++
		return []explorerEntry{{Path: filepath.Join(path, fmt.Sprintf("scan%d.pdf", reads)), Label: fmt.Sprintf("scan%d.pdf", reads)}}
	}
	// Opening the explorer schedules one scan immediately, but never invokes
	// its read operation on the UI caller.
	if got := a.tree(); len(got) != 1 || reads != 0 || len(tasks) != 1 {
		t.Fatal("UI performed or duplicated directory scan")
	}
	a.treeValid = false
	a.tree()
	if len(tasks) != 1 {
		t.Fatal("duplicate directory scan")
	}
	a.refreshExplorerFolder(root)
	a.tree()
	if len(tasks) != 1 || len(a.folderScan.pending) != 1 {
		t.Fatal("refresh bypassed bounded worker")
	}
	tasks[0]()
	posts[0]()
	if _, ok := a.folderCache[root]; ok {
		t.Fatal("stale result published after refresh")
	}
	if len(tasks) != 2 {
		t.Fatal("refreshed scan not launched")
	}
	tasks[1]()
	posts[1]()
	if got := a.tree(); len(got) != 2 || got[1].Label != "scan2.pdf" {
		t.Fatalf("refresh lost fresh result: %v", got)
	}
	a.refreshExplorerFolder(root)
	a.tree()
	if len(tasks) != 3 {
		t.Fatal("refresh not launched")
	}
	a.setExpanded(root, false)
	tasks[2]()
	posts[2]()
	if _, ok := a.folderCache[root]; ok || a.folderScan.hasPending() {
		t.Fatal("collapsed scan retained result")
	}
	a.setExpanded(root, true)
	a.tree()
	tasks[3]()
	posts[3]()
	if got := a.tree(); len(got) != 2 || got[1].Label != "scan4.pdf" {
		t.Fatal("re-expanded folder missing")
	}
	a.removeExplorerRoot(root)
	a.tree()
	if len(a.folderCache) != 0 || a.folderScan.hasPending() {
		t.Fatal("removed root retained folder cache")
	}
}

func TestExplorerScannerQueueLimit(t *testing.T) {
	a := newApp("")
	tasks := 0
	a.folderScan.launch = func(func()) { tasks++ }
	a.folderScan.post = func(func()) {}
	a.folderScan.read = readExplorerFolder
	for i := 0; i < 2000; i++ {
		a.folderScan.request(a, fmt.Sprint(i))
	}
	if tasks != 1 || len(a.folderScan.pending) != maxPendingFolders || len(a.folderScan.wanted) != maxPendingFolders+1 {
		t.Fatal("unbounded folder scans")
	}
	a.folderScan.stop()
	if len(a.folderScan.pending) != 0 || a.folderScan.hasPending() {
		t.Fatal("scan queue retained after shutdown")
	}
}
