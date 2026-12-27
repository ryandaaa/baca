package app

import (
	"fmt"
	"github.com/ryandaaa/baca/internal/reader"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type Result struct {
	ID, Group, Title, Detail, Format, Icon, Command, Path, Match string
	Tab                                                          *Tab
	Page                                                         int
	Run                                                          func()
}

func (a *App) results() []Result {
	key := fmt.Sprintf("%d:%d:%s:%s", a.resultEpoch, a.active, a.category, a.query)
	if a.resultCacheKey == key {
		return a.resultCache
	}
	a.resultCacheKey = key
	hits, async := a.searchPassageResults()
	a.resultCache = a.computeResultsWith(hits, async)
	a.resultVersion++
	if id := a.passageSearch.preserveID; id != "" {
		for i, result := range a.resultCache {
			if result.ID == id {
				a.choice = i
				a.paletteReveal = true
				break
			}
		}
		a.passageSearch.preserveID = ""
	}
	return a.resultCache
}
func (a *App) computeResults() []Result { return a.computeResultsWith(nil, false) }
func (a *App) computeResultsWith(hits []passageHit, async bool) []Result {
	q := strings.TrimSpace(a.query)
	cat := a.category
	if strings.HasPrefix(q, ">") {
		cat = "Commands"
		q = strings.TrimSpace(q[1:])
	}
	if strings.HasPrefix(q, "#") {
		if t := a.current(); t != nil && t.book != nil {
			n, e := strconv.Atoi(strings.TrimSpace(q[1:]))
			if e == nil && n >= 1 && n <= t.book.Pages {
				return []Result{{ID: "page:" + fmt.Sprint(n), Group: "Go to page", Title: t.book.Location(n), Detail: t.pos.Title, Tab: t, Page: n, Format: t.pos.Format, Icon: "list"}}
			}
			return nil
		}
	}
	low := strings.ToLower(q)
	match := func(s string) bool { return low == "" || strings.Contains(strings.ToLower(s), low) }
	var r []Result
	add := func(x Result) {
		if len(r) < 250 {
			r = append(r, x)
		}
	}
	if cat == "All" || cat == "Books" {
		for _, t := range a.tabs {
			if t.book != nil && match(t.pos.Title+" "+t.pos.Author) {
				add(Result{ID: fmt.Sprintf("tab:%d", t.ID), Group: "Open tabs", Title: t.pos.Title, Detail: locationDetail(t, t.pos.Page), Format: t.pos.Format, Icon: "list", Tab: t, Page: t.pos.Page})
			}
		}
	}
	if (cat == "All" || cat == "Passages") && low != "" {
		addHit := func(t *Tab, page int, title string) {
			add(Result{ID: fmt.Sprintf("pass:%d:%d", t.ID, page-1), Group: t.pos.Title, Title: title, Detail: locationDetail(t, page), Format: t.pos.Format, Icon: "search", Tab: t, Page: page, Match: q})
		}
		if async {
			for _, hit := range hits {
				if len(r) >= 250 {
					break
				}
				for _, t := range a.tabs {
					if t.ID == hit.tabID && t.book != nil {
						addHit(t, hit.page, hit.title)
						break
					}
				}
			}
		} else {
			for _, t := range a.tabs {
				if t.book == nil {
					continue
				}
				for i, p := range t.passages {
					if len(r) >= 250 {
						break
					}
					if title := p.snippet(low); title != "" {
						addHit(t, i+1, title)
					}
				}
			}
		}
	}

	if cat == "Bookmarks" || cat == "All" {
		// Bookmarks survive closing tabs and reopening the application.
		for _, path := range slices.Sorted(maps.Keys(a.Annotations)) {
			if len(r) >= 250 {
				break
			}
			title := reader.TitleFor(path)
			for _, m := range a.Annotations[path] {
				if len(r) >= 250 {
					break
				}
				m := m
				if m.Kind != "bookmark" || len(m.Boxes) == 0 || !match(m.Quote+" "+title) {
					continue
				}
				t := a.find(path)
				if t != nil && t.book != nil && t.book.Fingerprint != m.Fingerprint {
					continue
				}
				add(Result{ID: fmt.Sprintf("annotation:%s:%d", path, m.ID), Group: "Bookmarks", Title: strings.Join(strings.Fields(m.Quote), " "), Detail: title, Format: strings.ToUpper(reader.Extension(path)), Icon: "bookmark", Tab: t, Page: m.Page, Path: path, Run: func() {
					a.open(path)
					if t := a.find(path); t != nil {
						if t.book != nil {
							a.jumpToMark(t, m)
						} else {
							t.pos.Page = m.Page
							t.pos.PageOffset = m.Boxes[0].Y0 / max(1, m.Height)
						}
					}
				}})
			}
		}

		for _, p := range a.Recent {
			if len(r) >= 250 {
				break
			}
			for _, page := range p.Bookmarks {
				if len(r) >= 250 {
					break
				}
				p, page := p, page
				if !match(p.Title + " " + fmt.Sprint(page)) {
					continue
				}
				t := a.find(p.Path)
				title := fmt.Sprintf("Page %d", page)
				if t != nil && t.book != nil {
					title = t.book.Location(page)
				}
				add(Result{ID: "mark:" + p.Path + "\x00" + fmt.Sprint(page), Group: "Bookmarks", Title: title, Detail: p.Title, Format: p.Format, Icon: "bookmark", Tab: t, Path: p.Path, Page: page, Run: func() {
					a.open(p.Path)
					if t := a.find(p.Path); t != nil {
						if t.book != nil {
							a.page(t, page)
						} else {
							t.pos.Page = page
						}
					}
				}})
			}
		}
	}
	if cat == "Commands" || cat == "All" {
		t := a.current()
		cmd := func(id, title, detail, icon string, run func()) {
			if match(title + " " + detail) {
				add(Result{ID: "cmd:" + id, Group: "Quick actions", Title: title, Detail: detail, Icon: icon, Command: id, Tab: t, Page: pageOf(t), Run: run})
			}
		}
		cmd("open", "Open file", "Ctrl O", "folder", func() { a.choose(false) })
		cmd("folder", "Open folder", "Ctrl Shift O", "folder", func() { a.choose(true) })
		cmd("search", "Search inside books", "Ctrl F", "search", func() { a.togglePalette("Passages") })
		if t == nil {
			for _, tab := range a.tabs {
				if tab.book != nil {
					t = tab
					break
				}
			}
		}
		if t != nil && t.book != nil {
			cmd("goto", "Go to page", "#", "list", func() { a.focus(t); a.togglePalette("All"); a.query = "#" })
			cmd("bookmark", "Bookmark selection", "Ctrl B", "bookmark", func() {
				if t.book.PDF != "" {
					a.addAnnotation(t, "bookmark")
				} else {
					a.mark(t, t.pos.Page)
				}
			})
			if t.book.Reflow() {
				cmd("font+", "Increase font size", "", "plus", func() { t.pos.Font = min(32, t.pos.Font+2); a.record(t) })
				cmd("font-", "Decrease font size", "", "minus", func() { t.pos.Font = max(13, t.pos.Font-2); a.record(t) })
			} else {
				cmd("rotate", "Rotate clockwise", "", "refresh-cw", func() { t.pos.Rotation = (t.pos.Rotation + 90) % 360; a.record(t) })
				cmd("fit", "Fit page", "", "maximize", func() { t.pos.Zoom = 100; t.fitPage = true; a.record(t) })
				cmd("zoom+", "Zoom in", "", "plus", func() { t.pos.Zoom = min(220, t.pos.Zoom+10); t.fitPage = false; a.record(t) })
			}
		}
		cmd("theme", "Toggle theme", "", "moon", func() { a.Dark = !a.Dark; a.save() })
		cmd("fullscreen", "Fullscreen", "F11", "maximize", a.fullscreen)
	}
	if cat == "All" || cat == "Books" {
		for _, p := range a.Recent {
			p := p
			if a.find(p.Path) == nil && match(p.Title+" "+p.Author) {
				add(Result{ID: "recent:" + p.Path, Group: "Recent", Title: p.Title, Detail: fmt.Sprintf("Page %d", p.Page), Format: p.Format, Icon: "clock-arrow-left", Page: p.Page, Path: p.Path, Run: func() { a.open(p.Path) }})
			}
		}
	}
	return r
}

type paletteRow struct {
	Result int
	Label  string
	Rank   int
}

func (a *App) groupedPaletteRows(res []Result) []paletteRow {
	if a.paletteRowsVersion == a.resultVersion {
		return a.paletteRows
	}
	a.paletteRowsVersion = a.resultVersion
	a.paletteRows = make([]paletteRow, 0, len(res)+8)
	a.paletteRowForResult = make([]int, 0, len(res))
	group := ""
	for i, r := range res {
		if i == 0 || group != r.Group {
			group = r.Group
			a.paletteRows = append(a.paletteRows, paletteRow{Result: -1, Label: group, Rank: i})
		}
		a.paletteRowForResult = append(a.paletteRowForResult, len(a.paletteRows))
		a.paletteRows = append(a.paletteRows, paletteRow{Result: i, Label: r.ID, Rank: i})
	}
	return a.paletteRows
}

func (a *App) clearPreview() {
	hadPreview := a.previewTab != nil
	a.previewTab = nil
	a.previewKey = ""
	a.previewPage = 0
	a.previewSlider = 0
	if hadPreview {
		a.documentJobs.prune()
		a.trimImages()
	}
}
func (a *App) releasePalette() {
	a.cancelPassageSearch()
	a.passageSearch.readyKey = ""
	a.passageSearch.hits = nil
	a.resultCacheKey = ""
	a.resultCache = nil
	a.paletteRows = nil
	a.paletteRowForResult = nil
	a.paletteList = ui.ListState{}
	a.paletteReveal = false
	a.clearPreview()
}

func (a *App) selectResult(r Result) {
	a.previewTab = r.Tab
	if r.ID != a.previewKey {
		a.previewKey = r.ID
		a.previewPage = r.Page
		a.previewSlider = float64(r.Page)
	}
}
func (a *App) execute(r Result) {
	a.palette = false
	if r.Command != "" && r.Run != nil {
		r.Run()
		a.refresh()
		return
	}
	if strings.HasPrefix(r.ID, "annotation:") && r.Run != nil && a.previewPage == r.Page {
		r.Run()
	} else if r.Tab != nil && a.alive(r.Tab) {
		a.focus(r.Tab)
		a.page(r.Tab, max(1, a.previewPage))
	} else if r.Run != nil {
		r.Run()
	}
	a.refresh()
}
func (s Screen) palette() {
	a, c := s.a, s.c
	ui.DialogBase(c, &a.palette, func(back, panel ui.Element) {
		back.Background(ui.RGBA(48, 59, 74, .35))
		if a.Dark {
			back.Background(ui.RGBA(0, 0, 0, .58))
		}
		pw, ph := min(float32(970), s.w-48), min(float32(668), s.h-54)
		panel.Label("Command palette").Width(pw).Height(ph).Radius(22).Background(s.paper).Clip().Shadow(0, 20, 48, 0, ui.RGBA(0, 0, 0, .22))
		if !a.sync && !a.paletteStart.IsZero() {
			f := min(float32(1), float32(time.Since(a.paletteStart).Milliseconds())/150)
			panel.Opacity(f).Scale(.98+.02*f, .98+.02*f)
			if f < 1 {
				c.After(16 * time.Millisecond)
			}
		}
		res := a.results()
		if c.Shortcut(0, ui.KeyEscape) || c.Shortcut(ui.Ctrl, ui.KeyK) {
			a.palette = false
			return
		}
		ui.Row(c).Height(72).Shrink(0).Gap(14).Padding(0, 24).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["search"]).Size(23, 23).TextColor(s.ink)
			in := ui.TextInput(c.Key("palette-query"), &a.query).Font("Onest").FontSize(21).Grow(1).Basis(0).Height(48).BorderWidth(0).Background(s.paper).TextColor(s.ink).Placeholder("Search books, passages or commands").PlaceholderColor(s.mut).Label("Search books, passages or commands").AutoFocus()
			if in.Changed() {
				a.choice = 0
				a.choiceTouched = false
				a.previewKey = ""
				a.paletteList.ScrollTo(0, ui.Start)
				res = a.results()
			}
			if len(res) > 0 {
				if c.Shortcut(0, ui.KeyDown) {
					a.choice = (a.choice + 1) % len(res)
					a.choiceTouched = true
					a.paletteReveal = true
				}
				if c.Shortcut(0, ui.KeyUp) {
					a.choice = (a.choice + len(res) - 1) % len(res)
					a.choiceTouched = true
					a.paletteReveal = true
				}
				a.choice = max(0, min(a.choice, len(res)-1))
				a.selectResult(res[a.choice])
				if t := res[a.choice].Tab; t != nil && t.book != nil {
					if c.Shortcut(ui.Alt, ui.KeyLeft) {
						a.previewPage = max(1, a.previewPage-1)
						a.previewSlider = float64(a.previewPage)
					}
					if c.Shortcut(ui.Alt, ui.KeyRight) {
						a.previewPage = min(t.book.Pages, a.previewPage+1)
						a.previewSlider = float64(a.previewPage)
					}
				}
			}
			in.OnSubmit(func() {
				if len(res) > 0 {
					a.execute(res[max(0, min(a.choice, len(res)-1))])
				}
			})
			if a.query != "" {
				s.icon("Clear search", "x", false, func() {
					a.query = ""
					a.choice = 0
					a.choiceTouched = false
					a.previewKey = ""
					a.paletteList.ScrollTo(0, ui.Start)
				})
			}
			s.icon("Close command palette", "x", false, func() { a.palette = false })
		})
		ui.Row(c).Height(55).Shrink(0).Gap(4).Padding(0, 20).AlignItems(ui.Center).Children(func() {
			for _, cat := range []string{"All", "Books", "Passages", "Bookmarks", "Commands"} {
				cat := cat
				s.button(cat, a.category == cat, func() {
					a.category = cat
					a.choice = 0
					a.choiceTouched = false
					a.previewKey = ""
					a.paletteList.ScrollTo(0, ui.Start)
				}).Height(32)
			}
		})
		s.lineH()
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			lw := pw * .538
			ui.Column(c).Width(lw).Shrink(0).Padding(10, 14).Children(func() {
				if len(res) == 0 {
					msg := "No matches"
					if a.passageSearchPending() {
						msg = "Searching open books…"
					} else if a.category == "Passages" && a.query == "" {
						msg = "Search text in open books"
					} else if a.category == "Passages" {
						for _, t := range a.tabs {
							if !t.indexDone && t.book != nil {
								msg = "Indexing open books…"
								break
							}
						}
					}
					ui.Column(c).Padding(12).Children(func() { s.mutText(msg, 14) })
				} else {
					rows := a.groupedPaletteRows(res)
					if a.paletteReveal {
						a.paletteList.ScrollIntoView(a.paletteRowForResult[a.choice])
						a.paletteReveal = false
					}
					a.paletteList.Key = func(i int) any { return rows[i] }
					ui.List(c.Key("palette-results"), &a.paletteList, len(rows), func(rowIndex int) {
						entry := rows[rowIndex]
						if entry.Result < 0 {
							ui.Row(c).Height(32).Padding(0, 13).AlignItems(ui.Center).Children(func() { s.mutText(entry.Label, 12) })
							return
						}
						i := entry.Result
						r := res[i]
						selected := i == a.choice
						row := ui.Row(c.Key("result:"+r.ID)).Height(56).Radius(11).Padding(0, 13).AlignItems(ui.Center).Gap(13).Label("Result " + r.Title).Focusable().Cursor(ui.CursorPointer).OnClick(func() { a.choice = i; a.choiceTouched = true; a.selectResult(r); c.Invalidate() })
						if selected {
							row.Background(s.roll)
						} else if row.Hovered() {
							row.Background(s.base)
						}
						if row.DoubleClicked() {
							a.choice = i
							a.choiceTouched = true
							a.selectResult(r)
							a.execute(r)
						}
						row.Children(func() {
							if im := icons[r.Icon]; im != nil {
								ui.Icon(c, im).Size(17, 17).TextColor(s.mut)
							}
							ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
								if r.Match != "" {
									s.highlight(r.Title, r.Match, 14).SingleLine().Ellipsis("…")
								} else if selected {
									s.bold(r.Title, 14)
								} else {
									s.text(r.Title, 14)
								}
								if r.Detail != "" && r.Command == "" {
									s.mutText(r.Detail, 12)
								}
							})
							if r.Format != "" {
								s.mutText(r.Format, 12)
							} else if r.Detail != "" && r.Command != "" {
								s.mutText(r.Detail, 11)
							}
						})
					}).Grow(1).Basis(0).Scrollbars(false)
				}
			})
			s.lineV()
			ui.Column(c).Grow(1).Basis(0).Background(s.stage).Padding(20, 20, 0).Gap(8).Children(func() {
				if len(res) > 0 {
					r := res[max(0, min(a.choice, len(res)-1))]
					a.selectResult(r)
					s.preview(r, pw-lw-42, ph-280)
				} else {
					a.clearPreview()
					ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Children(func() { s.mutText("Select a result", 13) })
				}
			})
		})
		s.lineH()
		ui.Row(c).Height(62).Shrink(0).AlignItems(ui.Center).Padding(0, 22).Gap(7).Children(func() {
			s.mutText("↑  ↓  Select", 12)
			if pw > 700 {
				s.mutText("Alt  ←  →  Preview", 12)
				s.mutText(">  Commands", 12)
			}
			ui.Row(c).Grow(1)
			if len(res) > 0 {
				r := res[max(0, min(a.choice, len(res)-1))]
				label := "Open page  ↵"
				if r.Command != "" {
					label = "Run command  ↵"
				} else if r.Tab != nil && r.Tab.book != nil && r.Tab.book.Reflow() {
					label = "Open chapter  ↵"
				}
				s.button(label, true, func() { a.execute(r) })
			}
		})
	})
}
func (s Screen) preview(r Result, width, height float32) {
	a, c := s.a, s.c
	t := r.Tab
	if t == nil || t.book == nil {
		ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Start).Justify(ui.Start).Padding(12, 0).Gap(12).Children(func() {
			s.bold(r.Title, 20)
			if r.Detail != "" {
				s.mutText(r.Detail, 13)
			}
		})
		return
	}
	p := max(1, min(a.previewPage, t.book.Pages))
	rot := t.pos.Rotation
	if r.Command == "rotate" {
		rot = (rot + 90) % 360
	}
	ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.Center).Clip().Children(func() {
		if t.book.Reflow() {
			ch := t.book.Chapters[p-1]
			font := t.pos.Font
			if r.Command == "font+" {
				font = min(32, font+2)
			}
			if r.Command == "font-" {
				font = max(13, font-2)
			}
			ui.Column(c).Width(width).Height(max(120, height)).Padding(22).Gap(14).Background(s.paper).Radius(3).Clip().Shadow(0, 6, 16, 0, ui.RGBA(0, 0, 0, .08)).Children(func() {
				s.mutText(t.pos.Title, 12)
				ui.Text(c, ch.Title).Font("Onest Bold").FontSize(23).TextColor(s.ink)
				text := truncateUTF8(ch.Text, 2800)
				if r.Match != "" && p <= len(t.passages) {
					if excerpt := t.passages[p-1].snippet(strings.ToLower(r.Match)); excerpt != "" {
						text = truncateUTF8(excerpt+"\n\n"+text, 2800)
					}
				}
				s.highlight(text, r.Match, float32(font)*.78).LineHeight(1.6)
			})
		} else {
			im := a.bitmap(t, p, 110, rot)
			if im != nil {
				iw, ih := im.Size()
				ratio := float32(ih) / float32(max(iw, 1))
				w := min(width-18, height/ratio)
				ui.Image(c, im).Size(w, w*ratio).Background(ui.Hex("#ffffff")).Shadow(0, 6, 16, 0, ui.RGBA(0, 0, 0, .14)).Label("Live page preview")
			} else {
				s.mutText("Rendering preview…", 13)
			}
		}
	})
	if r.Match != "" && !t.book.Reflow() {
		s.highlight(r.Title, r.Match, 12).MaxHeight(54).Clip().Background(s.paper).Padding(8).Radius(7)
	}
	if r.Command == "rotate" {
		s.mutText(fmt.Sprintf("%d°  →  %d°", t.pos.Rotation, rot), 13)
	}
	if r.Command == "font+" || r.Command == "font-" {
		next := t.pos.Font + 2
		if r.Command == "font-" {
			next = t.pos.Font - 2
		}
		s.mutText(fmt.Sprintf("%d px  →  %d px", t.pos.Font, max(13, min(32, next))), 13)
	}
	ui.Row(c).Height(50).AlignItems(ui.Center).Gap(8).Children(func() {
		s.icon("Previous preview", "chevron-left", false, func() { a.previewPage = max(1, p-1); a.previewSlider = float64(a.previewPage) })
		s.text(fmt.Sprintf("%d of %d", p, t.book.Pages), 12)
		slider := ui.SliderBase(c.Key("preview-ruler"), &a.previewSlider, 1, float64(max(2, t.book.Pages))).Step(1).Height(24).PaddingX(3).Grow(1).Basis(0).Label("Preview page ruler").Draw(func(p *ui.Painter, r ui.Rect) {
			for i := 0; i <= 40; i++ {
				x := r.X + 3 + (r.W-6)*float32(i)/40
				h := float32(6)
				if i%5 == 0 {
					h = 12
				}
				p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: 1, H: h}, s.mut.Mix(s.stage, .45), 0)
			}
			x := r.X + 3 + (r.W-6)*float32((a.previewSlider-1)/float64(max(1, t.book.Pages-1)))
			p.Fill(ui.Rect{X: x - 2, Y: r.Y + 2, W: 4, H: r.H - 4}, s.ink, 2)
		})
		if slider.Changed() {
			a.previewPage = min(t.book.Pages, max(1, int(a.previewSlider+.5)))
		}
		s.icon("Next preview", "chevron-right", false, func() { a.previewPage = min(t.book.Pages, p+1); a.previewSlider = float64(a.previewPage) })
		s.icon("Bookmark preview", "bookmark", slices.Contains(t.pos.Bookmarks, p), func() { a.mark(t, p) })
	})
}

func locationDetail(t *Tab, page int) string {
	label := fmt.Sprintf("%s %d", positionName(t.pos.Format), page)
	loc := t.book.Location(page)
	if loc != label {
		return label + "    " + loc
	}
	return label
}
func (s Screen) highlight(text, query string, size float32) ui.Element {
	if query == "" {
		return ui.Text(s.c, text).Font("Onest").FontSize(size).TextColor(s.ink)
	}
	p := newPassage(text)
	q := strings.ToLower(query)
	var spans []ui.Span
	foldedOffset, originalOffset := 0, 0
	for len(spans) < 160 {
		idx := strings.Index(p.folded[foldedOffset:], q)
		if idx < 0 {
			break
		}
		idx += foldedOffset
		end := idx + len(q)
		lo, hi := p.mapFoldedOffset(idx), p.mapFoldedOffset(end)
		if lo > originalOffset {
			spans = append(spans, ui.Span{Text: text[originalOffset:lo]})
		}
		spans = append(spans, ui.Span{Text: text[lo:hi], Background: ui.Hex("#ffe6a1"), Color: ui.Hex("#302916"), Radius: 2})
		foldedOffset, originalOffset = end, hi
	}
	if originalOffset < len(text) {
		spans = append(spans, ui.Span{Text: text[originalOffset:]})
	}

	return ui.RichText(s.c, spans...).Font("Onest").FontSize(size).TextColor(s.ink)
}

func truncateUTF8(text string, n int) string {
	if len(text) <= n {
		return text
	}
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}
