package app

import (
	"archive/zip"
	"context"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) {
	t.Helper()
	pwd, _ := os.Getwd()
	t.Setenv("BACA_PDFCRAFT_CLI", filepath.Join(pwd, "../../.build/engines/pdfcraft-cli-0.23.2-linux-x86_64/pdfcraft-cli"))
	t.Setenv("BACA_WORDCRAFT_CLI", filepath.Join(pwd, "../../.build/engines/wordcraft/usr/bin/wordcraft-cli"))
}
func shot(t *testing.T, v *ui.Tester, name string) {
	t.Helper()
	if os.Getenv("BACA_SCREENSHOTS") == "" {
		return
	}
	f, e := os.Create(filepath.Join("../../.build/screens", name+".png"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, v.Image()); e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T, sub string) string {
	t.Helper()
	p, e := filepath.Abs(filepath.Join("../../fixtures", sub))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestNativeFormatMatrix(t *testing.T) {
	setup(t)
	fonts()
	cases := []struct{ p, key string }{
		{"Books/Field-guides/Reading the Sky.pdf", "PDF"},
		{"Documents/River crossings.docx", "DOCX"},
		{"Documents/River crossings.doc", "DOC"},
		{"Documents/River crossings.odt", "ODT"},
		{"Documents/Siak.rtf", "RTF"},
		{"Documents/Siak.html", "HTML"},
		{"Documents/Siak.md", "MD"},
		{"Documents/Notes.txt", "TXT"},
		{"Documents/Siak.tex", "TEX"},
		{"Books/Fiction/Last Ferry to Dumai.epub", "EPUB"},
		{"Books/Comics/Sky studies.cbz", "CBZ"},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			a := newApp("")
			a.sync = true
			defer a.close()
			a.open(fixture(t, c.p))
			tab := a.current()
			if tab == nil || tab.book == nil {
				t.Fatalf("failed to open: %#v", tab)
			}
			if tab.pos.Total < 1 {
				t.Fatal("no pages")
			}
			v := ui.NewTester(a.view, 1280, 800)
			v.Advance(50 * time.Millisecond)
			if tab.book.Reflow() {
				if !strings.Contains(tab.book.Chapters[0].Text, "oranges") {
					t.Fatal("missing ebook text")
				}
			} else {
				if _, ok := v.Find("Rendered page 1"); !ok {
					t.Fatal("page not rendered through UI")
				}
				bm := a.bitmap(tab, 1, 110, 0)
				if bm == nil {
					t.Fatal("no bitmap")
				}
				w, h := bm.Size()
				if w < 80 || h < 80 {
					t.Fatal("invalid render")
				}
			}
			if c.key != "CBZ" {
				if len(tab.texts) == 0 || strings.TrimSpace(strings.Join(tab.texts, "")) == "" {
					t.Fatal("No extracted text")
				}
			}
			shot(t, v, c.key)
			if tab.book.Pages > 1 {
				if e := v.Click("Next page"); e != nil {
					t.Fatal(e)
				}
				v.Advance(30 * time.Millisecond)
				if tab.pos.Page != 2 {
					t.Fatalf("next page: %d", tab.pos.Page)
				}
			}
		})
	}
}
func TestPaletteAndTabs(t *testing.T) {
	setup(t)
	fonts()
	a := newApp(t.TempDir())
	a.sync = true
	defer a.close()
	a.addRoot(fixture(t, "Books"))
	a.expanded[fixture(t, "Books/Field-guides")] = true
	a.expanded[fixture(t, "Books/Fiction")] = true
	a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
	pdf := a.current()
	a.page(pdf, 3)
	a.open(fixture(t, "Books/Fiction/Last Ferry to Dumai.epub"))
	epub := a.current()
	a.page(epub, 3)
	a.focus(pdf)
	a.active = -1
	v := ui.NewTester(a.view, 1280, 800)
	shot(t, v, "Home")
	// Palette with native rendering and actual results.
	v.Key(ui.Ctrl, ui.KeyK)
	v.Advance(100 * time.Millisecond)
	if !a.palette {
		t.Fatal("palette not open")
	}
	shot(t, v, "Palette-light")
	if a.previewPage != 3 {
		t.Fatalf("preview started %d", a.previewPage)
	}
	v.Key(ui.Alt, ui.KeyRight)
	v.Advance(80 * time.Millisecond)
	if a.previewPage != 4 || pdf.pos.Page != 3 {
		t.Fatalf("preview changed reader: %d %d", a.previewPage, pdf.pos.Page)
	}
	if e := v.Click("Bookmark preview"); e != nil {
		t.Fatal(e)
	}
	if len(pdf.pos.Bookmarks) != 1 || pdf.pos.Bookmarks[0] != 4 {
		t.Fatal("preview bookmark")
	}
	v.Key(0, ui.KeyEscape)
	v.Advance(40 * time.Millisecond)
	if a.palette || pdf.pos.Page != 3 {
		t.Fatal("escape mutated reading position")
	}
	a.Dark = true
	a.togglePalette("Passages")
	a.query = "oranges"
	v = ui.NewTester(a.view, 1280, 800)
	v.Advance(50 * time.Millisecond)
	if len(a.results()) != 5 {
		t.Fatalf("expected 5 chapter results, got %d", len(a.results()))
	}
	shot(t, v, "Palette-dark-passages")
	v.Key(0, ui.KeyEnter)
	v.Advance(50 * time.Millisecond)
	if a.current() != epub || epub.pos.Page != 1 {
		t.Fatal("search navigation")
	}
	a.closeTab(epub)
	a.focus(pdf)
	a.page(pdf, 5)
	a.closeTab(pdf)
	a.open(pdf.pos.Path)
	if a.current().pos.Page != 5 {
		t.Fatal("resume position")
	}
	if len(a.current().pos.Bookmarks) != 1 {
		t.Fatal("bookmark not retained")
	}
}
func TestArchiveLimits(t *testing.T) {
	files := []string{"../escape.png", "/absolute.png", "dir/../../bad.png", "file\\escape.png"}
	for _, name := range files {
		p := filepath.Join(t.TempDir(), "bad.cbz")
		f, _ := os.Create(p)
		z := zip.NewWriter(f)
		w, _ := z.Create(name)
		w.Write([]byte("bad"))
		z.Close()
		f.Close()
		if b, e := reader.OpenBook(context.Background(), p); e == nil {
			b.Close()
			t.Fatalf("accepted traversal %q", name)
		}
	}
}
func TestNaturalComicOrder(t *testing.T) {
	b, e := reader.OpenBook(context.Background(), fixture(t, "Books/Comics/Sky studies.cbz"))
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	if strings.Join(b.Images, ",") != "1.png,2.png,10.png" {
		t.Fatal(b.Images)
	}
}
func TestCorrupt(t *testing.T) {
	setup(t)
	p := filepath.Join(t.TempDir(), "bad.pdf")
	os.WriteFile(p, []byte("broken"), 0600)
	if b, e := reader.OpenBook(context.Background(), p); e == nil {
		b.Close()
		t.Fatal("accepted corrupt PDF")
	}
}
func TestSanitizeHTML(t *testing.T) {
	p, e := reader.SanitizeHTML([]byte(`<html><body><script>alert(1)</script><img src="https://example.com"><p onclick="evil()">Safe paragraph</p></body></html>`))
	if e != nil || strings.Contains(string(p), "example.com") || strings.Contains(string(p), "script") || !strings.Contains(string(p), "Safe paragraph") {
		t.Fatalf("%s, %v", p, e)
	}
}
func TestLayoutSweep(t *testing.T) {
	setup(t)
	fonts()
	a := newApp("")
	a.sync = true
	defer a.close()
	a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
	a.page(a.current(), 3)
	for _, size := range [][2]int{{720, 520}, {800, 600}, {1024, 768}, {1280, 800}, {1440, 900}, {1920, 1080}} {
		for _, dark := range []bool{false, true} {
			a.Dark = dark
			v := ui.NewTester(a.view, size[0], size[1])
			if _, ok := v.Find("Rendered page 3"); !ok {
				t.Fatalf("missing page %v", size)
			}
			a.togglePalette("All")
			v = ui.NewTester(a.view, size[0], size[1])
			if _, ok := v.Find("Command palette"); !ok {
				t.Fatalf("missing modal %v", size)
			}
			a.palette = false
		}
	}
}

func TestNavigationSoak(t *testing.T) {
	setup(t)
	fonts()
	dir := t.TempDir()
	a := newApp(dir)
	a.sync = true
	p := fixture(t, "Books/Field-guides/Reading the Sky.pdf")
	original, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	a.open(p)
	tab := a.current()
	if tab == nil || tab.book == nil {
		t.Fatal("cannot open")
	}
	for i := 0; i < 40; i++ {
		page := i%tab.book.Pages + 1
		a.page(tab, page)
		if i%10 == 0 {
			tab.pos.Rotation = (tab.pos.Rotation + 90) % 360
		}
		if bm := a.bitmap(tab, page, 110, tab.pos.Rotation); bm == nil {
			bm = a.bitmap(tab, page, 110, tab.pos.Rotation)
			if bm == nil {
				t.Fatal("page missing")
			}
		}
		if len(tab.images) > 4 {
			t.Fatal("page cache exceeded bound")
		}
	}
	a.page(tab, 4)
	a.mark(tab, 4)
	a.close()
	b := newApp(dir)
	b.sync = true
	defer b.close()
	b.open(p)
	if b.current().pos.Page != 4 || len(b.current().pos.Bookmarks) != 1 {
		t.Fatal("lost persistent state")
	}
	after, e := os.ReadFile(p)
	if e != nil || string(original) != string(after) {
		t.Fatal("original changed")
	}
}
func TestOutline(t *testing.T) {
	setup(t)
	b, e := reader.OpenBook(context.Background(), filepath.Join("../../fixtures", "outline.pdf"))
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	if len(b.Outline) != 17 || b.Outline[0].Page != 1 {
		t.Fatalf("outline: %v", b.Outline)
	}
}
func TestCancelledEngine(t *testing.T) {
	setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := reader.Command(ctx, "pdfcraft-cli", "info", fixture(t, "Books/Field-guides/Reading the Sky.pdf")); e == nil {
		t.Fatal("cancel ignored")
	}
}

func TestExplorerEmptyAndWordmark(t *testing.T) {
	setup(t)
	fonts()
	a := newApp("")
	a.sync = true
	defer a.close()
	for _, dark := range []bool{false, true} {
		a.Dark = dark
		v := ui.NewTester(a.view, 1280, 800)
		brand, ok := v.Find("Baca")
		if !ok {
			t.Fatal("wordmark missing")
		}
		home, ok := v.Find("Home")
		if !ok {
			t.Fatal("home tab missing")
		}
		menu, ok := v.Find("Hide Explorer")
		if !ok {
			t.Fatal("Explorer toggle missing")
		}
		center := func(r ui.Rect) float32 { return r.Y + r.H/2 }
		if delta := center(brand) - center(home); delta < -1 || delta > 1 {
			t.Fatalf("wordmark and Home misaligned: %.1f px", delta)
		}
		if delta := center(menu) - center(home); delta < -1 || delta > 1 {
			t.Fatalf("hamburger and Home misaligned: %.1f px", delta)
		}
		if _, ok := v.Find("Open folder in Explorer"); !ok {
			t.Fatal("empty state action missing")
		}
		if _, ok := v.Find("Find in Explorer"); ok {
			t.Fatal("empty Explorer must not show search action")
		}
		name := "Explorer-empty-light"
		if dark {
			name = "Explorer-empty-dark"
		}
		shot(t, v, name)
	}
	a.addRoot(fixture(t, "Books"))
	v := ui.NewTester(a.view, 1280, 800)
	if _, ok := v.Find("Open folder in Explorer"); ok {
		t.Fatal("empty state visible after folder opened")
	}
	if _, ok := v.Find("Find in Explorer"); !ok {
		t.Fatal("search missing")
	}
	a.explorerQuery = "not-found-xz"
	v = ui.NewTester(a.view, 1280, 800)
	if _, ok := v.Find("No matching files"); !ok {
		t.Fatal("missing search empty state")
	}
}
