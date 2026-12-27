package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
)

func testRaster(t *Tab, key pageKey, side int) {
	p := image.NewRGBA(image.Rect(0, 0, side, side))
	t.images = append(t.images, pageItem{Key: key, Bitmap: ui.NewBitmap(p), Pixels: p})
}
func cachedPixels(a *App) int64 {
	var n int64
	for _, t := range a.tabs {
		for _, v := range t.images {
			n += bitmapPixels(v.Bitmap)
		}
		for _, bm := range t.imageCache {
			n += bitmapPixels(bm)
		}
	}
	return n
}
func TestCacheKeepsInactivePalettePreviewAndVisiblePages(t *testing.T) {
	a := newApp("")
	active := &Tab{book: &reader.Book{Format: "pdf", PDF: "active.pdf", Pages: 10}, pos: Position{Page: 1, Zoom: 100}, renderFirst: 1, renderLast: 8}
	preview := &Tab{book: &reader.Book{Format: "pdf", PDF: "preview.pdf", Pages: 10}, pos: Position{Page: 1, Zoom: 100}}
	a.tabs = []*Tab{preview, active}
	a.active = 1
	a.palette = true
	a.previewTab = preview
	a.previewPage = 7
	for i := 1; i <= 8; i++ {
		testRaster(active, a.pageKey(active, i, 110, 0), 1800)
	}
	testRaster(preview, a.pageKey(preview, 7, 110, 0), 1800)
	testRaster(preview, a.pageKey(preview, 6, 110, 0), 1800)
	a.trimImages()
	if len(active.images) != 8 || len(preview.images) != 1 || preview.images[0].Key.Page != 7 {
		t.Fatal("visible working set or inactive preview evicted")
	}
	if n := cachedPixels(a); n > decodedVisibleBudget || n <= decodedPixelBudget {
		t.Fatalf("working-set bound: %d", n)
	}
	// Closing the palette and changing viewport returns to the ordinary budget.
	a.palette = false
	active.renderLast = 3
	a.trimImages()
	if n := cachedPixels(a); n > decodedPixelBudget {
		t.Fatalf("normal budget not restored: %d", n)
	}
}
func TestCacheEvictionFollowsFocusRecency(t *testing.T) {
	a := newApp("")
	recent := &Tab{lastFocus: 8}
	old := &Tab{lastFocus: 1}
	active := &Tab{lastFocus: 9}
	a.tabs = []*Tab{recent, old, active}
	a.active = 2
	for _, tab := range a.tabs {
		for i := 1; i <= 4; i++ {
			testRaster(tab, pageKey{Page: i}, 1600)
		}
	}
	a.trimImages()
	if len(recent.images) != 4 || len(active.images) != 4 || len(old.images) >= 4 {
		t.Fatal("tab order displaced recently focused cache")
	}
}
