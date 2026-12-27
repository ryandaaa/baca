package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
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
	a.message = ""
	a.refresh()
	a.work(func() {
		book, err := reader.OpenBook(ctx, abs)
		a.dispatch(func() {
			if !a.alive(t) {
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
				a.render(t, t.pos.Page, 110, t.pos.Rotation)
			}
			a.work(func() {
				texts, _ := book.Text(ctx)
				passages := preparePassages(texts)
				a.dispatch(func() {
					if a.alive(t) {
						t.texts = texts
						t.passages = passages
						t.indexDone = true
						a.resultEpoch++
						a.refresh()
					}
				})
			})
		})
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
	a.resultEpoch++
	if a.active == idx {
		a.active = min(idx, len(a.tabs)-1)
	} else if a.active > idx {
		a.active--
	}
	a.refresh()
}
func (a *App) close() {
	for _, t := range a.tabs {
		a.record(t)
		t.cancel()
		if t.book != nil {
			t.book.Close()
		}
	}
	a.save()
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
	t.selection = TextSelection{}
	t.pageInput = fmt.Sprint(page)
	a.record(t)
	a.refresh()
	if !t.book.Reflow() {
		a.render(t, page, 110, t.pos.Rotation)
	}
}
func (a *App) bitmap(t *Tab, page, dpi, rotation int) *ui.Bitmap {
	if t == nil || t.book == nil || page < 1 || page > t.book.Pages || t.book.Reflow() {
		return nil
	}
	key := pageKey{page, dpi, rotation, a.pageInverted() && t.book.PDF != ""}
	for _, v := range t.images {
		if v.Key == key {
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
	key := pageKey{page, dpi, rotation, a.pageInverted() && t.book.PDF != ""}
	for _, v := range t.images {
		if v.Key == key {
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
	a.work(func() {
		bm, e := t.book.RenderMode(t.ctx, page, dpi, rotation, key.Invert)
		a.dispatch(func() {
			if !a.alive(t) {
				return
			}
			delete(t.renders, key)
			if e != nil {
				t.renderErrors[key] = e.Error()
			} else {
				t.images = append(t.images, pageItem{key, bm})
				if limit := max(4, t.viewCacheLimit); len(t.images) > limit {
					t.images = t.images[len(t.images)-limit:]
				}
				a.trimImages()
			}
			a.refresh()
		})
	})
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
