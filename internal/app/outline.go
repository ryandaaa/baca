package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"slices"
	"strings"
)

type outlineIdentity struct {
	kind string
	id   int64
}

func (s Screen) outline(t *Tab, w float32) {
	c, a := s.c, s.a
	ui.Column(c).Width(w).Shrink(0).Background(s.side).Padding(10, 8).Gap(8).Children(func() {
		ui.Row(c).Gap(4).Children(func() {
			for _, mode := range []string{"Contents", "Bookmarks", "Marks"} {
				mode := mode
				s.button(mode, t.outlineMode == mode, func() {
					if t.outlineMode != mode {
						t.outlineMode = mode
						t.outlineList = ui.ListState{}
					}
				}).Grow(1).Basis(0)
			}
		})
		mode := t.outlineMode
		var marks []reader.Annotation
		if mode == "Marks" || mode == "Bookmarks" {
			for _, m := range a.marks(t) {
				if mode != "Bookmarks" || m.Kind == "bookmark" {
					marks = append(marks, m)
				}
			}
		}
		pages := 0
		var bookmarks []int
		if mode == "Bookmarks" {
			bookmarks = slices.Clone(t.pos.Bookmarks)
		}
		export := mode == "Marks" && len(marks) > 0 && t.book.Format == "pdf"
		if mode == "Bookmarks" {
			pages = len(bookmarks)
		} else if mode != "Marks" {
			if len(t.book.Outline) > 0 {
				pages = len(t.book.Outline)
			} else {
				pages = t.book.Pages
			}
		}
		count := len(marks) + pages
		if export {
			count++
		}
		t.outlineList.Key = func(i int) any {
			if i < len(marks) {
				return outlineIdentity{"mark", marks[i].ID}
			}
			if mode == "Bookmarks" {
				return outlineIdentity{"page", int64(bookmarks[i-len(marks)])}
			}
			if export && i == count-1 {
				return outlineIdentity{"export", 0}
			}
			return outlineIdentity{"contents", int64(i)}
		}
		ui.List(c.Key(fmt.Sprintf("outline-%d-%s", t.ID, mode)), &t.outlineList, count, func(i int) {
			if i < len(marks) {
				m := marks[i]
				ui.Row(c.Key(fmt.Sprintf("annot-%d", m.ID))).Height(54).Radius(7).Gap(4).AlignItems(ui.Center).Padding(6).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Cursor(ui.CursorPointer).Focusable().Label("Go to " + m.Quote).OnClick(func() { a.jumpToMark(t, m) }).Children(func() {
						s.text(strings.Join(strings.Fields(m.Quote), " "), 12)
						s.mutText(fmt.Sprintf("Page %d", m.Page), 11)
					})
					s.icon("Remove mark "+fmt.Sprint(m.ID), "x", false, func() { a.removeAnnotation(t, m.ID) })
				})
				return
			}
			if export && i == count-1 {
				s.menuItem("Export annotated PDF", false, func() { a.exportAnnotations(t) })
				return
			}
			j := i - len(marks)
			var item reader.OutlineItem
			if mode == "Bookmarks" {
				page := bookmarks[j]
				item = reader.OutlineItem{Title: t.book.Location(page), Page: page}
			} else if len(t.book.Outline) > 0 {
				item = t.book.Outline[j]
			} else {
				page := j + 1
				item = reader.OutlineItem{Title: t.book.Location(page), Page: page}
			}
			page := item.Page
			r := ui.Row(c.Key(fmt.Sprintf("outline-%d-%d", page, i))).Height(37).Radius(9).Padding(0, 9).Gap(6).AlignItems(ui.Center).Label(item.Title).Focusable().Cursor(ui.CursorPointer).OnClick(func() { a.page(t, page); c.Invalidate() })
			if page == t.pos.Page {
				r.Background(s.sel)
			} else if r.Hovered() {
				r.Background(s.roll)
			}
			r.Children(func() {
				if item.Depth > 0 {
					ui.Column(c).Width(float32(min(item.Depth, 5)) * 10)
				}
				s.text(item.Title, 12).Grow(1).Basis(0)
				s.mutText(fmt.Sprint(page), 11)
			})
		}).Grow(1).Basis(0)
	})
	s.lineV()
}
