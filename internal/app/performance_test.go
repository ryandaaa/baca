package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
)

func performanceSearchApp() *App {
	a := newApp("")
	a.sync = true
	// Approx. eight MiB of text distributed over 8 open books.
	text := strings.Repeat("A thoughtful reader can compare documents.\n\tThe text continues on another page.  ", 50)
	for j := 0; j < 8; j++ {
		pages := make([]string, 256)
		for i := range pages {
			pages[i] = text
		}
		passages := preparePassages(pages)
		a.tabs = append(a.tabs, &Tab{ID: uint64(j + 1), book: &reader.Book{Pages: len(pages)}, pos: Position{Title: fmt.Sprintf("Book %d", j+1)}, passages: passages, passageBytes: passageSize(passages)})
	}
	a.active = 0
	a.category = "Passages"
	a.query = "novel absent phrase"
	return a
}

func BenchmarkPassageSearch8MiB(b *testing.B) {
	a := performanceSearchApp()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(a.computeResults()) != 0 {
			b.Fatal("unexpected match")
		}
	}
}

func BenchmarkExplorerLargeFrame(b *testing.B) {
	fonts()
	a := newApp("")
	a.sync = true
	a.Roots = []string{"/synthetic"}
	a.expanded["/synthetic"] = true
	for i := 0; i < 2000; i++ {
		name := fmt.Sprintf("Document %04d.pdf", i)
		a.folderCache["/synthetic"] = append(a.folderCache["/synthetic"], explorerEntry{Path: "/synthetic/" + name, Label: name})
	}
	v := ui.NewTester(a.view, 1280, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Frame()
	}
}

func TestPassageIndexMatchesUnicodeAndWhitespace(t *testing.T) {
	texts := []string{"First\t   Two\n Words", strings.Repeat("α", 40) + "  İX Kelvin Ω " + strings.Repeat("β", 40)}
	pages := preparePassages(texts)
	if got := pages[0].snippet("two words"); got != "First Two Words" {
		t.Fatalf("whitespace: %q", got)
	}
	got := pages[1].snippet("ix kelvin ω")
	if !strings.Contains(got, "İX Kelvin Ω") {
		t.Fatalf("case-fold offset: %q", got)
	}
	if pages[1].snippet("missing") != "" {
		t.Fatal("unexpected match")
	}
}

func TestExplorerVirtualizedLargeRows(t *testing.T) {
	fonts()
	a := newApp("")
	a.sync = true
	a.Roots = []string{"/synthetic"}
	a.expanded["/synthetic"] = true
	for i := 0; i < 2000; i++ {
		name := fmt.Sprintf("Document %04d.pdf", i)
		a.folderCache["/synthetic"] = append(a.folderCache["/synthetic"], explorerEntry{Path: "/synthetic/" + name, Label: name})
	}
	v := ui.NewTester(a.view, 1280, 800)
	if !v.HasText("Document 0000.pdf") {
		t.Fatal("first row missing")
	}
	if v.HasText("Document 1999.pdf") {
		t.Fatal("offscreen row allocated")
	}
	a.explorerList.ScrollToEnd()
	v.Frame()
	if !v.HasText("Document 1999.pdf") {
		t.Fatal("last row not reachable")
	}
	a.explorerQuery = "Document 1234"
	v.Frame()
	if !v.HasText("Document 1234.pdf") {
		t.Fatal("filtered result missing")
	}
	if v.HasText("Document 1999.pdf") {
		t.Fatal("stale filter result")
	}
	a.explorerQuery = ""
	v.Frame()
	if len(a.tree()) != 2001 {
		t.Fatal("filter damaged cached tree")
	}
}

func performanceEpubApp(chapters []reader.Chapter, outline []reader.OutlineItem) *App {
	a := newApp("")
	a.sync = true
	ctx, cancel := context.WithCancel(context.Background())
	t := &Tab{ID: 1, ctx: ctx, cancel: cancel, book: &reader.Book{Format: "epub", Pages: len(chapters), Chapters: chapters, Outline: outline}, pos: Position{Title: "Synthetic ebook", Format: "EPUB", Page: 1, Font: 19, Measure: 640, Line: 1.7, Zoom: 100}, outline: len(outline) > 0, outlineMode: "Contents", imageCache: map[string]*ui.Bitmap{}, chapterJump: true}
	a.tabs = []*Tab{t}
	a.active = 0
	return a
}

func BenchmarkLongEpubChapterFrame(b *testing.B) {
	fonts()
	ch := reader.Chapter{Title: "A long synthetic chapter"}
	for i := 0; i < 1000; i++ {
		ch.Blocks = append(ch.Blocks, reader.Block{Kind: "p", Text: fmt.Sprintf("Paragraph %d: a synthetic passage that has several words to fill the reading measure. It is not copied from a published document.", i)})
	}
	a := performanceEpubApp([]reader.Chapter{ch}, nil)
	defer a.close()
	v := ui.NewTester(a.view, 1280, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Frame()
	}
}

func BenchmarkLargeOutlineFrame(b *testing.B) {
	fonts()
	chapters := make([]reader.Chapter, 1000)
	outline := make([]reader.OutlineItem, 1000)
	for i := range chapters {
		title := fmt.Sprintf("Chapter %d", i+1)
		chapters[i] = reader.Chapter{Title: title, Blocks: []reader.Block{{Kind: "p", Text: "Synthetic passage."}}}
		outline[i] = reader.OutlineItem{Title: title, Page: i + 1, Depth: i % 3}
	}
	a := performanceEpubApp(chapters, outline)
	defer a.close()
	v := ui.NewTester(a.view, 1280, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Frame()
	}
}

// A heavily annotated local library: repeated page navigation should not
// serialize and fsync all saved annotations on the UI thread.
func BenchmarkSaveAnnotatedLibrary(b *testing.B) {
	a := newApp(b.TempDir())
	for i := 0; i < 100; i++ {
		path := fmt.Sprintf("/synthetic/document-%d.pdf", i)
		a.Recent = append(a.Recent, Position{Path: path, Title: fmt.Sprintf("Document %d", i), Page: 1, Total: 400, Bookmarks: []int{1, 2, 3, 4}})
		for j := 0; j < 30; j++ {
			a.Annotations[path] = append(a.Annotations[path], reader.Annotation{ID: int64(i*30 + j), Page: j + 1, Kind: "highlight", Quote: strings.Repeat("Synthetic annotated passage. ", 12), Fingerprint: "fake", Width: 612, Height: 792, Boxes: []reader.TextBox{{X0: 40, Y0: 50, X1: 200, Y1: 80}, {X0: 40, Y0: 90, X1: 300, Y1: 110}}})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.Recent[0].Page = i%400 + 1
		a.save()
	}
	b.StopTimer()
	a.close()
}
