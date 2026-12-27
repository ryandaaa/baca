package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Synthetic, entirely local EPUB with many blocks and more than the old
// twelve-image ceiling. No external books or illustrations are used.
func syntheticEpub(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "long.epub")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	write := func(name string, data []byte) {
		t.Helper()
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	write("META-INF/container.xml", []byte(`<?xml version="1.0"?><container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`))
	var manifest, spine strings.Builder
	for chapter := 1; chapter <= 3; chapter++ {
		fmt.Fprintf(&manifest, `<item id="ch%d" href="ch%d.xhtml" media-type="application/xhtml+xml"/>`, chapter, chapter)
		fmt.Fprintf(&spine, `<itemref idref="ch%d"/>`, chapter)
		var html strings.Builder
		fmt.Fprintf(&html, `<html><body><h1>Chapter title %d</h1>`, chapter)
		for i := 0; i < 1000; i++ {
			fmt.Fprintf(&html, "<p>Chapter %d paragraph %04d has synthetic content.</p>", chapter, i)
			if i%50 == 0 {
				name := fmt.Sprintf("image-%d-%04d.png", chapter, i)
				fmt.Fprintf(&html, `<img src="%s"/>`, name)
				im := image.NewRGBA(image.Rect(0, 0, 200, 300))
				im.SetRGBA(0, 0, color.RGBA{uint8(i), uint8(chapter), 100, 255})
				var raw bytes.Buffer
				if e = png.Encode(&raw, im); e != nil {
					t.Fatal(e)
				}
				write(name, raw.Bytes())
			}
		}
		html.WriteString("</body></html>")
		write(fmt.Sprintf("ch%d.xhtml", chapter), []byte(html.String()))
	}
	write("book.opf", []byte("<package><metadata><title>Synthetic long ebook</title></metadata><manifest>"+manifest.String()+"</manifest><spine>"+spine.String()+"</spine></package>"))
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return path
}

func TestEpubVirtualBlocksAndResume(t *testing.T) {
	setup(t)
	fonts()
	dir := t.TempDir()
	path := syntheticEpub(t)
	a := newApp(dir)
	a.sync = true
	a.open(path)
	tab := a.current()
	if tab == nil || tab.book == nil {
		t.Fatal("open failed")
	}
	v := ui.NewTester(a.view, 1280, 800)
	if !v.HasText("Chapter 1 paragraph 0000") || v.HasText("Chapter 1 paragraph 0999") {
		t.Fatal("long chapter was not virtualized")
	}
	// Jump to later paragraphs, including images after the old cap of 12.
	for i := 0; i < 20; i++ {
		row := tab.ebookPlan.starts[0] + 1 + i*51
		tab.chapterList.ScrollTo(row, ui.Start)
		v.Frame()
		v.Advance(20 * time.Millisecond)
	}
	if len(tab.imageCache) > 16 {
		t.Fatal("image cache grew without bound")
	}
	key := "image-1-0950.png"
	if tab.imageCache[key] == nil {
		t.Fatalf("image after previous limit not loaded; cache keys %v", tab.imageOrder)
	}
	if tab.pos.Page != 1 || tab.pos.EpubBlock < 900 {
		t.Fatalf("wrong reading anchor: %+v", tab.pos)
	}
	savedBlock := tab.pos.EpubBlock
	a.record(tab)
	a.close()
	b := newApp(dir)
	b.sync = true
	b.open(path)
	defer b.close()
	bt := b.current()
	v = ui.NewTester(b.view, 1280, 800)
	v.Advance(50 * time.Millisecond)
	if bt.pos.Page != 1 || bt.pos.EpubBlock < savedBlock-2 || bt.pos.EpubBlock > savedBlock+2 {
		t.Fatalf("block position not restored: want %d got %d", savedBlock, bt.pos.EpubBlock)
	}
	b.page(bt, 3)
	v.Frame()
	v.Advance(50 * time.Millisecond)
	if bt.pos.Page != 3 || !v.HasText("Chapter title 3") {
		t.Fatal("chapter jump failed")
	}
	b.togglePaged(bt)
	v.Frame()
	v.Advance(50 * time.Millisecond)
	if !bt.pos.Paged || !v.HasText("Chapter title 3") {
		t.Fatal("paged mode lost the chapter")
	}
	if v.HasText("Chapter title 2") {
		t.Fatal("paged mode includes another chapter")
	}
	v.Pinch(700, 400, 1.2)
	v.Advance(40 * time.Millisecond)
	if bt.pos.Font <= 19 {
		t.Fatal("pinch failed")
	}
}

func TestEpubAsyncImageJobs(t *testing.T) {
	setup(t)
	fonts()
	a := newApp("")
	posts := make(chan func(), 16)
	a.documentJobs.launch = func(f func()) { go f() }
	a.documentJobs.post = func(f func()) { posts <- f }
	a.documentJobs.priority = a.documentPriority
	path := syntheticEpub(t)
	a.open(path)
	tab := a.current()
	wait := func(v *ui.Tester, pred func() bool) {
		t.Helper()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for !pred() {
			if len(a.documentJobs.running) > documentWorkers {
				t.Fatal("worker bound exceeded")
			}
			select {
			case f := <-posts:
				f()
				if v != nil {
					v.Frame()
				}
			case <-timer.C:
				t.Fatal("async image timeout")
			}
		}
	}
	wait(nil, func() bool { return tab.book != nil })
	v := ui.NewTester(a.view, 1280, 800)
	// A frame should schedule the image, not decode it before returning.
	if len(tab.imageCache) != 0 {
		t.Fatal("image decode blocked the view")
	}
	wait(v, func() bool { return tab.imageCache["image-1-0000.png"] != nil })
	tab.chapterList.ScrollTo(tab.ebookPlan.starts[2]+1+19*51, ui.Start)
	v.Frame()
	v.Advance(30 * time.Millisecond)
	wait(v, func() bool { return tab.imageCache["image-3-0950.png"] != nil })
	a.close()
	wait(nil, func() bool { return len(a.documentJobs.running) == 0 })
	if len(a.documentJobs.pending) != 0 {
		t.Fatal("image jobs leaked")
	}
}

func TestVirtualOutlineBeyondOldPageLimit(t *testing.T) {
	fonts()
	chapters := make([]reader.Chapter, 3000)
	for i := range chapters {
		chapters[i] = reader.Chapter{Title: fmt.Sprintf("Book chapter %d", i+1)}
	}
	a := performanceEpubApp(chapters, nil)
	defer a.close()
	tab := a.current()
	tab.outline = true
	v := ui.NewTester(a.view, 1280, 800)
	if v.HasText("Book chapter 3000") {
		t.Fatal("offscreen outline row allocated")
	}
	tab.outlineList.ScrollToEnd()
	v.Frame()
	v.Advance(40 * time.Millisecond)
	if !v.HasText("Book chapter 3000") {
		t.Fatal("old 2000-row cap remains")
	}
	if err := v.Click("Book chapter 3000"); err != nil {
		t.Fatal(err)
	}
	v.Advance(50 * time.Millisecond)
	if tab.pos.Page != 3000 {
		t.Fatalf("last chapter navigation failed: %d", tab.pos.Page)
	}
}

func TestSharedDecodedPixelBudget(t *testing.T) {
	a := newApp("")
	a.sync = true
	// A reader switching between large PDFs and illustrated ebooks should
	// not retain every decoded bitmap from every document.
	for i := 0; i < 3; i++ {
		tab := &Tab{imageCache: map[string]*ui.Bitmap{}}
		for j := 0; j < 4; j++ {
			bm := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1600, 1600)))
			if i == 1 {
				k := fmt.Sprint(j)
				tab.imageCache[k] = bm
				tab.imageOrder = append(tab.imageOrder, k)
			} else {
				tab.images = append(tab.images, pageItem{Bitmap: bm})
			}
		}
		a.tabs = append(a.tabs, tab)
	}
	a.active = 2
	a.trimImages()
	var pixels int64
	for _, tab := range a.tabs {
		for _, v := range tab.images {
			pixels += bitmapPixels(v.Bitmap)
		}
		for _, bm := range tab.imageCache {
			pixels += bitmapPixels(bm)
		}
	}
	if pixels > 24_000_000 || len(a.current().images) != 4 {
		t.Fatalf("budget or active retention failed: pixels=%d active=%d", pixels, len(a.current().images))
	}
}
