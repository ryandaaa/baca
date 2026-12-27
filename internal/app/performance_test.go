package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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

func palettePerformanceApp() *App {
	chapters := make([]reader.Chapter, 250)
	pages := make([]string, 250)
	for i := range chapters {
		title := fmt.Sprintf("Chapter %03d", i+1)
		pages[i] = fmt.Sprintf("Synthetic passage %03d with unique content.", i+1)
		chapters[i] = reader.Chapter{Title: title, Blocks: []reader.Block{{Kind: "p", Text: pages[i]}}}
	}
	a := performanceEpubApp(chapters, nil)
	t := a.current()
	t.passages = preparePassages(pages)
	t.passageBytes = passageSize(t.passages)
	t.indexDone = true
	a.togglePalette("Passages")
	a.query = "synthetic passage"
	return a
}

func BenchmarkPalette250Frame(b *testing.B) {
	fonts()
	a := palettePerformanceApp()
	defer a.close()
	v := ui.NewTester(a.view, 1280, 800)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Frame()
	}
}
func annotationPerformanceApp() (*App, *Tab) {
	a := newApp("")
	t := &Tab{book: &reader.Book{Fingerprint: "test"}, pos: Position{Path: "test.pdf"}, words: map[int]*reader.TextLayer{}}
	l := &reader.TextLayer{Width: 600, Height: 800}
	for i := 0; i < 1800; i++ {
		l.Words = append(l.Words, reader.Word{Text: "synthetic", Line: i / 12, Box: reader.TextBox{X0: float32(i%12) * 10, X1: float32(i%12+1) * 10, Y0: float32(i/12) * 5, Y1: float32(i/12+1) * 5}})
	}
	t.words[1] = l
	t.selection = TextSelection{Page: 1, Start: 0, End: 1600, Valid: true}
	for i := 0; i < 500; i++ {
		a.Annotations[t.pos.Path] = append(a.Annotations[t.pos.Path], reader.Annotation{ID: int64(i + 1), Fingerprint: t.book.Fingerprint, Page: i%100 + 1, Quote: "Synthetic", Width: 600, Height: 800, Boxes: []reader.TextBox{{X0: 10, Y0: 20, X1: 40, Y1: 30}}})
	}
	return a, t
}
func BenchmarkAnnotationLookup(b *testing.B) {
	a, t := annotationPerformanceApp()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		count := 0
		for _, m := range a.pageMarks(t, 50) {
			if m.Page == 50 {
				count++
			}
		}
		if count != 5 {
			b.Fatal(count)
		}
	}
}
func BenchmarkTextSelectionRepeated(b *testing.B) {
	_, t := annotationPerformanceApp()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q, boxes, l := t.selected()
		if len(q) == 0 || len(boxes) == 0 || l == nil {
			b.Fatal("empty")
		}
	}
}

func TestPaletteVirtualRowsReachLastResult(t *testing.T) {
	fonts()
	a := palettePerformanceApp()
	defer a.close()
	v := ui.NewTester(a.view, 1280, 800)
	if len(a.results()) != 250 {
		t.Fatal("wrong result count")
	}
	if !v.HasText("Synthetic passage 001 with unique content.") {
		t.Fatal("first result not visible")
	}
	if v.HasText("Chapter 250") {
		t.Fatal("last result constructed offscreen")
	}
	a.choice = 249
	a.paletteReveal = true
	v.Frame()
	v.Frame()
	if a.previewPage != 250 || !v.HasText("Chapter 250") {
		t.Fatalf("keyboard reveal/preview failed, page=%d", a.previewPage)
	}
	a.execute(a.results()[a.choice])
	if a.current().pos.Page != 250 || a.palette {
		t.Fatal("wrong result execution")
	}
	v.Frame()
	if a.resultCache != nil || a.previewTab != nil || a.paletteRows != nil {
		t.Fatal("closed palette retained document references")
	}
}

func TestAnnotationCacheInvalidation(t *testing.T) {
	a, tab := annotationPerformanceApp()
	if len(a.pageMarks(tab, 50)) != 5 || len(a.marks(tab)) != 500 {
		t.Fatal("cache initial state")
	}
	// Removing a mark replaces arrays and invalidates all projections.
	m := a.pageMarks(tab, 50)[0]
	a.removeAnnotation(tab, m.ID)
	if len(a.pageMarks(tab, 50)) != 4 || len(a.marks(tab)) != 499 {
		t.Fatal("stale deletion")
	}
	q, boxes, l := tab.selected()
	q2, boxes2, _ := tab.selected()
	if q != q2 || len(boxes) == 0 || &boxes[0] != &boxes2[0] {
		t.Fatal("selection cache missed unchanged selection")
	}
	tab.selection.End = 1
	q2, _, _ = tab.selected()
	if q2 == q {
		t.Fatal("selection cache stale after drag")
	}
	tab.words[1] = &reader.TextLayer{Width: l.Width, Height: l.Height, Words: []reader.Word{{Text: "replacement"}, {Text: "words"}}}
	q2, _, _ = tab.selected()
	if q2 != "replacement words" {
		t.Fatalf("stale replacement layer: %q", q2)
	}
	tab.selection = TextSelection{}
	if q, _, _ := tab.selected(); q != "" {
		t.Fatalf("stale cleared selection %q", q)
	}
}

func BenchmarkColdExplorer2000(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 2000; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("Document %04d.PDF", i)), nil, 0600); err != nil {
			b.Fatal(err)
		}
	}
	a := newApp("")
	a.sync = true
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		delete(a.folderCache, root)
		if n := len(a.children(root)); n != 2000 {
			b.Fatal(n)
		}
	}
}

func BenchmarkColdExplorerQueue(b *testing.B) {
	a := newApp("")
	a.folderScan.launch = func(func()) {}
	a.folderScan.post = func(func()) {}
	a.folderScan.read = readExplorerFolder
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.folderScan = folderScanner{launch: a.folderScan.launch, post: a.folderScan.post, read: a.folderScan.read}
		a.children("/synthetic")
		a.folderScan.stop()
	}
}

func BenchmarkExplorer20000Frame(b *testing.B) {
	fonts()
	a := newApp("")
	a.sync = true
	root := "/synthetic"
	a.Roots = []string{root}
	a.expanded[root] = true
	for i := 0; i < 20000; i++ {
		name := fmt.Sprintf("Document %05d.pdf", i)
		a.folderCache[root] = append(a.folderCache[root], explorerEntry{Path: root + "/" + name, Label: name, Folded: strings.ToLower(name)})
	}
	v := ui.NewTester(a.view, 1280, 800)
	if len(a.tree()) != 20001 {
		b.Fatal("incomplete tree")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Frame()
	}
}

func TestEmptyPaletteResultsClearOldPreview(t *testing.T) {
	fonts()
	a := palettePerformanceApp()
	defer a.close()
	v := ui.NewTester(a.view, 1280, 800)
	if a.previewTab == nil {
		t.Fatal("missing initial preview")
	}
	a.query = "phrase not found"
	v.Frame()
	if a.previewTab != nil || a.previewPage != 0 || a.previewKey != "" {
		t.Fatal("empty result retained the old preview")
	}
}

func BenchmarkAddRemoveAnnotationLargeLibrary(b *testing.B) {
	a := newApp("")
	a.sync = true
	tab := &Tab{book: &reader.Book{Fingerprint: "active"}, pos: Position{Path: "active.pdf"}, words: map[int]*reader.TextLayer{1: {Width: 600, Height: 800, Words: []reader.Word{{Text: "selected word", Line: 1, Box: reader.TextBox{X0: 10, Y0: 10, X1: 100, Y1: 25}}}}}}
	for i := 0; i < 20; i++ {
		path := fmt.Sprintf("Book %d.pdf", i)
		if i == 0 {
			path = tab.pos.Path
		}
		for j := 0; j < 150; j++ {
			a.Annotations[path] = append(a.Annotations[path], reader.Annotation{ID: int64(j + 1), Page: j + 2, Kind: "highlight", Quote: strings.Repeat("Synthetic annotation text ", 6), Fingerprint: tab.book.Fingerprint, Width: 600, Height: 800, Boxes: []reader.TextBox{{X0: 10, Y0: 20, X1: 100, Y1: 35}, {X0: 10, Y0: 40, X1: 200, Y1: 55}, {X0: 10, Y0: 60, X1: 150, Y1: 75}}})
		}
	}
	// Warm annotation views and accounting before timing repeated edits.
	tab.selection = TextSelection{Page: 1, Start: 0, End: 0, Valid: true}
	a.addAnnotation(tab, "highlight")
	warm := a.Annotations[tab.pos.Path]
	if len(warm) != 151 {
		b.Fatal("warm add failed")
	}
	a.removeAnnotation(tab, warm[len(warm)-1].ID)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tab.selection = TextSelection{Page: 1, Start: 0, End: 0, Valid: true}
		a.addAnnotation(tab, "highlight")
		marks := a.Annotations[tab.pos.Path]
		if len(marks) != 151 {
			b.Fatal("annotation add failed", a.message)
		}
		a.removeAnnotation(tab, marks[len(marks)-1].ID)
	}
}
