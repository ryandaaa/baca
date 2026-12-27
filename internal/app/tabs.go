package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (a *App) open(p string) {
	if st, e := os.Stat(p); e == nil && st.IsDir() {
		a.addRoot(p)
		return
	}
	abs, e := filepath.Abs(p)
	if e != nil {
		return
	}
	if !reader.ValidFile(abs) {
		a.message = "Unsupported document"
		a.refresh()
		return
	}
	if t := a.find(abs); t != nil {
		a.focus(t)
		return
	}
	if len(a.tabs) >= 24 {
		a.message = "Close a tab before opening another document"
		return
	}
	pos := Position{Path: abs, Title: reader.TitleFor(abs), Format: strings.ToUpper(reader.Extension(abs)), Page: 1, Zoom: 100, Font: a.DefaultFont, Measure: a.DefaultMeasure, Line: a.DefaultLine, Paged: a.DefaultPaged}
	for _, r := range a.Recent {
		if r.Path == abs {
			pos = r
			break
		}
	}
	pos.Zoom = max(50, min(220, pos.Zoom))
	pos.Font = max(13, min(32, pos.Font))
	pos.Measure = max(360, min(900, pos.Measure))
	if pos.Line < 1.2 || pos.Line > 2.4 {
		pos.Line = 1.7
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.serial++
	t := &Tab{ID: a.serial, pos: pos, loading: true, ctx: ctx, cancel: cancel, renders: map[pageKey]bool{}, renderErrors: map[pageKey]string{}, imageCache: map[string]*ui.Bitmap{}, outlineMode: "Contents", pageInput: fmt.Sprint(pos.Page), jump: true, chapterJump: true, words: map[int]*reader.TextLayer{}, wordLoading: map[int]bool{}, zoomExact: float32(pos.Zoom)}
	a.tabs = append(a.tabs, t)
	a.resultEpoch++
	a.active = len(a.tabs) - 1
	a.touchTab(t)
	a.message = ""
	a.refresh()
	a.scheduleDocument(t, jobOpen, nil, nil, func(jobCtx context.Context) func() {
		book, err := reader.OpenBook(jobCtx, abs)
		var plan *ebookPlan
		if book != nil && book.Reflow() && jobCtx.Err() == nil {
			plan = makeEbookPlan(book)
		}
		return func() {
			if !a.alive(t) || jobCtx.Err() != nil {
				if book != nil {
					book.Close()
				}
				return
			}
			t.loading = false
			if err != nil {
				t.err = err.Error()
				a.refresh()
				return
			}
			t.book = book
			t.ebookPlan = plan
			t.pos.Title = book.Title
			t.pos.Author = book.Author
			t.pos.Total = book.Pages
			t.pos.Page = max(1, min(book.Pages, t.pos.Page))
			t.pageInput = fmt.Sprint(t.pos.Page)
			t.scroll.Y = t.pos.Scroll
			t.jumpOffset = t.pos.PageOffset
			t.jump = !t.pos.Paged
			t.chapterJump = true
			a.record(t)
			a.refresh()
			a.generateCover(t)
			if !book.Reflow() {
				a.render(t, t.pos.Page, pageDPI(t), t.pos.Rotation)
			}
			a.scheduleDocument(t, jobIndex, nil, nil, func(jobCtx context.Context) func() {
				texts, _ := book.Text(jobCtx)
				passages := preparePassagesContext(jobCtx, texts)
				size := passageSize(passages)
				return func() {
					if a.alive(t) {
						t.passages = passages
						t.passageBytes = size
						a.textEpoch++
						t.indexDone = true
						a.resultEpoch++
						a.refresh()
					}
				}
			})
		}
	})
}
func (a *App) closeTab(t *Tab) {
	if t == nil {
		return
	}
	idx := slices.Index(a.tabs, t)
	if idx < 0 {
		return
	}
	a.record(t)
	t.cancel()
	if t.book != nil {
		t.book.Close()
	}
	a.tabs = slices.Delete(a.tabs, idx, idx+1)
	a.releasePalette()
	a.resultEpoch++
	a.textEpoch++
	if a.active == idx {
		a.active = min(idx, len(a.tabs)-1)
		a.touchTab(a.current())
	} else if a.active > idx {
		a.active--
	}
	a.documentJobs.pump()
	a.refresh()
}
func (a *App) close() {
	a.folderScan.stop()
	a.releasePalette()
	a.documentJobs.stop()
	for _, t := range a.tabs {
		a.record(t)
		t.cancel()
		if t.book != nil {
			t.book.Close()
		}
	}
	a.tabs = nil
	a.active = -1
	a.save()
	if a.stateWriter != nil {
		if e := a.stateWriter.close(); e != nil {
			a.message = e.Error()
		}
		a.stateWriter = nil
	}
}
func (a *App) page(t *Tab, page int) {
	if t == nil || t.book == nil {
		return
	}
	page = max(1, min(page, t.book.Pages))
	if page != t.pos.Page {
		t.pos.Page = page
		t.scroll.Y = 0
		t.scroll.X = 0
	}
	t.jump = true
	t.jumpOffset = 0
	t.chapterJump = true
	if t.book.Reflow() {
		t.pos.EpubBlock = 0
	}
	t.selection = TextSelection{}
	t.pageInput = fmt.Sprint(page)
	a.record(t)
	a.refresh()
	if !t.book.Reflow() {
		a.render(t, page, pageDPI(t), t.pos.Rotation)
	}
}
func (a *App) bitmap(t *Tab, page, dpi, rotation int) *ui.Bitmap {
	if t == nil || t.book == nil || page < 1 || page > t.book.Pages || t.book.Reflow() {
		return nil
	}
	key := a.pageKey(t, page, dpi, rotation)
	for i, v := range t.images {
		if v.Key == key {
			// Pages just visited should survive another scroll back.
			copy(t.images[i:], t.images[i+1:])
			t.images[len(t.images)-1] = v
			return v.Bitmap
		}
	}
	a.render(t, page, dpi, rotation)
	if a.sync {
		for _, v := range t.images {
			if v.Key == key {
				return v.Bitmap
			}
		}
	}
	return nil
}
func (a *App) render(t *Tab, page, dpi, rotation int) {
	if t == nil || t.book == nil || t.book.Reflow() || page < 1 || page > t.book.Pages {
		return
	}
	key := a.pageKey(t, page, dpi, rotation)
	for _, v := range t.images {
		if v.Key == key {
			return
		}
	}
	if !a.sync {
		a.documentJobs.prune()
		if !a.wantsRender(t, key) {
			return
		}
	}
	if t.renders[key] || t.renderErrors[key] != "" {
		return
	}
	if len(t.renders) >= 3 {
		return
	}
	t.renders[key] = true
	book := t.book
	var source *image.RGBA
	delta := 0
	swapInvert := false
	for i := len(t.images) - 1; i >= 0; i-- {
		v := t.images[i]
		if v.Key.Page == key.Page && v.Key.DPI == key.DPI && v.Pixels != nil {
			source = v.Pixels
			delta = key.Rotation - v.Key.Rotation
			swapInvert = key.Invert != v.Key.Invert
			break
		}
	}
	a.scheduleDocument(t, jobRaster, func() bool { return a.wantsRender(t, key) }, func() { delete(t.renders, key) }, func(jobCtx context.Context) func() {
		var pixels *image.RGBA
		var e error
		if source != nil {
			pixels = reader.TransformPixels(source, delta, swapInvert)
		} else {
			pixels, e = book.RenderPixels(jobCtx, page, dpi, rotation, key.Invert)
		}
		var bm *ui.Bitmap
		if pixels != nil && e == nil && jobCtx.Err() == nil {
			bm = ui.NewBitmap(pixels)
		}
		return func() {
			if !a.alive(t) {
				return
			}
			delete(t.renders, key)
			if jobCtx.Err() != nil {
				a.refresh()
				return
			}
			if e != nil {
				if len(t.renderErrors) >= 64 {
					for k := range t.renderErrors {
						delete(t.renderErrors, k)
						break
					}
				}
				t.renderErrors[key] = e.Error()
			} else {
				t.images = append(t.images, pageItem{Key: key, Bitmap: bm, Pixels: pixels})
				if limit := max(4, t.viewCacheLimit); len(t.images) > limit {
					n := len(t.images) - limit
					clear(t.images[:n])
					t.images = t.images[n:]
				}
				a.trimImages()
			}
			a.refresh()
		}
	})
}

func pageDPI(t *Tab) int {
	if t.pos.Zoom <= 80 {
		return 72
	}
	if t.pos.Zoom > 155 {
		return 156
	}
	return 110
}
func (a *App) pageKey(t *Tab, page, dpi, rotation int) pageKey {
	// Comic archives decode the same source image regardless of requested DPI.
	if t.book.Format == "cbz" {
		dpi = 0
	}
	return pageKey{page, dpi, rotation, a.pageInverted() && t.book.PDF != ""}
}

// Keep the last matching orientation visible during a zoom. It may be
// temporarily lower resolution, but the requested raster is already queued.
func (a *App) fallbackBitmap(t *Tab, page, dpi, rotation int) *ui.Bitmap {
	key := a.pageKey(t, page, dpi, rotation)
	var best *ui.Bitmap
	distance := 1000
	for _, v := range t.images {
		if v.Key.Page != key.Page || v.Key.Rotation != key.Rotation || v.Key.Invert != key.Invert {
			continue
		}
		d := v.Key.DPI - key.DPI
		if d < 0 {
			d = -d
		}
		if d < distance {
			distance, best = d, v.Bitmap
		}
	}
	return best
}

// A queued raster is useful only for the live viewport or selected palette
// preview. Jumping, rotating, inverting or switching tabs retires stale work.
func (a *App) wantsRender(t *Tab, key pageKey) bool {
	if a.sync {
		return true
	}
	if a.previewRaster(t, key) {
		return true
	}
	if a.current() != t || key.Rotation != t.pos.Rotation || key.Invert != (a.pageInverted() && t.book.PDF != "") {
		return false
	}
	first, last := a.renderRange(t)
	dpi := pageDPI(t)
	return key.Page >= first && key.Page <= last && (t.book.Format == "cbz" || key.DPI == dpi || key.DPI == 110)
}
func (a *App) renderRange(t *Tab) (int, int) {
	if t.jump || t.renderFirst < 1 {
		return max(1, t.pos.Page-1), min(t.book.Pages, t.pos.Page+2)
	}
	return t.renderFirst, t.renderLast
}

func (a *App) mark(t *Tab, p int) {
	if t == nil || t.book == nil {
		return
	}
	i := slices.Index(t.pos.Bookmarks, p)
	if i < 0 {
		t.pos.Bookmarks = append(t.pos.Bookmarks, p)
		slices.Sort(t.pos.Bookmarks)
	} else {
		t.pos.Bookmarks = slices.Delete(t.pos.Bookmarks, i, i+1)
	}
	a.record(t)
	a.refresh()
}
