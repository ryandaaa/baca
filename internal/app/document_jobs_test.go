package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDocumentQueuePriorityAndCancellation(t *testing.T) {
	var workers []func()
	var starts, completed, discarded []string
	q := documentQueue{
		priority: func(j *documentJob) int { return int(j.kind) },
		launch:   func(f func()) { workers = append(workers, f) },
		post:     func(f func()) { f() },
	}
	wanted := map[string]bool{}
	submit := func(name string, pri int) {
		wanted[name] = true
		q.add(&documentJob{kind: documentJobKind(pri), ctx: context.Background(),
			valid:   func() bool { return wanted[name] },
			discard: func() { discarded = append(discarded, name) },
			run: func(ctx context.Context) func() {
				starts = append(starts, name)
				return func() {
					if ctx.Err() != nil {
						completed = append(completed, name+" canceled")
					} else {
						completed = append(completed, name)
					}
				}
			}})
	}
	// While the background index runs, a second background operation waits;
	// an active render can immediately use the reserved slot.
	submit("index", 5)
	submit("cover", 6)
	submit("old render", 1)
	submit("queued old page", 1)
	if len(q.running) != 2 || len(q.pending) != 2 {
		t.Fatal("worker reservation broken")
	}
	wanted["old render"] = false
	wanted["queued old page"] = false
	submit("new page", 1)
	if len(q.running) != 2 || len(q.pending) != 2 || !reflect.DeepEqual(discarded, []string{"queued old page"}) {
		t.Fatalf("stale queue not pruned: %#v", discarded)
	}
	// Finish canceled raster before index to confirm new viewport wins.
	workers[1]()
	if len(q.running) != 2 || len(workers) != 3 {
		t.Fatal("new page did not take slot")
	}
	workers[2]()
	if len(workers) != 3 {
		t.Fatal("background work used reserved slot")
	}
	workers[0]()
	if len(workers) != 4 {
		t.Fatal("cover starved after index")
	}
	workers[3]()
	if len(q.running) != 0 || len(q.pending) != 0 {
		t.Fatal("work leaked")
	}
	if !reflect.DeepEqual(completed, []string{"old render canceled", "new page", "index", "cover"}) {
		t.Fatalf("completed: %v; started: %v", completed, starts)
	}
}

func TestDocumentQueueStop(t *testing.T) {
	var workers []func()
	q := documentQueue{priority: func(*documentJob) int { return 1 }, launch: func(f func()) { workers = append(workers, f) }, post: func(f func()) { f() }}
	canceled, discarded := 0, 0
	for i := 0; i < 24; i++ {
		q.add(&documentJob{ctx: context.Background(), valid: func() bool { return true }, discard: func() { discarded++ }, run: func(ctx context.Context) func() {
			return func() {
				if ctx.Err() != nil {
					canceled++
				}
			}
		}})
	}
	if len(workers) != 2 || len(q.pending) != 22 {
		t.Fatal("global queue exceeded bound")
	}
	q.stop()
	for _, f := range workers {
		f()
	}
	if discarded != 22 || canceled != 2 || len(q.running) != 0 {
		t.Fatalf("discarded=%d canceled=%d", discarded, canceled)
	}
}

// This uses the same real PdfCraft/Poppler work as the UI, with a tiny
// deterministic dispatcher replacing the OS window event loop.
func TestAsyncRapidTabOpenAndJump(t *testing.T) {
	setup(t)
	fonts()
	a := newApp("")
	posts := make(chan func(), 16)
	a.documentJobs.launch = func(f func()) { go f() }
	a.documentJobs.post = func(f func()) { posts <- f }
	a.documentJobs.priority = a.documentPriority
	wait := func(pred func() bool) {
		t.Helper()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for !pred() {
			if len(a.documentJobs.running) > documentWorkers {
				t.Fatal("too many workers")
			}
			select {
			case f := <-posts:
				f()
			case <-timer.C:
				t.Fatalf("async work timed out: running %d pending %d", len(a.documentJobs.running), len(a.documentJobs.pending))
			}
		}
	}
	defer func() {
		a.close()
		wait(func() bool { return len(a.documentJobs.running) == 0 })
	}()
	original := fixture(t, "Books/Field-guides/Reading the Sky.pdf")
	data, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	start := time.Now()
	for i := 0; i < 12; i++ {
		path := filepath.Join(dir, fmt.Sprintf("Document %02d.pdf", i))
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		a.open(path)
		if len(a.documentJobs.running) > documentWorkers {
			t.Fatal("worker count grew with tabs")
		}
	}
	tab := a.current()
	if tab == nil {
		t.Fatal("no active tab")
	}
	wait(func() bool { return tab.book != nil })
	t.Logf("active document opened from 12-tab burst in %s; %d queued", time.Since(start), len(a.documentJobs.pending))
	// Jump/rotate while raster jobs are still in flight. The active page
	// must render instead of waiting for all twelve documents to finish.
	a.page(tab, 6)
	a.page(tab, 2)
	tab.pos.Rotation = 90
	a.page(tab, 4)
	a.render(tab, 4, 110, 90)
	wait(func() bool { return a.bitmap(tab, 4, 110, 90) != nil })
	for _, other := range append([]*Tab(nil), a.tabs...) {
		if other != tab {
			a.closeTab(other)
		}
	}
	wait(func() bool { return len(a.documentJobs.running) == 0 })
	if len(a.documentJobs.pending) != 0 || len(tab.renders) != 0 {
		t.Fatal("stale work remained")
	}
	if tab.pos.Page != 4 || len(tab.renderErrors) != 0 {
		t.Fatalf("wrong final viewport: page=%d errors=%v", tab.pos.Page, tab.renderErrors)
	}
	if len(a.tabs) != 1 || a.current() != tab {
		t.Fatal("wrong active tab")
	}
}

func TestCachedRasterVariantsDoNotRestartEngine(t *testing.T) {
	setup(t)
	a := newApp("")
	a.sync = true
	defer a.close()
	a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
	tab := a.current()
	original := a.bitmap(tab, 1, 110, 0)
	if original == nil {
		t.Fatal("no original bitmap")
	}
	t.Setenv("BACA_PDFCRAFT_CLI", filepath.Join(t.TempDir(), "engine-does-not-exist"))
	if got := a.bitmap(tab, 1, 110, 90); got == nil {
		t.Fatal("rotation called the engine")
	}
	a.InvertMode = "Manual"
	a.Invert = true
	if got := a.bitmap(tab, 1, 110, 90); got == nil {
		t.Fatal("inversion called the engine")
	}
	if len(tab.renderErrors) != 0 {
		t.Fatal("unexpected engine error")
	}
	found := false
	for _, v := range tab.images {
		if v.Key.Page == 1 && v.Key.Rotation == 90 && v.Key.Invert {
			found = true
		}
	}
	if !found {
		t.Fatal("inverted variant missing")
	}
	if got := a.fallbackBitmap(tab, 1, 156, 90); got == nil {
		t.Fatal("zoom fallback missing")
	}
	a.open(fixture(t, "Books/Comics/Sky studies.cbz"))
	comic := a.current()
	lo := a.bitmap(comic, 1, 72, 0)
	hi := a.bitmap(comic, 1, 156, 0)
	if lo == nil || lo != hi {
		t.Fatal("comic zoom redundantly decoded its image")
	}
}

func TestCachedCoverNotRewrittenOnReopen(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	a := newApp(dir)
	a.sync = true
	path := fixture(t, "Books/Field-guides/Reading the Sky.pdf")
	a.open(path)
	key := coverKey(path)
	cached := filepath.Join(dir, "covers", key+".png")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if e := os.Chtimes(cached, old, old); e != nil {
		t.Fatal(e)
	}
	a.close()
	b := newApp(dir)
	b.sync = true
	defer b.close()
	b.open(path)
	st, e := os.Stat(cached)
	if e != nil || !st.ModTime().Equal(old) || b.current().cover == nil {
		t.Fatal("cached cover not reused")
	}
}

func TestDocumentQueuePreemptsDemotedOpenForNewActiveTab(t *testing.T) {
	var workers []func()
	var completed []string
	active := ""
	wanted := map[string]bool{}
	tabNames := map[*Tab]string{}
	q := documentQueue{
		priority: func(j *documentJob) int {
			if tabNames[j.tab] == active {
				return 0
			}
			return 5
		},
		launch: func(f func()) { workers = append(workers, f) },
		post:   func(f func()) { f() },
	}
	submit := func(name string) {
		active = name
		wanted[name] = true
		tab := &Tab{}
		tabNames[tab] = name
		q.add(&documentJob{tab: tab, kind: jobOpen, ctx: context.Background(), valid: func() bool { return wanted[name] }, run: func(ctx context.Context) func() {
			return func() {
				if ctx.Err() != nil {
					completed = append(completed, name+" canceled")
				} else {
					completed = append(completed, name)
				}
			}
		}})
	}
	submit("A")
	submit("B")
	submit("C")
	if len(workers) != 2 || len(q.running) != 2 || !q.running[1].canceling || !q.running[1].retry {
		t.Fatal("both demoted opens occupied the active slot")
	}
	// The newest demoted open yields, the current document goes first, and
	// the canceled open is retried with a fresh context once capacity frees.
	workers[1]()
	if len(workers) != 3 || tabNames[q.running[1].tab] != "C" {
		t.Fatal("newest tab did not receive slot")
	}
	workers[2]()
	if len(workers) != 3 {
		t.Fatal("background retry bypassed reserved capacity")
	}
	workers[0]()
	if len(workers) != 4 || tabNames[q.running[0].tab] != "B" {
		t.Fatal("demoted tab was lost instead of retried")
	}
	workers[3]()
	if !reflect.DeepEqual(completed, []string{"B canceled", "C", "A", "B"}) || len(q.running) != 0 || len(q.pending) != 0 {
		t.Fatalf("completion order %v", completed)
	}
}

func TestDocumentQueueClosedPreemptedOpenDoesNotRetry(t *testing.T) {
	var workers []func()
	active := 0
	wanted := []bool{true, true, true}
	tabs := []*Tab{{ID: 0}, {ID: 1}, {ID: 2}}
	q := documentQueue{priority: func(j *documentJob) int {
		if int(j.tab.ID) == active {
			return 0
		}
		return 5
	}, launch: func(f func()) { workers = append(workers, f) }, post: func(f func()) { f() }}
	for i := range tabs {
		active = i
		q.add(&documentJob{tab: tabs[i], kind: jobOpen, ctx: context.Background(), valid: func() bool { return wanted[i] }, run: func(context.Context) func() { return nil }})
	}
	wanted[1] = false
	workers[1]()
	workers[2]()
	workers[0]()
	if len(workers) != 3 || len(q.running) != 0 || len(q.pending) != 0 {
		t.Fatal("closed preempted document retried")
	}
}
