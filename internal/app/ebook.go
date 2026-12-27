package app

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
)

// A chapter may contain thousands of paragraphs. Virtualizing only whole
// chapters still builds all of those blocks every frame. The plan indexes
// headers, individual blocks and trailing space as separate list rows.
const (
	ebookHeader = -1
	ebookFooter = -2
)

type ebookPart struct{ chapter, block int }
type ebookPlan struct {
	rows   []ebookPart
	starts []int
}

func makeEbookPlan(book *reader.Book) *ebookPlan {
	p := &ebookPlan{starts: make([]int, 0, len(book.Chapters)+1)}
	for i, ch := range book.Chapters {
		p.starts = append(p.starts, len(p.rows))
		p.rows = append(p.rows, ebookPart{i, ebookHeader})
		for j, block := range ch.Blocks {
			if block.Kind == "heading" && block.Text == ch.Title {
				continue
			}
			p.rows = append(p.rows, ebookPart{i, j})
		}
		p.rows = append(p.rows, ebookPart{i, ebookFooter})
	}
	p.starts = append(p.starts, len(p.rows))
	return p
}

func (s Screen) ebook(t *Tab, avail float32) {
	c := s.c
	if t.ebookPlan == nil {
		t.ebookPlan = makeEbookPlan(t.book)
	}
	p := t.ebookPlan
	if len(p.rows) == 0 {
		return
	}
	measure := min(float32(t.pos.Measure), max(270, avail*.86))
	start, end := 0, len(p.rows)
	chapter := max(0, min(len(p.starts)-2, t.pos.Page-1))
	if t.pos.Paged {
		start, end = p.starts[chapter], p.starts[chapter+1]
	}
	jumped := t.chapterJump
	if jumped {
		target := p.starts[chapter] + max(0, min(t.pos.EpubBlock, p.starts[chapter+1]-p.starts[chapter]-1))
		t.ebookJumpTarget = target
		t.ebookJumpHeld = true
		// Old versions stored a pixel offset in paged EPUB mode. The new
		// block anchor is precise and survives size changes; for a legacy
		// position use its pixel offset as a best-effort initial place.
		legacy := !t.ebookPlaced && t.pos.Paged && t.pos.EpubBlock == 0 && t.scroll.Y > 0
		if !legacy {
			t.chapterList.ScrollTo(target-start, ui.Start)
		}
		t.chapterJump = false
	}
	t.ebookPlaced = true
	t.ebookEpoch++
	for key, epoch := range t.imageWanted {
		if t.ebookEpoch-epoch > 4 {
			delete(t.imageWanted, key)
		}
	}
	// Stable global row IDs avoid losing a paragraph when its chapter
	// changes between continuous and single-chapter mode.
	t.chapterList.Key = func(i int) any { return start + i }
	ui.List(c.Key(fmt.Sprintf("ebook-blocks-%d-%t", t.ID, t.pos.Paged)), &t.chapterList, end-start, func(i int) {
		row := p.rows[start+i]
		ch := t.book.Chapters[row.chapter]
		switch row.block {
		case ebookHeader:
			ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(48, 0, 18).Children(func() {
				ui.Column(c).Width(measure).Gap(18).Children(func() {
					s.mutText(fmt.Sprintf("Chapter %d", row.chapter+1), 13)
					ui.Text(c, ch.Title).Font("Onest Bold").FontSize(float32(t.pos.Font)*1.85).TextColor(s.ink).LineHeight(1.14).Margin(0, 0, 15)
				})
			})
		case ebookFooter:
			ui.Column(c).Height(46)
		default:
			block := ch.Blocks[row.block]
			ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(0, 0, 18).Children(func() {
				if block.Kind == "image" {
					if bm := s.a.ebookImage(t, block.Image); bm != nil {
						iw, ih := bm.Size()
						width := min(measure, float32(iw))
						ui.Image(c, bm).Size(width, width*float32(ih)/float32(max(1, iw))).Label("Book image")
					} else if !t.imageErrors[block.Image] {
						w, h := min(measure, float32(320)), float32(160)
						if size := t.imageGeometry[block.Image]; size.w > 0 && size.h > 0 {
							w = min(measure, float32(size.w))
							h = w * float32(size.h) / float32(size.w)
						}
						ui.Column(c).Size(w, h).Background(s.roll).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							s.mutText("Loading image…", 12)
						})
					}
					return
				}
				text := ui.Text(c, block.Text).Width(measure).Font("Onest").FontSize(float32(t.pos.Font)).TextColor(s.ink).LineHeight(t.pos.Line).Selectable()
				if block.Kind == "heading" {
					text.Font("Onest Bold").FontSize(float32(t.pos.Font) * 1.35)
				}
			})
		}
	}).Grow(1).Basis(0).TrackScroll(&t.scroll).Background(s.paper).HandleInput(func(ev ui.InputEvent) bool { return s.ebookPinch(t, ev) })
	if first, last := t.chapterList.Visible(); !jumped && first >= 0 && last >= first && start+first < end {
		i := start + first
		// The last short chapter may not be able to align at the top
		// because a scroll container clamps at its end. Keep an explicit
		// navigation target if it is visible, rather than reporting an
		// earlier chapter. Natural scrolling away clears that hold.
		if t.chapterList.AtEnd() {
			if t.ebookJumpHeld && t.ebookJumpTarget >= i && t.ebookJumpTarget <= start+last {
				i = t.ebookJumpTarget
			} else {
				t.ebookJumpHeld = false
				i = min(end-1, start+last)
			}
		} else {
			t.ebookJumpHeld = false
		}
		row := p.rows[i]
		t.pos.Page = row.chapter + 1
		t.pos.EpubBlock = i - p.starts[row.chapter]
		t.pageInput = fmt.Sprint(t.pos.Page)
	}
}

func (s Screen) ebookPinch(t *Tab, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputZoom || ev.Scale <= 0 {
		return false
	}
	if t.fontZoomExact <= 0 || int(t.fontZoomExact+.5) != t.pos.Font {
		t.fontZoomExact = float32(t.pos.Font)
	}
	t.fontZoomExact = max(13, min(32, t.fontZoomExact*ev.Scale))
	t.pos.Font = int(t.fontZoomExact + .5)
	s.a.refresh()
	return true
}

type ebookImageSize struct{ w, h int }

func (a *App) ebookImage(t *Tab, key string) *ui.Bitmap {
	if t.imageCache == nil {
		t.imageCache = map[string]*ui.Bitmap{}
	}
	if t.imageLoading == nil {
		t.imageLoading = map[string]bool{}
	}
	if t.imageErrors == nil {
		t.imageErrors = map[string]bool{}
	}
	if t.imageWanted == nil {
		t.imageWanted = map[string]uint64{}
	}
	if t.imageGeometry == nil {
		t.imageGeometry = map[string]ebookImageSize{}
	}
	t.imageWanted[key] = t.ebookEpoch
	if bm := t.imageCache[key]; bm != nil {
		for i, k := range t.imageOrder {
			if k == key {
				copy(t.imageOrder[i:], t.imageOrder[i+1:])
				t.imageOrder[len(t.imageOrder)-1] = key
				break
			}
		}
		return bm
	}
	if t.imageLoading[key] || t.imageErrors[key] || len(t.imageLoading) >= 4 {
		return nil
	}
	t.imageLoading[key] = true
	book := t.book
	a.scheduleDocument(t, jobEbookImage, func() bool {
		epoch, ok := t.imageWanted[key]
		return a.current() == t && ok && t.ebookEpoch-epoch <= 2
	}, func() { delete(t.imageLoading, key) }, func(ctx context.Context) func() {
		raw, e := book.ReadEntryContext(ctx, key, reader.MaxEntry)
		var bm *ui.Bitmap
		if e == nil {
			var imErr error
			im, imErr := reader.CheckedImage(raw)
			if imErr == nil && ctx.Err() == nil {
				bm = ui.NewBitmap(im)
			}
		}
		return func() {
			if !a.alive(t) {
				return
			}
			delete(t.imageLoading, key)
			if ctx.Err() != nil {
				a.refresh()
				return
			}
			if bm != nil {
				w, h := bm.Size()
				t.imageGeometry[key] = ebookImageSize{w, h}
				t.imageCache[key] = bm
				t.imageOrder = append(t.imageOrder, key)
				// LRU instead of a permanent 12-image ceiling: later chapters'
				// pictures can always load, while decoded memory remains bounded.
				for len(t.imageOrder) > 16 {
					evictEbookImage(t)
				}
				a.trimImages()
			} else {
				if len(t.imageErrors) >= 128 {
					for k := range t.imageErrors {
						delete(t.imageErrors, k)
						break
					}
				}
				t.imageErrors[key] = true
			}
			a.refresh()
		}
	})
	return t.imageCache[key]
}
