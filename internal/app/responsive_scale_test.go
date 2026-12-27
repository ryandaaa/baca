package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
)

func TestScaleAnnotationMatrix(t *testing.T) {
	setup(t)
	fonts()
	cases := []struct {
		name  string
		w, h  int
		dpi   float32
		scale int
		dark  bool
	}{
		{"1280-normal", 1280, 800, 1, 100, false},
		{"1280-125", 1280, 800, 1.25, 125, true},
		{"1440-150", 1440, 900, 1.5, 150, true},
		{"1920-hidpi", 1920, 1080, 2, 150, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			a := newApp(dir)
			a.sync = true
			a.UIScale = c.scale
			a.Dark = c.dark
			a.InvertMode = ""
			path := fixture(t, "Books/Field-guides/Reading the Sky.pdf")
			a.open(path)
			tab := a.current()
			v := ui.NewTester(a.view, c.w, c.h)
			v.SetScale(c.dpi)
			v.Advance(100 * time.Millisecond)
			if a.pageInverted() != c.dark || tab.pos.Paged {
				t.Fatal("theme/continuous default")
			}
			if v.Image().Bounds().Dx() != int(float32(c.w)*c.dpi) {
				t.Fatalf("wrong rendered DPI: %v", v.Image().Bounds())
			}
			// Use actual pointer coordinates and rotated geometry, then copy
			// and highlight the exact first two words.
			tab.pos.Rotation = 90
			tab.fitPage = true
			tab.jump = true
			v.Frame()
			v.Advance(80 * time.Millisecond)
			l := tab.words[1]
			if l == nil || len(l.Words) < 2 {
				t.Fatal("missing PDF layer")
			}
			box, ok := v.Find("Rendered page 1")
			if !ok {
				t.Fatal("page absent")
			}
			mid := func(w reader.Word) (float32, float32) {
				b := reader.NormalizedBox(w.Box, l.Width, l.Height, tab.pos.Rotation)
				return box.X + (b.X0+b.X1)*box.W/2, box.Y + (b.Y0+b.Y1)*box.H/2
			}
			x, y := mid(l.Words[0])
			x2, y2 := mid(l.Words[1])
			if x < 0 || y < 0 || x2 < 0 || y2 < 0 || x > float32(c.w) || x2 > float32(c.w) || y > float32(c.h) || y2 > float32(c.h) {
				t.Fatalf("word hit targets outside viewport: %f,%f %f,%f", x, y, x2, y2)
			}
			v.Press(x, y)
			v.Move(x2, y2)
			v.Release(x2, y2)
			v.Advance(50 * time.Millisecond)
			q, _, _ := tab.selected()
			if !strings.Contains(q, l.Words[0].Text) || !strings.Contains(q, l.Words[1].Text) {
				t.Fatalf("rotated selection wrong: %q", q)
			}
			v.Key(ui.Ctrl, ui.KeyC)
			if v.Clipboard() != q {
				t.Fatal("copy mismatch")
			}
			if e := v.Click("Highlight selected text"); e != nil {
				t.Fatal(e)
			}
			if len(a.marks(tab)) != 1 {
				t.Fatal("highlight click failed")
			}
			v.Press(x, y)
			v.Move(x2, y2)
			v.Release(x2, y2)
			v.Key(ui.Ctrl, ui.KeyB)
			if len(a.marks(tab)) != 2 {
				t.Fatal("bookmark shortcut failed")
			}
			shot(t, v, "QA-scale-"+c.name)
			// Rotate back and exercise continuous scroll and smooth pinch.
			tab.pos.Rotation = 0
			tab.fitPage = false
			a.page(tab, 1)
			v.Frame()
			scrollAtX := float32(c.w) * .7
			scrollAtY := float32(c.h) * .5
			v.Scroll(scrollAtX, scrollAtY, 0, (tab.pageStep+80)*float32(c.scale)/100)
			v.Advance(80 * time.Millisecond)
			if tab.pos.Page < 2 {
				t.Fatalf("continuous scroll did not advance page: %d", tab.pos.Page)
			}
			old := tab.pos.Zoom
			v.Pinch(scrollAtX, scrollAtY, 1.12)
			v.Advance(80 * time.Millisecond)
			if tab.pos.Zoom <= old {
				t.Fatal("pinch did not zoom")
			}
			if e := v.Click("Reading mode"); e != nil {
				t.Fatal(e)
			}
			if !tab.pos.Paged {
				t.Fatal("reading mode not reachable")
			}
			if e := v.Click("Reading mode"); e != nil {
				t.Fatal(e)
			}
			if tab.pos.Paged {
				t.Fatal("continuous mode not restored")
			}
			if e := reader.WriteAnnotatedPDF(context.Background(), tab.book, a.marks(tab), filepath.Join(t.TempDir(), "annotated.pdf")); e != nil {
				t.Fatal(e)
			}
			a.close()
			a2 := newApp(dir)
			a2.sync = true
			a2.open(path)
			defer a2.close()
			if a2.UIScale != c.scale || a2.Dark != c.dark || len(a2.marks(a2.current())) != 2 {
				t.Fatal("scale, dark theme or marks did not persist")
			}
			t.Logf("DIP %dx%d, device %.2fx, UI %d%%, rotated drag/copy/highlight/bookmark, continuous scroll, pinch, reading-toggle/export/reopen passed", c.w, c.h, c.dpi, c.scale)
		})
	}
}

func TestMinimumWidthReaderToolbar(t *testing.T) {
	setup(t)
	fonts()
	for _, scale := range []int{100, 125, 150} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			a := newApp("")
			a.sync = true
			a.UIScale = scale
			a.Dark = true
			defer a.close()
			a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
			tab := a.current()
			v := ui.NewTester(a.view, 720, 520)
			v.SetScale(1.25)
			click := func(label string) {
				t.Helper()
				if e := v.Click(label); e != nil {
					t.Fatal(e)
				}
				v.Advance(30 * time.Millisecond)
			}
			shot(t, v, fmt.Sprintf("QA-min-%d", scale))
			labels := []string{"Outline", "Previous page", "Page number", "Next page", "Zoom out", "100%", "Zoom in", "Reading mode", "Rotate clockwise", "Search inside books", "Invert page", "Bookmark selected text", "Highlight selected text", "Settings"}
			for _, label := range labels {
				r, ok := v.Find(label)
				minW := float32(28) * float32(scale) / 100
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 720.1 || r.Y+r.H > 520.1 || r.W < minW || r.H < minW {
					t.Errorf("control clipped at minimum window: %s %+v", label, r)
				}
			}
			click("Outline")
			if !tab.outline {
				t.Fatal("outline not reachable")
			}
			click("Outline")
			click("Next page")
			if tab.pos.Page != 2 {
				t.Fatal("next page not reachable")
			}
			click("Previous page")
			if tab.pos.Page != 1 {
				t.Fatal("previous page not reachable")
			}
			click("Zoom in")
			if tab.pos.Zoom != 110 {
				t.Fatal("zoom in not reachable")
			}
			click("Zoom out")
			if tab.pos.Zoom != 100 {
				t.Fatal("zoom out not reachable")
			}
			click("Reading mode")
			if !tab.pos.Paged {
				t.Fatal("reading toggle not reachable")
			}
			click("Reading mode")
			if tab.pos.Paged {
				t.Fatal("continuous mode not reachable")
			}
			click("Rotate clockwise")
			if tab.pos.Rotation != 90 {
				t.Fatal("rotate not reachable")
			}
			for i := 0; i < 3; i++ {
				click("Rotate clockwise")
			}
			click("Invert page")
			if a.pageInverted() {
				t.Fatal("invert toggle not reachable")
			}
			click("Invert page")
			if !a.pageInverted() {
				t.Fatal("dark invert not restored")
			}
			click("Search inside books")
			if !a.palette {
				t.Fatal("search palette not reachable")
			}
			v.Type("Cloud")
			v.Advance(50 * time.Millisecond)
			if a.query == "" || len(a.results()) == 0 {
				t.Fatal("search input/results not reachable")
			}
			click("Close command palette")
			if a.palette {
				t.Fatal("palette close not reachable")
			}
			// Fit the complete page in this deliberately tiny reading area,
			// then perform actual pointer selection before clicking both marks.
			tab.pos.Paged = true
			tab.fitPage = true
			a.page(tab, 1)
			v.Frame()
			l := tab.words[1]
			box, ok := v.Find("Rendered page 1")
			if l == nil || len(l.Words) < 2 || !ok {
				t.Fatal("page/words absent")
			}
			if box.Y+box.H > 520.1 {
				t.Fatalf("fit page clipped by compact toolbar: %+v", box)
			}
			mid := func(w reader.Word) (float32, float32) {
				b := reader.NormalizedBox(w.Box, l.Width, l.Height, tab.pos.Rotation)
				return box.X + (b.X0+b.X1)*box.W/2, box.Y + (b.Y0+b.Y1)*box.H/2
			}
			selectWords := func() {
				x, y := mid(l.Words[0])
				x2, y2 := mid(l.Words[1])
				v.Press(x, y)
				v.Move(x2, y2)
				v.Release(x2, y2)
				v.Advance(30 * time.Millisecond)
			}
			selectWords()
			click("Highlight selected text")
			if len(a.marks(tab)) != 1 {
				t.Fatal("minimum-window highlight click failed")
			}
			selectWords()
			click("Bookmark selected text")
			if len(a.marks(tab)) != 2 {
				t.Fatal("minimum-window bookmark click failed")
			}
			click("Settings")
			if !a.settings {
				t.Fatal("settings inaccessible")
			}
			shot(t, v, fmt.Sprintf("QA-min-settings-%d", scale))
			click("Close settings")
			if a.settings {
				t.Fatal("settings close inaccessible")
			}
			v.SetSize(1440, 900)
			pageBox, ok := v.Find("Page number")
			modeBox, ok2 := v.Find("Reading mode")
			if !ok || !ok2 || modeBox.Y > pageBox.Y+pageBox.H {
				t.Fatal("normal-width toolbar did not restore single row")
			}
			v.SetSize(720, 520)
			pageBox, ok = v.Find("Page number")
			modeBox, ok2 = v.Find("Reading mode")
			if !ok || !ok2 || modeBox.Y < pageBox.Y+pageBox.H {
				t.Fatal("minimum-width toolbar failed to reflow")
			}
		})
	}
}

func TestMinimumWidthEpubAndComicToolbar(t *testing.T) {
	setup(t)
	fonts()
	for _, path := range []string{"Books/Fiction/Last Ferry to Dumai.epub", "Books/Comics/Sky studies.cbz"} {
		t.Run(filepath.Ext(path), func(t *testing.T) {
			a := newApp("")
			a.sync = true
			a.UIScale = 150
			defer a.close()
			a.open(fixture(t, path))
			tab := a.current()
			v := ui.NewTester(a.view, 720, 520)
			v.SetScale(1.25)
			for _, label := range []string{"Outline", "Next page", "Reading mode", "Search inside books", "Bookmark page"} {
				r, ok := v.Find(label)
				if !ok || r.X+r.W > 720.1 || r.Y+r.H > 520.1 || r.W < 40 {
					t.Fatalf("compact control clipped: %s %+v", label, r)
				}
			}
			if e := v.Click("Next page"); e != nil {
				t.Fatal(e)
			}
			v.Advance(50 * time.Millisecond)
			if tab.pos.Page != 2 {
				t.Fatal("next page/chapter inaccessible")
			}
			if e := v.Click("Bookmark page"); e != nil {
				t.Fatal(e)
			}
			if len(tab.pos.Bookmarks) != 1 || tab.pos.Bookmarks[0] != 2 {
				t.Fatal("bookmark inaccessible")
			}
			if tab.book.Reflow() {
				if e := v.Click("Aa"); e != nil {
					t.Fatal(e)
				}
				if !a.settings || a.settingsSection != "Reading" {
					t.Fatal("reading preferences inaccessible")
				}
			} else {
				if e := v.Click("Rotate clockwise"); e != nil {
					t.Fatal(e)
				}
				if tab.pos.Rotation != 90 {
					t.Fatal("comic rotation inaccessible")
				}
			}
		})
	}
}

func TestToolbarBoundaryWithLongPageCount(t *testing.T) {
	setup(t)
	fonts()
	a := newApp("")
	a.sync = true
	a.Sidebar = 420
	defer a.close()
	a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
	tab := a.current()
	// The first real page is rendered normally; only the displayed count
	// changes to exercise the widest supported PDF page number.
	tab.book.Pages = 100000
	tab.pos.Total = 100000
	v := ui.NewTester(a.view, 1080, 800)
	for _, width := range []int{1080, 1120, 1160, 1200, 1280} {
		v.SetSize(width, 800)
		for _, label := range []string{"Previous page", "Page number", "Next page", "Zoom out", "100%", "Zoom in", "Reading mode", "Rotate clockwise", "Search inside books", "Invert page", "Bookmark selected text", "Highlight selected text", "Fullscreen"} {
			r, ok := v.Find(label)
			if !ok || r.W < 28 || r.X+r.W > float32(width)+.1 {
				t.Fatalf("width %d clipped %s: %+v", width, label, r)
			}
		}
	}
}
