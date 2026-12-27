package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func coverKey(path string) string {
	st, e := os.Stat(path)
	if e != nil {
		return ""
	}
	return coverRevisionKey(path, fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano()))
}
func coverRevisionKey(path, fingerprint string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(path+":"+fingerprint)))
}
func readCover(p string) image.Image {
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	cfg, e := png.DecodeConfig(f)
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 320 || cfg.Height > 320 {
		return nil
	}
	if _, e = f.Seek(0, 0); e != nil {
		return nil
	}
	im, e := png.Decode(f)
	if e != nil {
		return nil
	}
	return im
}
func (a *App) coverFor(path string) *ui.Bitmap {
	if t := a.find(path); t != nil && t.cover != nil {
		return t.cover
	}
	if a.dir == "" {
		return nil
	}
	// A read-only cover lookup can stat an external disk; don't repeat it
	// at frame rate while the same recent document is on screen.
	now := time.Now()
	if a.lastCoverPath == path && now.Sub(a.lastCoverCheck) < time.Second {
		return a.lastCover
	}
	a.lastCoverPath, a.lastCoverCheck = path, now
	key := coverKey(path)
	if key == "" {
		a.coverKey = ""
		a.lastCover = nil
		return nil
	}
	if a.coverKey == key {
		return a.lastCover
	}
	a.coverKey = key
	a.lastCover = nil
	if im := readCover(filepath.Join(a.dir, "covers", key+".png")); im != nil {
		a.lastCover = ui.NewBitmap(im)
	}
	return a.lastCover
}
func writeCover(folder, key string, im image.Image) {
	if os.MkdirAll(folder, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(folder, "thumb-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	e = png.Encode(f, im)
	closeErr := f.Close()
	if e == nil && closeErr == nil {
		_ = os.Rename(f.Name(), filepath.Join(folder, key+".png"))
	}
}
func cleanCovers(folder string) {
	es, e := os.ReadDir(folder)
	if e != nil {
		return
	}
	for _, entry := range es {
		// Only Baca's own revision-hash PNGs, never other user files.
		basename := strings.TrimSuffix(entry.Name(), ".png")
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".png" || len(basename) != 64 {
			continue
		}
		if _, e := hex.DecodeString(basename); e != nil {
			continue
		}
		if info, e := entry.Info(); e == nil && time.Since(info.ModTime()) > 90*24*time.Hour {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}
func (a *App) generateCover(t *Tab) {
	b := t.book
	dir := a.dir
	key := coverRevisionKey(b.Path, b.Fingerprint)
	a.scheduleDocument(t, jobCover, nil, nil, func(ctx context.Context) func() {
		folder := filepath.Join(dir, "covers")
		var im image.Image
		if dir != "" {
			im = readCover(filepath.Join(folder, key+".png"))
		}
		if im == nil {
			var e error
			im, e = b.Cover(ctx)
			if ctx.Err() != nil || e != nil || im == nil {
				return nil
			}
			if dir != "" {
				writeCover(folder, key, im)
			}
		}
		bm := ui.NewBitmap(im)
		return func() {
			if a.alive(t) {
				t.cover = bm
				a.coverKey = ""
				a.lastCoverPath = ""
				a.refresh()
			}
		}
	})
	// Cleanup runs once per app session rather than listing the cover folder
	// for every document. It is small local housekeeping, not a renderer.
	if dir != "" && !a.coverCleanupStarted {
		a.coverCleanupStarted = true
		a.work(func() { cleanCovers(filepath.Join(dir, "covers")) })
	}
}

func bitmapPixels(bm *ui.Bitmap) int64 {
	if bm == nil {
		return 0
	}
	w, h := bm.Size()
	return int64(w) * int64(h)
}
func evictEbookImage(t *Tab) int64 {
	if len(t.imageOrder) == 0 {
		return 0
	}
	key := t.imageOrder[0]
	n := bitmapPixels(t.imageCache[key])
	delete(t.imageCache, key)
	t.imageOrder[0] = ""
	t.imageOrder = t.imageOrder[1:]
	return n
}

const (
	decodedPixelBudget   int64 = 24_000_000
	decodedVisibleBudget int64 = 48_000_000
)

// Keep the actual selected preview even when it belongs to an inactive tab.
// Otherwise a full cache evicts the just-rendered preview on arrival, causing
// an endless render/evict loop while the palette shows "Rendering preview".
func (a *App) previewRaster(t *Tab, key pageKey) bool {
	if !a.palette || a.previewTab != t || t.book == nil || t.book.Reflow() {
		return false
	}
	rot := t.pos.Rotation
	if a.choice >= 0 && a.choice < len(a.resultCache) && a.resultCache[a.choice].Command == "rotate" {
		rot = (rot + 90) % 360
	}
	return key == a.pageKey(t, max(1, min(a.previewPage, t.book.Pages)), 110, rot)
}

func (a *App) keepRaster(t *Tab, key pageKey) bool {
	if a.previewRaster(t, key) {
		return true
	}
	if t != a.current() {
		return false
	}
	if t.book == nil {
		return true
	}
	first, last := a.renderRange(t)
	if key.Page < first || key.Page > last {
		return false
	}
	exact := a.pageKey(t, key.Page, pageDPI(t), t.pos.Rotation)
	if key == exact {
		return true
	}
	if key.Rotation != exact.Rotation || key.Invert != exact.Invert {
		return false
	}
	// Keep a temporarily lower-quality raster only while the exact zoom is
	// still being rendered. Prefer the closest DPI, newest on a tie.
	bestDistance := 1000
	var best pageKey
	for _, v := range t.images {
		k := v.Key
		if k.Page != key.Page || k.Rotation != exact.Rotation || k.Invert != exact.Invert {
			continue
		}
		d := k.DPI - exact.DPI
		if d < 0 {
			d = -d
		}
		if d <= bestDistance {
			bestDistance, best = d, k
		}
	}
	return key == best
}

func (a *App) keepEbookImage(t *Tab, key string) bool {
	if t != a.current() {
		return false
	}
	if t.book == nil {
		return true
	}
	epoch, ok := t.imageWanted[key]
	return ok && t.ebookEpoch-epoch <= 2
}

// One decoded-pixel budget across all document tabs and ebook pictures.
// Evict the least recently focused inactive tab before newer tabs. Visible
// pages and the command palette preview share a temporary working-set
// allowance, bounded by 48M base pixels, so visible images do not thrash.
// Renderer mipmaps/transient decodes are not included in this accounting.
func (a *App) trimImages() {
	var sum, protected int64
	for _, t := range a.tabs {
		for _, v := range t.images {
			n := bitmapPixels(v.Bitmap)
			sum += n
			if a.keepRaster(t, v.Key) {
				protected += n
			}
		}
		for key, bm := range t.imageCache {
			n := bitmapPixels(bm)
			sum += n
			if a.keepEbookImage(t, key) {
				protected += n
			}
		}
	}
	limit := max(decodedPixelBudget, min(decodedVisibleBudget, protected))
	if sum <= limit {
		return
	}
	tabs := slices.Clone(a.tabs)
	current := a.current()
	slices.SortStableFunc(tabs, func(x, y *Tab) int {
		if x == current && y != current {
			return 1
		}
		if y == current && x != current {
			return -1
		}
		if x.lastFocus < y.lastFocus {
			return -1
		}
		if x.lastFocus > y.lastFocus {
			return 1
		}
		return 0
	})
	// Evict unneeded variants and decoded comic/book pictures first.
	for _, t := range tabs {
		for i := 0; i < len(t.images) && sum > limit; {
			v := t.images[i]
			if a.keepRaster(t, v.Key) {
				i++
				continue
			}
			sum -= bitmapPixels(v.Bitmap)
			t.images = slices.Delete(t.images, i, i+1)
		}
		for i := 0; i < len(t.imageOrder) && sum > limit; {
			key := t.imageOrder[i]
			if a.keepEbookImage(t, key) {
				i++
				continue
			}
			sum -= bitmapPixels(t.imageCache[key])
			delete(t.imageCache, key)
			t.imageOrder = slices.Delete(t.imageOrder, i, i+1)
		}
	}
	// A pathological document can exceed even the bounded visible allowance.
	// Preserve the selected preview and active page as long as possible.
	for _, t := range tabs {
		for i := 0; i < len(t.images) && sum > limit; {
			v := t.images[i]
			if a.previewRaster(t, v.Key) || t == current && v.Key.Page == t.pos.Page {
				i++
				continue
			}
			sum -= bitmapPixels(v.Bitmap)
			t.images = slices.Delete(t.images, i, i+1)
		}
		for len(t.imageOrder) > 1 && sum > limit {
			sum -= evictEbookImage(t)
		}
	}
}
