package app

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestPassageSearchCancelsOldResultsAndCoalesces(t *testing.T) {
	a := performanceSearchApp()
	a.sync = false
	a.palette = true
	var workers, posted []func()
	a.passageSearch.launch = func(f func()) { workers = append(workers, f) }
	a.passageSearch.post = func(f func()) { posted = append(posted, f) }
	a.query = "reader"
	if got := a.results(); len(got) != 0 || !a.passageSearchPending() {
		t.Fatal("large search was synchronous")
	}
	// Let the old worker finish but delay its UI callback.
	workers[0]()
	if len(posted) != 1 {
		t.Fatal("no completion")
	}
	for i := 0; i < 30; i++ {
		a.query = fmt.Sprintf("absent-%d", i)
		if result := a.results(); len(result) != 0 {
			t.Fatal("stale results exposed")
		}
	}
	a.query = "thoughtful reader"
	_ = a.results()
	if len(workers) != 1 {
		t.Fatal("rapid typing started concurrent scans")
	}
	posted[0]()
	if len(workers) != 2 || len(a.results()) != 0 {
		t.Fatal("old result applied or latest scan missing")
	}
	workers[1]()
	posted[1]()
	got := a.results()
	expected := a.computeResults()
	if len(got) != 250 || a.passageSearchPending() {
		t.Fatalf("latest result missing: %d", len(got))
	}
	ids := func(res []Result) []string {
		out := make([]string, len(res))
		for i, r := range res {
			out[i] = r.ID + ":" + r.Title
		}
		return out
	}
	if !reflect.DeepEqual(ids(got), ids(expected)) {
		t.Fatal("async results differ from synchronous order/content")
	}
}
func TestPassageSearchPreservesExplicitSelection(t *testing.T) {
	a := performanceSearchApp()
	a.sync = false
	a.palette = true
	a.category = "All"
	a.query = "open"
	a.tabs[0].passages[0] = newPassage("Open local documents and books.")
	var workers, posted []func()
	a.passageSearch.launch = func(f func()) { workers = append(workers, f) }
	a.passageSearch.post = func(f func()) { posted = append(posted, f) }
	first := a.results()
	if len(first) == 0 || first[0].Command == "" {
		t.Fatal("expected immediate command results")
	}
	chosen := first[0].ID
	a.choice = 0
	a.choiceTouched = true
	workers[0]()
	posted[0]()
	final := a.results()
	if len(final) < 2 || !strings.HasPrefix(final[0].ID, "pass:") || final[a.choice].ID != chosen {
		t.Fatalf("selection changed: %d %v", a.choice, final)
	}
}
func BenchmarkLargeSearchRequest(b *testing.B) {
	a := performanceSearchApp()
	a.sync = false
	a.palette = true
	// Model an already-running scan: new requests replace one pending job.
	a.passageSearch.launch = func(func()) {}
	a.passageSearch.post = func(func()) {}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.query = fmt.Sprintf("absent phrase %d", i)
		_ = a.results()
	}
}
