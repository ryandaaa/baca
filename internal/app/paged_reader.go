package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
)

func (a *App) togglePaged(t *Tab) {
	if t == nil {
		return
	}
	t.pos.Paged = !t.pos.Paged
	t.jump = true
	t.jumpOffset = 0
	t.chapterJump = true
	t.scroll.X = 0
	t.scroll.Y = 0
	a.record(t)
	a.refresh()
}
func (a *App) setPageZoom(t *Tab, z, x, y float32) {
	if t == nil || t.book == nil {
		return
	}
	prev := t.zoomExact
	if prev <= 0 {
		prev = float32(t.pos.Zoom)
	}
	z = max(50, min(220, z))
	if math.IsNaN(float64(z)) {
		return
	}
	t.zoomExact = z
	t.zoomPending = true
	t.pos.Zoom = int(math.Round(float64(z)))
	t.fitPage = false
	if prev > 0 {
		r := z / prev
		t.scroll.X = max(0, (t.scroll.X+x)*r-x)
		t.scroll.Y = max(0, (t.scroll.Y+y)*r-y)
	}
	a.refresh()
}
func (s Screen) pages(t *Tab, avail float32) {
	c, a := s.c, s.a
	if t.zoomExact <= 0 || int(math.Round(float64(t.zoomExact))) != t.pos.Zoom {
		t.zoomExact = float32(t.pos.Zoom)
	}
	size := t.zoomExact * .01
	dpi := pageDPI(t)
	ratio := t.book.PageRatio
	if ratio <= 0 {
		ratio = 1.414
	}
	if t.pos.Rotation%180 != 0 {
		ratio = 1 / ratio
	}
	// Every page has a stable slot, so loading a page does not jump the scroll.
	// Mixed aspect ratios retain the source proportions within that slot.
	pageW := max(100, min(avail-48, 660)*size)
	if t.fitPage {
		room := s.h - 156
		if !a.full && s.compactReaderToolbar(t) {
			room -= 32
		}
		pageW = min(pageW, max(100, room/ratio))
	}
	pageH := max(100, pageW*ratio)
	step := pageH + 18
	if t.pos.Paged {
		if t.jump {
			t.scroll.Y = t.jumpOffset * pageH
			t.jumpOffset = 0
			t.jump = false
		}
	} else {
		if t.jump || t.pageStep == 0 {
			t.scroll.Y = (float32(t.pos.Page-1) + t.jumpOffset) * step
			t.jumpOffset = 0
			t.jump = false
		} else if t.pageStep != step && !t.zoomPending {
			t.scroll.Y = t.scroll.Y * step / t.pageStep
		}
		t.zoomPending = false

		t.pageStep = step
		page := max(1, min(t.book.Pages, int((t.scroll.Y+min(70, pageH*.15))/step)+1))
		if page != t.pos.Page {
			t.pos.Page = page
			t.pageInput = fmt.Sprint(page)
		}
	}
	sc := ui.ScrollBoth(c.Key(fmt.Sprintf("book-%d-%t", t.ID, t.pos.Paged))).TrackScroll(&t.scroll).Grow(1).Basis(0).Background(s.stage).HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputZoom:
			if ev.Scale > 0 {
				a.setPageZoom(t, t.zoomExact*ev.Scale, ev.X, ev.Y)
			}
			return true
		case ui.InputScroll:
			if ev.Mods&ui.Ctrl != 0 {
				a.setPageZoom(t, t.zoomExact*float32(math.Exp(float64(-ev.DY)*.004)), ev.X, ev.Y)
				return true
			}
		}
		return false
	})
	renderOne := func(p int, w, h float32) {
		im := a.bitmap(t, p, dpi, t.pos.Rotation)
		if im == nil {
			im = a.fallbackBitmap(t, p, dpi, t.pos.Rotation)
		}
		ui.Column(c.Key(fmt.Sprintf("page-slot-%d", p))).Size(w, h).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			if im == nil {
				key := a.pageKey(t, p, dpi, t.pos.Rotation)
				msg := "Rendering page…"
				if t.renderErrors[key] != "" {
					msg = t.renderErrors[key]
				}
				ui.Column(c).Fill().Background(s.paper).AlignItems(ui.Center).Justify(ui.Center).Children(func() { ui.Text(c, msg).Font("Onest").FontSize(13).TextColor(s.mut).MaxWidth(350) })
				return
			}
			iw, ih := im.Size()
			r := float32(ih) / float32(max(1, iw))
			actualW := min(w, h/r)
			s.textPage(t, p, im, actualW, actualW*r)
		})
	}
	sc.Children(func() {
		if t.pos.Paged {
			t.renderFirst, t.renderLast = t.pos.Page, t.pos.Page
			if t.book.Format == "cbz" && t.spread && t.pos.Page < t.book.Pages {
				t.renderLast++
			}
			ui.Column(c).MinWidth(max(avail, pageW+48)).AlignItems(ui.Center).Padding(26, 24).Gap(13).Children(func() {
				if t.book.Format == "cbz" && t.spread && t.pos.Page < t.book.Pages {
					ui.Row(c).Gap(8).Children(func() {
						w := pageW * .5
						h := pageH * .5
						if t.rtl {
							renderOne(t.pos.Page+1, w, h)
							renderOne(t.pos.Page, w, h)
						} else {
							renderOne(t.pos.Page, w, h)
							renderOne(t.pos.Page+1, w, h)
						}
					})
				} else {
					renderOne(t.pos.Page, pageW, pageH)
				}
			})
			return
		}
		// Virtualized stack: only nearby pages allocate images or UI nodes.
		first := max(1, int(t.scroll.Y/step)+1)
		last := min(t.book.Pages, first+max(1, int((s.h-70)/step)+1))
		// Keep the reading cache bounded. Render current, then visible neighbors.
		first = max(1, min(first, t.book.Pages))
		last = max(first, min(last, first+7))
		t.viewCacheLimit = max(4, last-first+2)
		t.renderFirst, t.renderLast = first, last
		if !a.sync {
			a.documentJobs.prune()
		}
		ui.Column(c).MinWidth(max(avail, pageW+48)).AlignItems(ui.Center).Padding(18, 24, 18).Gap(0).Children(func() {
			if first > 1 {
				ui.Column(c).Height(float32(first-1) * step).Shrink(0)
			}
			for p := first; p <= last; p++ {
				p := p
				renderOne(p, pageW, pageH)
				ui.Column(c).Height(18).Shrink(0)
			}
			if last < t.book.Pages {
				ui.Column(c).Height(float32(t.book.Pages-last) * step).Shrink(0)
			}
		})
	})
}
