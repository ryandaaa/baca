package app

import (
	"crypto/sha256"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"time"
)

func coverKey(path string) string {
	st, e := os.Stat(path)
	if e != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", path, st.Size(), st.ModTime().UnixNano()))))
}
func (a *App) coverFor(path string) *ui.Bitmap {
	if t := a.find(path); t != nil && t.cover != nil {
		return t.cover
	}
	if a.dir == "" {
		return nil
	}
	key := coverKey(path)
	if key == "" {
		return nil
	}
	if a.coverKey == key {
		return a.lastCover
	}
	a.coverKey = key
	a.lastCover = nil
	p := filepath.Join(a.dir, "covers", key+".png")
	f, e := os.Open(p)
	if e != nil {
		return nil
	}
	defer f.Close()
	cfg, e := png.DecodeConfig(f)
	if e != nil || cfg.Width > 320 || cfg.Height > 320 {
		return nil
	}
	f.Seek(0, 0)
	im, e := png.Decode(f)
	if e == nil {
		a.lastCover = ui.NewBitmap(im)
	}
	return a.lastCover
}
func (a *App) generateCover(t *Tab) {
	b := t.book
	ctx := t.ctx
	dir := a.dir
	a.work(func() {
		im, e := b.Cover(ctx)
		if e != nil || im == nil {
			return
		}
		if dir != "" {
			folder := filepath.Join(dir, "covers")
			if os.MkdirAll(folder, 0700) == nil {
				key := coverKey(b.Path)
				if key != "" {
					p := filepath.Join(folder, key+".png")
					if f, e := os.CreateTemp(folder, "thumb-*"); e == nil {
						if png.Encode(f, im) == nil {
							f.Close()
							os.Rename(f.Name(), p)
						} else {
							f.Close()
						}
						os.Remove(f.Name())
					}
				}
				// Bounded thumbnail cache; remove only Baca-generated PNGs older than 90 days.
				if es, e := os.ReadDir(folder); e == nil {
					for _, entry := range es {
						if entry.IsDir() || filepath.Ext(entry.Name()) != ".png" {
							continue
						}
						info, e := entry.Info()
						if e == nil && time.Since(info.ModTime()) > 90*24*time.Hour {
							os.Remove(filepath.Join(folder, entry.Name()))
						}
					}
				}
			}
		}
		bm := ui.NewBitmap(im)
		a.dispatch(func() {
			if a.alive(t) {
				t.cover = bm
				a.coverKey = ""
				a.refresh()
			}
		})
	})
}
func (a *App) trimImages() {
	// Cap decoded page storage across all tabs, keeping current tab's most recent images.
	const budget int64 = 24_000_000
	sum := int64(0)
	for _, t := range a.tabs {
		for _, v := range t.images {
			w, h := v.Bitmap.Size()
			sum += int64(w) * int64(h)
		}
	}
	if sum <= budget {
		return
	}
	current := a.current()
	for _, t := range a.tabs {
		if t == current {
			continue
		}
		for len(t.images) > 0 && sum > budget {
			w, h := t.images[0].Bitmap.Size()
			sum -= int64(w) * int64(h)
			t.images = t.images[1:]
		}
	}
	if current != nil {
		for len(current.images) > 2 && sum > budget {
			w, h := current.images[0].Bitmap.Size()
			sum -= int64(w) * int64(h)
			current.images = current.images[1:]
		}
	}
}
