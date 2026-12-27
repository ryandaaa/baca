package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"github.com/ryandaaa/baca/internal/reader"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPDFTextSelectionAndAnnotations(t *testing.T) {
	setup(t)
	fonts()
	dir := t.TempDir()
	a := newApp(dir)
	a.sync = true
	path := fixture(t, "Books/Field-guides/Reading the Sky.pdf")
	before, _ := os.ReadFile(path)
	sourceHash := sha256.Sum256(before)
	a.open(path)
	tab := a.current()
	v := ui.NewTester(a.view, 1280, 800)
	v.Advance(100 * time.Millisecond)
	l := tab.words[1]
	if l == nil || len(l.Words) < 2 {
		t.Fatal("no word layer")
	}
	r, ok := v.Find("Rendered page 1")
	if !ok {
		t.Fatal("page absent")
	}
	mid := func(b reader.TextBox) (float32, float32) {
		return r.X + (b.X0+b.X1)*r.W/(2*l.Width), r.Y + (b.Y0+b.Y1)*r.H/(2*l.Height)
	}
	x, y := mid(l.Words[0].Box)
	x2, y2 := mid(l.Words[1].Box)
	v.Press(x, y)
	v.Move(x2, y2)
	v.Release(x2, y2)
	v.Advance(50 * time.Millisecond)
	q, _, _ := tab.selected()
	if !strings.Contains(q, l.Words[0].Text) || !strings.Contains(q, l.Words[1].Text) {
		t.Fatalf("drag selected %q", q)
	}
	v.Key(ui.Ctrl, ui.KeyC)
	if got := v.Clipboard(); got != q {
		t.Fatalf("copied %q, want %q", got, q)
	}
	if e := v.Click("Highlight selected text"); e != nil {
		t.Fatal(e)
	}
	v.Advance(50 * time.Millisecond)
	if len(a.marks(tab)) != 1 {
		t.Fatal("highlight not saved")
	}
	v.Press(x, y)
	v.Move(x2, y2)
	v.Release(x2, y2)
	v.Key(ui.Ctrl, ui.KeyB)
	v.Advance(50 * time.Millisecond)
	if len(a.marks(tab)) != 2 {
		t.Fatal("bookmark not saved")
	}
	shot(t, v, "PDF-annotation-light")
	a.InvertMode = "Manual"
	a.Invert = true
	v = ui.NewTester(a.view, 1280, 800)
	v.Advance(60 * time.Millisecond)
	shot(t, v, "PDF-invert")
	dest := filepath.Join(t.TempDir(), "annotated.pdf")
	if e := reader.WriteAnnotatedPDF(context.Background(), tab.book, a.marks(tab), dest); e != nil {
		t.Fatal(e)
	}
	data, e := reader.Command(context.Background(), "pdfcraft-cli", "info", dest)
	if e != nil {
		t.Fatal(e)
	}
	var metadata struct{ Annotations, Bookmarks int }
	if e = json.Unmarshal(data, &metadata); e != nil {
		t.Fatal(e)
	}
	if metadata.Annotations < 2 || metadata.Bookmarks < 1 {
		t.Fatalf("export annotation metadata %+v", metadata)
	}
	if e := reader.WriteAnnotatedPDF(context.Background(), tab.book, a.marks(tab), dest); e == nil {
		t.Fatal("overwrote export")
	}
	a.close()
	a2 := newApp(dir)
	a2.sync = true
	a2.open(path)
	defer a2.close()
	if len(a2.marks(a2.current())) != 2 || !a2.Invert {
		t.Fatal("annotations or invert preference did not persist")
	}
	after, _ := os.ReadFile(path)
	if sha256.Sum256(after) != sourceHash {
		t.Fatal("original mutated")
	}
}
func TestPDFContinuousScrollPinchAndLayout(t *testing.T) {
	setup(t)
	fonts()
	a := newApp("")
	a.sync = true
	defer a.close()
	a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
	tab := a.current()
	v := ui.NewTester(a.view, 1280, 800)
	if tab.pos.Paged {
		t.Fatal("default paged")
	}
	if tab.scroll.MaxY < tab.pageStep {
		t.Fatal("document scroll extent is only one page")
	}
	v.Scroll(900, 450, 0, tab.pageStep+80)
	v.Advance(70 * time.Millisecond)
	if tab.pos.Page < 2 {
		t.Fatalf("scroll did not update page: %d (y %f)", tab.pos.Page, tab.scroll.Y)
	}
	old := tab.pos.Zoom
	v.Pinch(850, 400, 1.2)
	v.Advance(80 * time.Millisecond)
	if tab.pos.Zoom <= old {
		t.Fatal("pinch did not zoom")
	}
	if e := v.Click("Reading mode"); e != nil {
		t.Fatal(e)
	}
	if !tab.pos.Paged {
		t.Fatal("toggle did not switch")
	}
	shot(t, v, "PDF-single-page")
}
func TestPreferencesAndTabOrder(t *testing.T) {
	setup(t)
	fonts()
	a := newApp(t.TempDir())
	a.sync = true
	defer a.close()
	a.open(fixture(t, "Books/Field-guides/Reading the Sky.pdf"))
	first := a.current()
	a.open(fixture(t, "Documents/River crossings.docx"))
	second := a.current()
	a.open(fixture(t, "Documents/Notes.txt"))
	third := a.current()
	v := ui.NewTester(a.view, 1440, 900)
	r1, ok := v.Find("Tab " + first.pos.Title)
	if !ok {
		t.Fatal("first tab not found")
	}
	r3, ok := v.Find("Tab " + third.pos.Title)
	if !ok {
		t.Fatal("third tab not found")
	}
	v.Press(r1.X+20, r1.Y+r1.H/2)
	v.Move(r3.X+25, r3.Y+r3.H/2)
	v.Release(r3.X+25, r3.Y+r3.H/2)
	v.Advance(80 * time.Millisecond)
	if a.tabs[0] != second || a.tabs[1] != third || a.tabs[2] != first || a.current() != third {
		t.Fatalf("drag reorder mismatch")
	}
	if e := v.Click("Settings"); e != nil {
		t.Fatal(e)
	}
	v.Advance(40 * time.Millisecond)
	shot(t, v, "Settings-appearance-light")
	if e := v.Click("Sage"); e != nil {
		t.Fatal(e)
	}
	if a.Canvas != "Sage" {
		t.Fatal("canvas not saved")
	}
	if e := v.Click("UI scale increase"); e != nil {
		t.Fatal(e)
	}
	if a.UIScale != 110 {
		t.Fatal("scale not saved")
	}
	if e := v.Click("Dark"); e != nil {
		t.Fatal(e)
	}
	v.Advance(80 * time.Millisecond)
	shot(t, v, "Settings-appearance-dark")
	if e := v.Click("Reading"); e != nil {
		t.Fatal(e)
	}
	v.Advance(40 * time.Millisecond)
	shot(t, v, "Settings-reading")
}

func TestSettingsMenuRows(t *testing.T) {
	fonts()
	a := newApp(t.TempDir())
	a.sync = true
	defer a.close()
	for _, dark := range []bool{false, true} {
		a.Dark = dark
		a.settings = true
		a.settingsSection = "Appearance"
		v := ui.NewTester(a.view, 1280, 800)
		for _, section := range []string{"Reading", "Library", "Shortcuts", "About", "Appearance"} {
			if err := v.Click(section); err != nil {
				t.Fatalf("settings navigation %s: %v", section, err)
			}
			v.Advance(40 * time.Millisecond)
			if a.settingsSection != section {
				t.Fatalf("settings section = %s, want %s", a.settingsSection, section)
			}
			theme := "light"
			if dark {
				theme = "dark"
			}
			shot(t, v, "Menu-"+section+"-"+theme)
		}
		if err := v.Click("Close settings"); err != nil {
			t.Fatal(err)
		}
		if a.settings {
			t.Fatal("settings did not close")
		}
	}
}
