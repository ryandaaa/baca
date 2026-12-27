package app

import (
	"fmt"
	"github.com/ryandaaa/baca/internal/reader"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type Screen struct {
	a                                                   *App
	c                                                   *ui.Context
	base, paper, side, stage, ink, mut, line, sel, roll ui.Color
	w, h, sw                                            float32
}

func (a *App) view(c *ui.Context) {
	c.SetZoom(float32(a.UIScale) / 100)
	w, h := c.Size()
	s := Screen{a: a, c: c, w: w, h: h, base: ui.Hex("#f8fafc"), paper: ui.Hex("#ffffff"), side: ui.Hex("#eef2f6"), stage: ui.Hex("#e9eef4"), ink: ui.Hex("#182232"), mut: ui.Hex("#58677b"), line: ui.Hex("#dfe5ed"), sel: ui.Hex("#e6e8eb"), roll: ui.Hex("#e9eff6")}
	if a.Dark {
		s.base, s.paper, s.side, s.stage, s.ink, s.mut, s.line, s.sel, s.roll = ui.Hex("#151b23"), ui.Hex("#202731"), ui.Hex("#19212b"), ui.Hex("#10151b"), ui.Hex("#ecf1f6"), ui.Hex("#b1bfd0"), ui.Hex("#333f4e"), ui.Hex("#35383c"), ui.Hex("#2b3643")
	}
	s.applyCanvas()
	s.syncChrome()
	th := *ui.LightTheme()
	if a.Dark {
		th = *ui.DarkTheme()
	}
	th.Accent = s.ink
	th.AccentText = s.base
	th.Focus = s.mut
	th.Surface = s.roll
	th.Text = s.ink
	th.TextMuted = s.mut
	th.Border = s.line
	c.SetTheme(&th)
	if a.settings && c.Shortcut(0, ui.KeyEscape) {
		a.settings = false
	}
	if !a.palette && !a.settings {
		s.shortcuts()
	}
	target := min(a.Sidebar, max(150, w-350))
	if a.full || a.Collapsed || a.settings {
		target = 0
	}
	s.sw = target
	root := ui.Row(c.Key("main-layout")).Fill().Background(s.base).AlignItems(ui.Stretch)
	if !a.sync && !a.full && !a.settings && !a.sidebarDrag {
		s.sw = root.Animate("sidebar-width", target, 180*time.Millisecond)
	}
	if a.palette {
		root.Blur(4)
	}
	root.Children(func() {
		if s.sw > 0 {
			s.explorer()
		}
		ui.Column(c).Grow(1).Basis(0).Clip().Children(func() {
			if !a.full && !a.settings {
				s.tabbar()
			}
			if a.settings {
				s.settings()
			} else if t := a.current(); t != nil {
				s.reader(t)
			} else {
				s.home()
			}
			if a.message != "" {
				ui.Row(c).Height(34).Background(s.roll).Padding(12, 0).AlignItems(ui.Center).Children(func() { s.text(a.message, 12).Grow(1); s.icon("Dismiss notice", "x", false, func() { a.message = "" }) })
			}
		})
	})
	if s.sw > 0 && !a.palette && !a.full && !a.settings {
		grip := ui.Row(c.Key("grip")).Absolute().Top(0).Bottom(0).Left(s.sw - 3).Width(7).Label("Resize Explorer").Role(ui.RoleSplitter).Focusable().Cursor(ui.CursorResizeEW)
		if grip.Hovered() || grip.Pressed() {
			grip.Background(s.line)
		}
		dx, _, held := grip.Dragged()
		if grip.Shortcut(0, ui.KeyLeft) {
			dx = -16
		}
		if grip.Shortcut(0, ui.KeyRight) {
			dx = 16
		}
		if a.sidebarDrag && !held {
			a.sidebarDrag = false
			a.save()
		}
		if grip.DoubleClicked() {
			a.Sidebar = 264
			a.save()
			c.Invalidate()
		} else if dx != 0 {
			a.Sidebar = max(180, min(min(420, w-450), s.sw+dx))
			a.sidebarDrag = held
			if !held {
				a.save()
			}
			c.Invalidate()
		}
	}
	if a.palette {
		s.palette()
	}
}
func (s Screen) text(v string, size float32) ui.Element {
	return ui.Text(s.c, v).Font("Onest").FontSize(size).TextColor(s.ink).SingleLine().Ellipsis("…")
}
func (s Screen) bold(v string, size float32) ui.Element    { return s.text(v, size).Font("Onest Bold") }
func (s Screen) mutText(v string, size float32) ui.Element { return s.text(v, size).TextColor(s.mut) }
func (s Screen) lineH()                                    { ui.Row(s.c).Height(1).FillWidth().Background(s.line).Shrink(0) }
func (s Screen) lineV()                                    { ui.Column(s.c).Width(1).FillHeight().Background(s.line).Shrink(0) }
func (s Screen) icon(label, name string, active bool, run func()) {
	b := ui.Row(s.c.Key(label)).Size(34, 34).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Label(label).Tooltip(label).Focusable().OnClick(func() { run(); s.c.Invalidate(); s.a.refresh() })
	if b.Hovered() || active {
		b.Background(s.roll)
	}
	b.Children(func() {
		if im := icons[name]; im != nil {
			ui.Icon(s.c, im).Size(17, 17).TextColor(s.ink)
		} else {
			s.text(name, 16)
		}
	})
}
func (s Screen) button(label string, primary bool, run func()) ui.Element {
	b := ui.Row(s.c.Key(label)).Height(38).Radius(9).Padding(0, 13).AlignItems(ui.Center).Justify(ui.Center).Label(label).Focusable().Cursor(ui.CursorPointer).OnClick(func() { run(); s.c.Invalidate(); s.a.refresh() })
	col := s.ink
	if primary {
		b.Background(s.ink)
		col = s.base
	} else if b.Hovered() {
		b.Background(s.roll)
	}
	b.Children(func() { s.text(label, 13).TextColor(col) })
	return b
}

// menuItem is a full-width navigation/action row rather than a centered button.
func (s Screen) menuItem(label string, selected bool, run func()) ui.Element {
	b := ui.Row(s.c.Key(label)).FillWidth().Height(42).Radius(10).Padding(0, 13).AlignItems(ui.Center).Justify(ui.Start).Label(label).Focusable().Cursor(ui.CursorPointer).OnClick(func() { run(); s.c.Invalidate(); s.a.refresh() })
	if selected {
		b.Background(s.ink)
	} else if b.Hovered() {
		b.Background(s.roll)
	}
	b.Children(func() {
		color := s.ink
		if selected {
			color = s.base
		}
		s.text(label, 13).Grow(1).Basis(0).TextAlign(ui.Start).TextColor(color)
	})
	return b
}
func (s Screen) shortcuts() {
	a, c := s.a, s.c
	t := a.current()
	switch {
	case c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyP):
		a.togglePalette("Commands")
	case c.Shortcut(ui.Ctrl, ui.KeyK):
		a.togglePalette("All")
	case c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyO):
		a.choose(true)
	case c.Shortcut(ui.Ctrl, ui.KeyO):
		a.choose(false)
	case c.Shortcut(ui.Ctrl, ui.KeyF):
		a.togglePalette("Passages")
	case c.Shortcut(ui.Ctrl, ui.KeyW):
		a.closeTab(t)
	case t != nil && t.selection.Valid && c.Shortcut(ui.Ctrl, ui.KeyC):
		q, _, _ := t.selected()
		if q != "" {
			c.WriteClipboard(q)
		}
	case c.Shortcut(ui.Ctrl, ui.KeyB):
		if t != nil && t.book != nil && t.book.PDF != "" {
			a.addAnnotation(t, "bookmark")
		} else {
			a.mark(t, pageOf(t))
		}
	case c.Shortcut(ui.Ctrl, ui.KeyTab):
		if len(a.tabs) > 0 {
			a.active = (a.active + 1) % len(a.tabs)
		}
	case c.Shortcut(0, ui.KeyF11):
		a.fullscreen()
	case c.Shortcut(0, ui.KeyEscape):
		if a.full {
			a.fullscreen()
		}
	default:
		if t != nil && t.book != nil && !c.FocusTakesText() {
			if c.Shortcut(0, ui.KeyRight) || c.Shortcut(0, ui.KeyPageDown) {
				a.page(t, t.pos.Page+1)
			}
			if c.Shortcut(0, ui.KeyLeft) || c.Shortcut(0, ui.KeyPageUp) {
				a.page(t, t.pos.Page-1)
			}
		}
	}
}
func pageOf(t *Tab) int {
	if t == nil {
		return 0
	}
	return t.pos.Page
}
func (s Screen) explorer() {
	a, c := s.a, s.c
	ui.Column(c).Width(s.sw).Shrink(0).Background(s.side).Clip().Children(func() {
		ui.Row(c).Height(51).Padding(0, 12, 0, 20).AlignItems(ui.Center).Gap(6).Children(func() {
			// An editorial open-book mark, independent of Nada and Tonton.
			ui.Image(c, brandMark).Size(25, 24).TextColor(s.ink)
			ui.Image(c, icons["baca-wordmark"]).Size(45, 16).Shrink(0).TextColor(s.ink).Label("Baca")
			ui.Row(c).Grow(1)
			s.icon("Hide Explorer", "menu", false, func() { a.Collapsed = true; a.save() })
		})
		ui.Row(c).Height(31).Padding(0, 12, 0, 20).AlignItems(ui.Center).Children(func() {
			s.bold("Explorer", 12).Grow(1)
			if len(a.Roots) > 0 {
				s.icon("Find in Explorer", "search", a.showExplorerSearch, func() { a.showExplorerSearch = !a.showExplorerSearch; a.explorerQuery = "" })
				s.icon("Open folder", "folder", false, func() { a.choose(true) })
			}
		})
		if a.showExplorerSearch && len(a.Roots) > 0 {
			ui.TextInput(c.Key("explorer-filter"), &a.explorerQuery).Label("Filter Explorer").Placeholder("Find files").Font("Onest").FontSize(12).Height(32).Margin(4, 12).Radius(9).Background(s.paper).TextColor(s.ink).Border(1, s.line)
		}
		rows := a.tree()
		if len(a.Roots) == 0 {
			ui.Column(c).Padding(10, 20, 0).Gap(10).Children(func() {
				s.mutText("No folder open", 13)
				row := ui.Row(c.Key("explorer-empty-open")).Height(38).FillWidth().Radius(8).Border(1, s.line).Background(s.paper).Padding(0, 11).Gap(9).AlignItems(ui.Center).Label("Open folder in Explorer").Focusable().Cursor(ui.CursorPointer).OnClick(func() { a.choose(true); c.Invalidate() })
				if row.Hovered() {
					row.Background(s.roll)
				}
				row.Children(func() {
					ui.Icon(c, icons["folder"]).Size(16, 16).TextColor(s.ink)
					s.text("Open folder", 13).Grow(1)
					ui.Icon(c, icons["plus"]).Size(15, 15).TextColor(s.mut)
				})
			})
		} else if len(rows) == 0 {
			ui.Row(c).Padding(12, 18).Children(func() { s.mutText("No matching files", 13) })
		}
		ui.Scroll(c.Key("explorer-list")).Grow(1).Basis(0).Scrollbars(false).Padding(5, 14).Children(func() {
			for _, r := range rows {
				r := r
				active := a.current() != nil && a.current().pos.Path == r.Path
				row := ui.Row(c.Key("tree:"+r.Root+"\x00"+r.Path)).Height(38).AlignItems(ui.Center).Gap(4).Radius(9).Padding(0, 6).Label(r.Label).Cursor(ui.CursorPointer).Focusable().OnClick(func() {
					if r.Folder {
						a.expanded[r.Path] = !a.expanded[r.Path]
						delete(a.folderCache, r.Path)
					} else {
						a.open(r.Path)
					}
					c.Invalidate()
				})
				s.explorerMenu(row, r)
				if active {
					row.Background(s.sel)
				} else if row.Hovered() {
					row.Background(s.roll)
				}
				row.Children(func() {
					for i := 0; i < r.Depth; i++ {
						ui.Row(c).Width(16).Height(38).Children(func() {
							ui.Column(c).Width(1).FillHeight().Background(s.line)
							if i == r.Depth-1 {
								ui.Row(c).Width(8).Height(1).AlignSelf(ui.Center).Background(s.line)
							}
						})
					}
					if r.Folder {
						arrow := "chevron-right"
						if a.expanded[r.Path] {
							arrow = "chevron-down"
						}
						ui.Icon(c, icons[arrow]).Size(12, 12).TextColor(s.mut)
						ui.Icon(c, icons["folder"]).Size(14, 14).TextColor(s.mut)
					}
					s.text(r.Label, 12).Grow(1)
				})
			}
		})
	})
}
func (s Screen) tabbar() {
	a, c := s.a, s.c
	var moveFrom, moveTo uint64
	ui.Row(c).Height(51).Shrink(0).Background(s.roll).AlignItems(ui.Center).Gap(0).Children(func() {
		if a.Collapsed {
			s.icon("Show Explorer", "menu", false, func() { a.Collapsed = false; a.save() })
		}
		// Home always remains a tab.
		home := ui.Row(c.Key("home-tab")).Height(40).Radius(10).Margin(0, 4).Padding(0, 12).Gap(6).AlignItems(ui.Center).Label("Home").Cursor(ui.CursorPointer).Focusable().OnClick(func() {
			if t := a.current(); t != nil {
				a.record(t)
			}
			a.active = -1
			a.settings = false
			c.Invalidate()
		})
		if a.active < 0 {
			home.Background(s.paper)
		}
		home.Children(func() { ui.Icon(c, icons["house"]).Size(15, 15).TextColor(s.mut); s.text("Home", 13) })
		ui.ScrollHorizontal(c.Key("tabs")).Grow(1).Basis(0).Height(51).Scrollbars(false).Children(func() {
			ui.Row(c).Height(51).AlignItems(ui.Center).Children(func() {
				for idx, t := range a.tabs {
					idx, t := idx, t
					v := ui.Row(c.Key(fmt.Sprintf("tab-%d", t.ID))).Width(162).Height(40).Radius(10).Margin(0, 2).Shrink(0).Gap(4).Padding(0, 8, 0, 12).AlignItems(ui.Center).Label("Tab " + t.pos.Title).Focusable().Cursor(ui.CursorPointer).OnClick(func() {
						if old := a.current(); old != nil {
							a.record(old)
						}
						a.active = slices.Index(a.tabs, t)
						a.settings = false
						c.Invalidate()
					})
					if a.active == idx {
						v.Background(s.paper)
					} else if v.Hovered() {
						v.Background(s.side)
					}
					v.Drag(t.ID)
					dragID, over := ui.DragOver[uint64](v)
					// The existing reorder puts a tab after the destination when moving
					// right, and before it when moving left. Show that exact insertion edge.
					from := slices.IndexFunc(a.tabs, func(candidate *Tab) bool { return candidate.ID == dragID })
					showInsert := over && from >= 0 && from != idx
					if id, ok := ui.Drop[uint64](v); ok && id != t.ID {
						moveFrom, moveTo = id, t.ID
					}
					_, _, pointerInside := v.PointerPosition()
					showClose := pointerInside && !v.Dragging() && !showInsert
					v.Children(func() {
						s.text(t.pos.Title, 12).Grow(1).Basis(0)
						if showClose {
							s.icon("Close "+t.pos.Title, "x", false, func() { a.closeTab(t) })
						} else {
							// Reserve the button's width so the title does not jump on hover.
							ui.Row(c).Size(34, 34).Shrink(0)
						}
						if showInsert {
							marker := ui.Hex("#245c98")
							if a.Dark {
								marker = ui.Hex("#9bc9ff")
							}
							edge := ui.Row(c.Key("tab-insertion")).Absolute().Top(3).Bottom(3).Width(4).Radius(2).Background(marker)
							if from < idx {
								edge.Right(0).Label("Insert after " + t.pos.Title)
							} else {
								edge.Left(0).Label("Insert before " + t.pos.Title)
							}
						}
					})
				}
				s.icon("New tab", "plus", false, func() { a.choose(false) })
			})
		})
		ui.Row(c).Padding(0, 9).Gap(3).AlignItems(ui.Center).Children(func() {
			if s.w > 860 {
				s.toolbarSearch()
			} else {
				s.icon("Command palette", "search", false, func() { a.togglePalette("All") })
			}
			s.icon("Toggle theme", "moon", a.Dark, func() { a.Dark = !a.Dark; a.save() })
			s.icon("Settings", "sliders-horizontal", false, func() { a.settings = !a.settings })
		})
	})
	// Do not change tab order while iterating the same slice: a leftward
	// reorder otherwise visits the same tab ID twice in one frame.
	if moveFrom != 0 && moveTo != 0 {
		a.moveTab(moveFrom, moveTo)
		c.Invalidate()
	}
	s.lineH()
}
func (s Screen) home() {
	a, c := s.a, s.c
	avail := s.w - s.sw
	content := min(842, max(350, avail*.86))
	ui.Scroll(c.Key("home")).Grow(1).Basis(0).Background(s.base).Scrollbars(false).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(44, 0, 34).Children(func() {
			ui.Column(c).Width(content).Gap(12).Children(func() {
				if len(a.Recent) > 0 {
					p := a.Recent[0]
					s.bold("Continue reading", 18)
					v := ui.Row(c).Height(196).FillWidth().Border(1, s.line).Radius(16).Clip().AlignItems(ui.Center).Gap(25).Children
					v(func() {
						coverW := min(float32(144), content*.21)
						ui.Column(c).Width(coverW).FillHeight().Shrink(0).Background(s.stage).Clip().Children(func() {
							if im := a.coverFor(p.Path); im != nil {
								ui.Image(c, im).Fill().Fit(ui.Cover)
							} else {
								s.coverTypography(p)
							}
						})
						ui.Column(c).Grow(1).Basis(0).Gap(7).Children(func() {
							s.bold(p.Title, min(31, content/22))
							if p.Author != "" {
								s.mutText(p.Author, 14)
							}
							ui.Row(c).Gap(13).Margin(12, 0, 0).AlignItems(ui.Center).Children(func() {
								s.mutText(p.Format, 12)
								ui.Column(c).Width(1).Height(13).Background(s.line)
								s.mutText(fmt.Sprintf("%s %d of %d", positionName(p.Format), p.Page, p.Total), 12)
							})
						})
						if content > 480 {
							s.button("Resume  →", true, func() { a.open(p.Path) }).Width(136).Height(48).Margin(0, 28, 0, 0)
						} else {
							s.icon("Resume", "chevron-right", false, func() { a.open(p.Path) })
						}
					})
				} else {
					s.bold("Your library", 31)
					ui.Row(c).Gap(10).Children(func() {
						s.button("Open file", true, func() { a.choose(false) }).Height(46)
						s.button("Open folder", false, func() { a.choose(true) }).Height(46)
					})
				}
				ui.Row(c).Margin(22, 0, 0).Height(34).AlignItems(ui.Center).Children(func() {
					s.bold("Recent", 18).Grow(1)
					if len(a.Recent) > 0 {
						s.icon("Search recent", "search", a.showRecentSearch, func() { a.showRecentSearch = !a.showRecentSearch; a.recentQuery = "" })
					}
				})
				if a.showRecentSearch && len(a.Recent) > 0 {
					ui.TextInput(c.Key("recent-search"), &a.recentQuery).Placeholder("Search recent documents").Height(36).Radius(9).Font("Onest").Background(s.paper).TextColor(s.ink).Border(1, s.line)
				}
				if len(a.Recent) == 0 {
					s.mutText("No recent documents", 13)
					return
				}
				ui.Row(c).Height(27).Padding(0, 10).AlignItems(ui.Center).Children(func() {
					s.mutText("Title", 12).Grow(1)
					s.mutText("Format", 12).Width(78)
					s.mutText("Position", 12).Width(128)
					if content > 500 {
						s.mutText("Last opened", 12).Width(104).TextAlign(ui.End)
					}
				})
				ui.Column(c).Gap(0).FillWidth().Children(func() {
					for _, p := range a.Recent {
						p := p
						if a.recentQuery != "" && !strings.Contains(strings.ToLower(p.Title), strings.ToLower(a.recentQuery)) {
							continue
						}
						s.lineH()
						r := ui.Row(c.Key("recent:"+p.Path)).Height(48).Radius(9).Padding(0, 10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Label("Open " + p.Title).OnClick(func() { a.open(p.Path); c.Invalidate() })
						if r.Hovered() {
							r.Background(s.roll)
						}
						r.Children(func() {
							s.text(p.Title, 14).Grow(1).Basis(0)
							s.mutText(p.Format, 12).Width(78)
							ui.Row(c).Width(128).Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Row(c).Size(42, 3).Radius(3).Background(s.line).Children(func() {
									ui.Row(c).Width(42 * float32(p.Page) / float32(max(p.Total, 1))).Height(3).Radius(3).Background(s.mut)
								})
								s.mutText(fmt.Sprintf("%d / %d", p.Page, p.Total), 12)
							})
							if content > 500 {
								s.mutText(time.Unix(p.Updated, 0).Format("02 Jan"), 12).Width(104).TextAlign(ui.End)
							}
						})
					}
				})
			})
		})
	})
}
func (s Screen) coverTypography(p Position) {
	ui.Column(s.c).Fill().Background(s.ink).Padding(13).Gap(9).Children(func() {
		ui.Text(s.c, p.Title).Font("Onest Bold").FontSize(19).TextColor(s.base).LineHeight(1.1)
		ui.Column(s.c).Grow(1)
		s.text(p.Format, 12).TextColor(s.base)
	})
}
func (s Screen) reader(t *Tab) {
	a, c := s.a, s.c
	if t.loading || t.err != "" {
		ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.Center).Gap(14).Children(func() {
			s.bold(t.pos.Title, 25)
			if t.loading {
				s.mutText("Opening document…", 14)
			} else {
				ui.Text(c, t.err).Font("Onest").TextColor(s.mut).MaxWidth(440).TextAlign(ui.Center)
				s.button("Close tab", false, func() { a.closeTab(t) })
			}
		})
		return
	}
	if t.book == nil {
		return
	}
	if !a.full {
		s.readerToolbar(t)
	}
	ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
		outlineW := float32(0)
		if t.outline && !a.full {
			outlineW = min(260, (s.w-s.sw)*.3)
			s.outline(t, outlineW)
		}
		avail := s.w - s.sw - outlineW
		if t.book.Reflow() {
			s.ebook(t, avail)
		} else {
			s.pages(t, avail)
		}
	})
	// Save scroll position on close, tab switch or page navigation, not on every frame.
}
func (s Screen) readerToolbar(t *Tab) {
	a, c := s.a, s.c
	b := t.book
	num := t.pos.Page
	ui.Row(c).Height(48).Shrink(0).Background(s.paper).Padding(0, 9).AlignItems(ui.Center).Gap(3).Children(func() {
		s.icon("Outline", "list", t.outline, func() { t.outline = !t.outline })
		if s.w > 1050 {
			s.text("Outline", 12)
		}
		ui.Row(c).Grow(1).Basis(0)
		s.icon("Previous page", "chevron-left", false, func() { a.page(t, num-1) })
		if b.Reflow() {
			s.text(fmt.Sprintf("Chapter %d of %d", num, b.Pages), 13)
		} else {
			in := ui.TextInput(c.Key(fmt.Sprintf("page-%d", t.ID)), &t.pageInput).Width(44).Height(30).Radius(7).Font("Onest").FontSize(13).Background(s.roll).BorderWidth(0).TextColor(s.ink).Label("Page number")
			in.OnSubmit(func() {
				if n, e := strconv.Atoi(t.pageInput); e == nil {
					a.page(t, n)
				} else {
					t.pageInput = fmt.Sprint(num)
				}
			})
			s.mutText(fmt.Sprintf("/ %d", b.Pages), 12)
		}
		s.icon("Next page", "chevron-right", false, func() { a.page(t, num+1) })
		ui.Column(c).Width(1).Height(16).Background(s.line)
		if b.Reflow() {
			s.button("Aa", false, func() { a.settingsSection = "Reading"; a.settings = true })
		} else {
			s.icon("Zoom out", "minus", false, func() { a.setPageZoom(t, float32(t.pos.Zoom-10), 0, 0) })
			s.button(fmt.Sprintf("%d%%", t.pos.Zoom), false, func() { t.pos.Zoom = 100; t.zoomExact = 100; t.fitPage = !t.fitPage; t.jump = true; a.record(t) })
			s.icon("Zoom in", "plus", false, func() { a.setPageZoom(t, float32(t.pos.Zoom+10), 0, 0) })
		}
		ui.Row(c).Grow(1).Basis(0)
		s.icon("Reading mode", "layout", t.pos.Paged, func() { a.togglePaged(t) })
		if !b.Reflow() {
			s.icon("Rotate clockwise", "refresh-cw", false, func() { t.pos.Rotation = (t.pos.Rotation + 90) % 360; t.jump = true; a.record(t) })
		}
		s.icon("Search inside books", "search", false, func() { a.togglePalette("Passages") })
		if b.PDF != "" {
			s.icon("Invert page", "contrast", a.pageInverted(), func() { a.toggleInvert() })
			s.icon("Bookmark selected text", "bookmark", false, func() { a.addAnnotation(t, "bookmark") })
			s.icon("Highlight selected text", "highlighter", false, func() { a.addAnnotation(t, "highlight") })
			if t.selection.Valid && s.w-s.sw > 850 {
				s.button("Copy", false, func() {
					q, _, _ := t.selected()
					if q != "" {
						c.WriteClipboard(q)
					}
				})
			}
		} else {
			s.icon("Bookmark page", "bookmark", slices.Contains(t.pos.Bookmarks, num), func() { a.mark(t, num) })
		}
		if s.w > 800 {
			s.icon("Fullscreen", "maximize", false, func() { a.fullscreen() })
		}
	})
	s.lineH()
}
func (s Screen) outline(t *Tab, w float32) {
	c, a := s.c, s.a
	ui.Column(c).Width(w).Shrink(0).Background(s.side).Padding(10, 8).Gap(8).Children(func() {
		ui.Row(c).Gap(4).Children(func() {
			for _, mode := range []string{"Contents", "Bookmarks", "Marks"} {
				mode := mode
				s.button(mode, t.outlineMode == mode, func() { t.outlineMode = mode }).Grow(1).Basis(0)
			}
		})
		ui.Scroll(c.Key("outline")).Grow(1).Basis(0).Children(func() {
			var list []reader.OutlineItem
			if t.outlineMode == "Marks" || t.outlineMode == "Bookmarks" {
				for _, m := range a.marks(t) {
					m := m
					if t.outlineMode == "Bookmarks" && m.Kind != "bookmark" {
						continue
					}
					ui.Row(c.Key(fmt.Sprintf("annot-%d", m.ID))).Height(54).Radius(7).Gap(4).AlignItems(ui.Center).Padding(6).Children(func() {
						ui.Column(c).Grow(1).Basis(0).Cursor(ui.CursorPointer).Focusable().Label("Go to " + m.Quote).OnClick(func() { a.jumpToMark(t, m) }).Children(func() {
							s.text(strings.Join(strings.Fields(m.Quote), " "), 12)
							s.mutText(fmt.Sprintf("Page %d", m.Page), 11)
						})
						s.icon("Remove mark "+fmt.Sprint(m.ID), "x", false, func() { a.removeAnnotation(t, m.ID) })
					})
				}
				if t.outlineMode == "Marks" {
					if len(a.marks(t)) > 0 && t.book.Format == "pdf" {
						s.menuItem("Export annotated PDF", false, func() { a.exportAnnotations(t) })
					}
					return
				}
			}
			if t.outlineMode == "Bookmarks" {
				for _, p := range t.pos.Bookmarks {
					list = append(list, reader.OutlineItem{Title: t.book.Location(p), Page: p})
				}
			} else if len(t.book.Outline) > 0 {
				list = t.book.Outline
			} else {
				for i := 1; i <= min(t.book.Pages, 2000); i++ {
					list = append(list, reader.OutlineItem{Title: t.book.Location(i), Page: i})
				}
			}
			for i, item := range list {
				item := item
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
			}

		})
	})
	s.lineV()
}
func (s Screen) ebook(t *Tab, avail float32) {
	c := s.c
	measure := min(float32(t.pos.Measure), max(270, avail*.86))
	chapter := func(page int) {
		ch := t.book.Chapters[page-1]
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(48, 0, 64).Children(func() {
			ui.Column(c).Width(measure).Gap(18).Children(func() {
				s.mutText(fmt.Sprintf("Chapter %d", page), 13)
				ui.Text(c, ch.Title).Font("Onest Bold").FontSize(float32(t.pos.Font)*1.85).TextColor(s.ink).LineHeight(1.14).Margin(0, 0, 15)
				for _, block := range ch.Blocks {
					if block.Kind == "image" {
						bm, found := t.imageCache[block.Image]
						if !found && len(t.imageCache) < 12 {
							raw, e := t.book.ReadEntry(block.Image, reader.MaxEntry)
							if e == nil {
								im, e := reader.CheckedImage(raw)
								if e == nil {
									bm = ui.NewBitmap(im)
								}
							}
							t.imageCache[block.Image] = bm
						}
						if bm != nil {
							iw, ih := bm.Size()
							width := min(measure, float32(iw))
							ui.Image(c, bm).Size(width, width*float32(ih)/float32(iw))
						}
					} else {
						if block.Text == ch.Title && block.Kind == "heading" {
							continue
						}
						v := ui.Text(c, block.Text).Font("Onest").FontSize(float32(t.pos.Font)).TextColor(s.ink).LineHeight(t.pos.Line).Selectable()
						if block.Kind == "heading" {
							v.Font("Onest Bold").FontSize(float32(t.pos.Font) * 1.35)
						}
					}
				}

			})
		})
	}
	if t.pos.Paged {
		ui.Scroll(c.Key(fmt.Sprintf("ebook-%d", t.ID))).TrackScroll(&t.scroll).Grow(1).Basis(0).Background(s.paper).HandleInput(func(ev ui.InputEvent) bool { return s.ebookPinch(t, ev) }).Children(func() { chapter(t.pos.Page) })
		return
	}
	jumped := t.chapterJump
	if t.chapterJump {
		t.chapterList.ScrollTo(max(0, t.pos.Page-1), ui.Start)
		t.chapterJump = false
	}
	// The list measures variable chapter heights and keeps only visible chapters.
	list := ui.List(c.Key(fmt.Sprintf("ebook-flow-%d", t.ID)), &t.chapterList, t.book.Pages, func(i int) { chapter(i + 1) }).Grow(1).Basis(0).Background(s.paper).HandleInput(func(ev ui.InputEvent) bool { return s.ebookPinch(t, ev) })
	_ = list
	if first, last := t.chapterList.Visible(); !jumped && first >= 0 && last >= first && last < t.book.Pages && first+1 != t.pos.Page {
		t.pos.Page = first + 1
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
