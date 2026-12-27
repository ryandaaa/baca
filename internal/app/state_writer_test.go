package app

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ryandaaa/baca/internal/reader"
)

func TestStateWriterCoalescesAndFlushes(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var writes []int
	w := newStateWriter(func(s State) error {
		writes = append(writes, s.UIScale)
		if len(writes) == 1 {
			close(entered)
			<-release
		}
		return nil
	}, nil)
	w.submit(State{UIScale: 100})
	<-entered
	for i := 101; i <= 200; i++ {
		w.submit(State{UIScale: i})
	}
	close(release)
	if e := w.close(); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(writes, []int{100, 200}) {
		t.Fatalf("writes were not coalesced in order: %v", writes)
	}
}
func TestStateWriterFinalSnapshotSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	a := newApp(dir)
	path := "/synthetic/example.pdf"
	a.Recent = []Position{{Path: path, Page: 1, Total: 100, Bookmarks: []int{1, 2}}}
	a.Roots = []string{"/synthetic"}
	a.Annotations[path] = []reader.Annotation{{ID: 1, Page: 2, Quote: "local quote", Fingerprint: "x"}}
	for i := 1; i <= 100; i++ {
		a.Recent[0].Page = i
		a.save()
	}
	a.Recent[0].Bookmarks = append(a.Recent[0].Bookmarks, 100)
	a.UIScale = 130
	// Production close must flush without relying on an event-loop callback.
	a.close()
	reopened := newApp(dir)
	if reopened.Recent[0].Page != 100 || reopened.UIScale != 130 || len(reopened.Recent[0].Bookmarks) != 3 || len(reopened.Annotations[path]) != 1 {
		t.Fatalf("final state not saved: %+v", reopened.State)
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 1 || files[0].Name() != "state.json" {
		t.Fatalf("temporary state leaked: %v", files)
	}
}
func TestStateSnapshotCopyOnWriteAnnotations(t *testing.T) {
	a := newApp("")
	path := "/synthetic/book.pdf"
	a.Roots = []string{"a"}
	a.Recent = []Position{{Path: path, Bookmarks: []int{1}}}
	a.Annotations[path] = []reader.Annotation{{ID: 11, Quote: "original"}}
	old := a.stateSnapshot()
	a.Roots[0] = "b"
	a.Recent[0].Bookmarks[0] = 2
	a.removeAnnotation(&Tab{pos: Position{Path: path}}, 11)
	if old.Roots[0] != "a" || old.Recent[0].Bookmarks[0] != 1 || len(old.Annotations[path]) != 1 {
		t.Fatal("pending snapshot mutated")
	}
	if len(a.Annotations[path]) != 0 {
		t.Fatal("annotation not removed")
	}
}
func TestStateWriterFailurePreservesPreviousFile(t *testing.T) {
	dir := t.TempDir()
	if e := writeState(dir, State{UIScale: 100}); e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(filepath.Join(dir, "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	w := newStateWriter(func(s State) error { return errors.New("synthetic write error") }, nil)
	w.submit(State{UIScale: 150})
	if e = w.close(); e == nil {
		t.Fatal("write failure suppressed")
	}
	if e := writeState(dir, State{Recent: []Position{{Title: strings.Repeat("x", 16<<20)}}}); e == nil {
		t.Fatal("oversized state accepted")
	}
	after, e := os.ReadFile(filepath.Join(dir, "state.json"))
	if e != nil || string(before) != string(after) {
		t.Fatal("previous file changed")
	}
}
