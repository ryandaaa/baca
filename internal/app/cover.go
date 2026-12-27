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
func evictRaster(t *Tab) int64 {
	if len(t.images) == 0 {
		return 0
	}
	n := bitmapPixels(t.images[0].Bitmap)
	t.images[0] = pageItem{}
	t.images = t.images[1:]
	return n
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

// One decoded-pixel budget across all document tabs and ebook pictures.
// Prioritize the active document's recently displayed pages and images.
func (a *App) trimImages() {
	const budget int64 = 24_000_000
	var sum int64
	for _, t := range a.tabs {
		for _, v := range t.images {
			sum += bitmapPixels(v.Bitmap)
		}
		for _, bm := range t.imageCache {
			sum += bitmapPixels(bm)
		}
	}
	current := a.current()
	for _, t := range a.tabs {
		if t == current {
			continue
		}
		for len(t.images) > 0 && sum > budget {
			sum -= evictRaster(t)
		}
		for len(t.imageOrder) > 0 && sum > budget {
			sum -= evictEbookImage(t)
		}
	}
	if current != nil {
		for len(current.images) > 2 && sum > budget {
			sum -= evictRaster(current)
		}
		for len(current.imageOrder) > 2 && sum > budget {
			sum -= evictEbookImage(current)
		}
	}
}
