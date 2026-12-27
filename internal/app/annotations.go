package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type TextSelection struct {
	Page, Start, End int
	Valid            bool
}

func (a *App) loadWords(t *Tab, p int) {
	if t.book == nil || t.book.PDF == "" || t.wordLoading[p] {
		return
	}
	if _, ok := t.words[p]; ok {
		return
	}
	if !a.sync {
		a.documentJobs.prune()
	}
	if len(t.wordLoading) >= 2 {
		return
	}
	t.wordLoading[p] = true
	book := t.book
	a.scheduleDocument(t, jobWords, func() bool {
		first, last := a.renderRange(t)
		return a.current() == t && (p == t.selection.Page || p >= first && p <= last)
	}, func() { delete(t.wordLoading, p) }, func(jobCtx context.Context) func() {
		layer, e := book.TextLayer(jobCtx, p)
		return func() {
			if !a.alive(t) {
				return
			}
			delete(t.wordLoading, p)
			if jobCtx.Err() != nil {
				a.refresh()
				return
			}
			if e != nil {
				layer = nil
			}
			if len(t.words) >= 8 {
				for k := range t.words {
					if k != t.selection.Page && k != t.pos.Page {
						delete(t.words, k)
						break
					}
				}
			}
			t.words[p] = layer
			a.refresh()
		}
	})
}

type selectionCache struct {
	selection TextSelection
	layer     *reader.TextLayer
	quote     string
	boxes     []reader.TextBox
}

func (t *Tab) selected() (string, []reader.TextBox, *reader.TextLayer) {
	sel := t.selection
	if !sel.Valid {
		t.selectionCache = selectionCache{}
		return "", nil, nil
	}
	l := t.words[sel.Page]
	if t.selectionCache.selection == sel && t.selectionCache.layer == l && l != nil {
		return t.selectionCache.quote, t.selectionCache.boxes, l
	}
	t.selectionCache = selectionCache{}
	if l == nil || len(l.Words) == 0 {
		return "", nil, nil
	}
	lo, hi := min(sel.Start, sel.End), max(sel.Start, sel.End)
	if lo < 0 || hi >= len(l.Words) {
		return "", nil, nil
	}
	var quote strings.Builder
	var boxes []reader.TextBox
	last := -1
	for i := lo; i <= hi; i++ {
		w := l.Words[i]
		if i != lo {
			if last == w.Line {
				quote.WriteByte(' ')
			} else {
				quote.WriteByte('\n')
			}
		}
		quote.WriteString(w.Text)
		if last == w.Line && len(boxes) > 0 {
			b := &boxes[len(boxes)-1]
			b.X0 = min(b.X0, w.Box.X0)
			b.Y0 = min(b.Y0, w.Box.Y0)
			b.X1 = max(b.X1, w.Box.X1)
			b.Y1 = max(b.Y1, w.Box.Y1)
		} else {
			boxes = append(boxes, w.Box)
		}
		last = w.Line
	}
	t.selectionCache = selectionCache{selection: sel, layer: l, quote: quote.String(), boxes: boxes}
	return t.selectionCache.quote, t.selectionCache.boxes, l
}

type annotationCache struct {
	valid     bool
	epoch     uint64
	book      *reader.Book
	all       []reader.Annotation
	pages     map[int][]reader.Annotation
	bookmarks []reader.Annotation
}

// Annotation mutations replace their arrays (copy-on-write). Cached slices
// and box coordinates are read-only and can be shared with the exporter.
func (a *App) cachedAnnotations(t *Tab) *annotationCache {
	if t == nil || t.book == nil {
		return nil
	}
	c := &t.annotationCache
	if c.valid && c.epoch == a.annotationEpoch && c.book == t.book {
		return c
	}
	*c = annotationCache{valid: true, epoch: a.annotationEpoch, book: t.book}
	for _, m := range a.Annotations[t.pos.Path] {
		if m.Fingerprint != t.book.Fingerprint {
			continue
		}
		c.all = append(c.all, m)
		if c.pages == nil {
			c.pages = map[int][]reader.Annotation{}
		}
		c.pages[m.Page] = append(c.pages[m.Page], m)
		if m.Kind == "bookmark" {
			c.bookmarks = append(c.bookmarks, m)
		}
	}
	return c
}

func (a *App) marks(t *Tab) []reader.Annotation {
	if c := a.cachedAnnotations(t); c != nil {
		return c.all
	}
	return nil
}
func (a *App) pageMarks(t *Tab, page int) []reader.Annotation {
	if c := a.cachedAnnotations(t); c != nil {
		return c.pages[page]
	}
	return nil
}

func (a *App) addAnnotation(t *Tab, kind string) {
	if t == nil || t.book == nil {
		return
	}
	q, boxes, l := t.selected()
	if l == nil || strings.TrimSpace(q) == "" {
		a.message = "Select text in the document first"
		a.refresh()
		return
	}
	if len(q) > 12000 || len(boxes) > 300 || len(a.Annotations[t.pos.Path]) >= 500 {
		a.message = "Annotation limit reached"
		a.refresh()
		return
	}
	for _, m := range a.pageMarks(t, t.selection.Page) {
		if m.Kind == kind && slices.Equal(m.Boxes, boxes) {
			return
		}
	}
	m := reader.Annotation{ID: time.Now().UnixNano(), Page: t.selection.Page, Kind: kind, Quote: q, Fingerprint: t.book.Fingerprint, Width: l.Width, Height: l.Height, Boxes: boxes}
	next := maps.Clone(a.Annotations)
	next[t.pos.Path] = append(slices.Clone(a.Annotations[t.pos.Path]), m)
	if raw, e := json.Marshal(next); e != nil || len(raw) > 12<<20 {
		a.message = "Annotation storage limit reached"
		a.refresh()
		return
	}
	a.Annotations = next
	a.annotationEpoch++
	a.resultEpoch++
	a.save()
	a.message = ""
	t.selection = TextSelection{}
	a.refresh()
}
func (a *App) removeAnnotation(t *Tab, id int64) {
	next := maps.Clone(a.Annotations)
	marks := slices.DeleteFunc(slices.Clone(a.Annotations[t.pos.Path]), func(x reader.Annotation) bool { return x.ID == id })
	if len(marks) == 0 {
		delete(next, t.pos.Path)
	} else {
		next[t.pos.Path] = marks
	}
	a.Annotations = next
	a.annotationEpoch++
	a.resultEpoch++
	a.save()
	a.refresh()
}
func (s Screen) textPage(t *Tab, p int, im *ui.Bitmap, w, h float32) {
	a, c := s.a, s.c
	el := ui.Image(c.Key(fmt.Sprintf("render:%d:%d", t.ID, p)), im).Size(w, h).Background(s.paper).Shadow(0, 2, 9, 0, ui.RGBA(0, 0, 0, .12)).Label(fmt.Sprintf("Rendered page %d", p))
	if t.book.PDF == "" {
		return
	}
	a.loadWords(t, p)
	l := t.words[p]
	if l != nil && len(l.Words) > 0 {
		el.Focusable().Cursor(ui.CursorText).HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 || ev.Pointer == ui.PointerTouch {
					return false
				}
				i := l.Nearest(ev.X/w, ev.Y/h, t.pos.Rotation, true)
				if i < 0 {
					t.selection = TextSelection{}
					return false
				}
				t.selection = TextSelection{Page: p, Start: i, End: i, Valid: true}
				t.selecting = true
				return true
			case ui.InputPointerMove:
				if t.selecting && t.selection.Page == p {
					if i := l.Nearest(ev.X/w, ev.Y/h, t.pos.Rotation, false); i >= 0 {
						t.selection.End = i
					}
					return true
				}
			case ui.InputPointerUp:
				if t.selecting && t.selection.Page == p {
					t.selecting = false
					if ev.Canceled {
						t.selection = TextSelection{}
					}
					return true
				}
			}
			return false
		})
	}
	el.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		paint := func(box reader.TextBox, pw, ph float32, col ui.Color) {
			b := reader.NormalizedBox(box, pw, ph, t.pos.Rotation)
			painter.Fill(ui.Rect{X: r.X + b.X0*r.W, Y: r.Y + b.Y0*r.H, W: (b.X1 - b.X0) * r.W, H: (b.Y1 - b.Y0) * r.H}, col, 1)
		}
		for _, m := range a.pageMarks(t, p) {
			if m.Width > 0 && m.Height > 0 {
				col := ui.RGBA(255, 200, 31, .38)
				if m.Kind == "bookmark" {
					col = ui.RGBA(64, 145, 242, .30)
				}
				for _, box := range m.Boxes {
					paint(box, m.Width, m.Height, col)
				}
			}
		}
		if t.selection.Page == p {
			_, boxes, layer := t.selected()
			if layer != nil {
				for _, box := range boxes {
					paint(box, layer.Width, layer.Height, ui.RGBA(59, 148, 250, .35))
				}
			}
		}
	})
}
func (a *App) exportAnnotations(t *Tab) {
	if a.sync || t == nil || t.book == nil || t.book.Format != "pdf" {
		return
	}
	marks := a.marks(t)
	if len(marks) == 0 {
		return
	}
	dest, e := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "Save annotated PDF copy", DefaultPath: strings.TrimSuffix(t.pos.Path, filepath.Ext(t.pos.Path)) + "-annotated.pdf", Filters: []mygo.FileFilter{{Name: "PDF file", Extensions: []string{"pdf"}}}})
	if e != nil || dest == "" {
		return
	}
	if reader.Extension(dest) != "pdf" {
		dest += ".pdf"
	}
	a.work(func() {
		e := reader.WriteAnnotatedPDF(t.ctx, t.book, marks, dest)
		a.dispatch(func() {
			if e != nil {
				a.message = e.Error()
			} else {
				a.message = "Saved annotated PDF copy"
			}
			a.refresh()
		})
	})
}
func (a *App) jumpToMark(t *Tab, m reader.Annotation) {
	if t == nil || t.book == nil {
		return
	}
	a.page(t, m.Page)
	if len(m.Boxes) > 0 && m.Width > 0 && m.Height > 0 {
		b := reader.NormalizedBox(m.Boxes[0], m.Width, m.Height, t.pos.Rotation)
		t.jumpOffset = max(0, b.Y0-.12)
	}
	a.refresh()
}
