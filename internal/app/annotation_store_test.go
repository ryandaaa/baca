package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/ryandaaa/baca/internal/reader"
)

func (a *App) replaceAnnotations(path string, marks []reader.Annotation, enforceLimit bool) error {
	n := 0
	if len(marks) > 0 {
		var e error
		n, e = annotationEntrySize(path, marks)
		if e != nil {
			return e
		}
	}
	return a.installAnnotations(path, marks, n, enforceLimit)
}

func TestAnnotationSizeAccountingMatchesExactJSON(t *testing.T) {
	a := newApp("")
	a.Annotations["nil.pdf"] = nil
	a.Annotations["empty.pdf"] = []reader.Annotation{}
	a.Annotations["old<&>\\\".pdf"] = []reader.Annotation{{ID: 1, Quote: "Old <&> quote"}}
	check := func() {
		t.Helper()
		raw, e := json.Marshal(a.Annotations)
		if e != nil {
			t.Fatal(e)
		}
		n, e := a.annotationMapSize()
		if e != nil || n != len(raw) {
			t.Fatalf("size mismatch got=%d exact=%d: %v", n, len(raw), e)
		}
	}
	check()
	paths := []string{"nil.pdf", "empty.pdf", "old<&>\\\".pdf", "Unicode Ω 书.pdf", "new.pdf"}
	for round := 0; round < 100; round++ {
		p := paths[round%len(paths)]
		marks := []reader.Annotation{
			{ID: int64(round + 3), Page: round + 1, Kind: "highlight", Quote: fmt.Sprintf("Escaped <&> %q Ω", fmt.Sprint(round)), Fingerprint: "test", Width: 612, Height: 792, Boxes: []reader.TextBox{{X0: 1.125, Y0: 2.5, X1: 30.1, Y1: 50.75}}},
		}
		if round%3 == 0 {
			marks = nil
		}
		if e := a.replaceAnnotations(p, marks, true); e != nil {
			t.Fatal(e)
		}
		check()
	}
	for _, p := range paths {
		if e := a.replaceAnnotations(p, nil, false); e != nil {
			t.Fatal(e)
		}
		check()
	}
	if len(a.Annotations) != 0 || a.annotationSizes.total != 2 {
		t.Fatal("empty map accounting")
	}
}

func TestAnnotationStorageRejectsOversizeWithoutMutation(t *testing.T) {
	a := newApp("")
	m := reader.Annotation{ID: 1, Kind: "highlight", Quote: "small"}
	if e := a.replaceAnnotations("small.pdf", []reader.Annotation{m}, true); e != nil {
		t.Fatal(e)
	}
	oldSize, oldEpoch := a.annotationSizes.total, a.annotationEpoch
	large := reader.Annotation{ID: 2, Kind: "highlight", Quote: strings.Repeat("x", annotationStorageLimit)}
	if e := a.replaceAnnotations("large.pdf", []reader.Annotation{large}, true); e == nil {
		t.Fatal("accepted oversized map")
	}
	if len(a.Annotations) != 1 || a.annotationEpoch != oldEpoch || a.annotationSizes.total != oldSize {
		t.Fatal("rejected annotation mutated state")
	}
	if e := a.replaceAnnotations("small.pdf", nil, false); e != nil {
		t.Fatal(e)
	}
	if a.annotationSizes.total != 2 {
		t.Fatal("remove did not reclaim budget")
	}
}

func TestAnnotationIncrementalAppendAndDeleteExactSize(t *testing.T) {
	a := newApp("")
	a.Annotations["nil.pdf"] = nil
	a.Annotations["empty.pdf"] = []reader.Annotation{}
	paths := []string{"nil.pdf", "empty.pdf", "Unicode & Ω.pdf", "other.pdf"}
	check := func() {
		t.Helper()
		raw, e := json.Marshal(a.Annotations)
		if e != nil {
			t.Fatal(e)
		}
		n, e := a.annotationMapSize()
		if e != nil || n != len(raw) {
			t.Fatalf("incremental size mismatch got %d exact %d", n, len(raw))
		}
	}
	for i := 0; i < 120; i++ {
		p := paths[i%len(paths)]
		m := reader.Annotation{ID: int64(i % 9), Quote: fmt.Sprintf("Unicode Ω <&> %d", i), Page: i + 1, Width: 612, Height: 792, Boxes: []reader.TextBox{{X0: 1.5, Y0: 2.5, X1: 4.5, Y1: 5.5}}}
		if e := a.appendAnnotation(p, m); e != nil {
			t.Fatal(e)
		}
		check()
		if i%3 == 0 {
			// Duplicate IDs in a previously loaded state must all be removed.
			if e := a.deleteAnnotation(p, int64(i%9)); e != nil {
				t.Fatal(e)
			}
			check()
		}
	}
	for _, p := range paths {
		for id := int64(0); id < 9; id++ {
			if e := a.deleteAnnotation(p, id); e != nil {
				t.Fatal(e)
			}
			check()
		}
	}
	if len(a.Annotations) != 0 || a.annotationSizes.total != 2 {
		t.Fatal("incremental delete left a map entry")
	}
}
