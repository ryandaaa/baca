package app

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"time"
)

type canvasChoice struct{ Name, Light, Dark string }

var canvases = []canvasChoice{
	{"Default", "#e9eef4", "#10151b"},
	{"Mist", "#dce5ed", "#232e3b"}, {"Lavender", "#e9e3f2", "#312b40"},
	{"Sage", "#dfeadd", "#29372d"}, {"Sand", "#eee3d5", "#382f28"},
	{"Rose", "#f0e1e4", "#402e36"}, {"Ocean", "#dbeaf0", "#243741"},
	{"Plain", "#e8e8e8", "#282828"},
}

func (s *Screen) applyCanvas() {
	for _, p := range canvases {
		if s.a.Canvas == p.Name && p.Name != "Default" {
			color := p.Light
			if s.a.Dark {
				color = p.Dark
			}
			s.stage = ui.Hex(color)
			s.side = s.stage.Mix(s.paper, .26)
			s.roll = s.stage.Mix(s.paper, .40)
			break
		}
	}
}
func colorHex(c ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
func (s Screen) syncChrome() {
	a := s.a
	if a.win == nil {
		return
	}
	hex := colorHex(s.roll)
	ink := colorHex(s.ink)
	key := hex + ink
	if a.chromeKey == key {
		return
	}
	a.chromeKey = key
	theme := mygo.ThemeLight
	if a.Dark {
		theme = mygo.ThemeDark
	}
	mygo.Theme.SetSource(theme)
	a.win.SetWindowButtonsTheme(theme)
	_ = a.win.SetBackgroundColor(hex)
	_ = mygo.Theme.SetGTKCSS(fmt.Sprintf("headerbar.titlebar, window > .titlebar { background-image:none; background-color:%s; color:%s; box-shadow:none; border-bottom-width:0; } .titlebar label, .titlebar button { color:%s; text-shadow:none; }", hex, ink, ink))
}
func (a *App) moveTab(from, to uint64) {
	i, j := -1, -1
	for k, t := range a.tabs {
		if t.ID == from {
			i = k
		}
		if t.ID == to {
			j = k
		}
	}
	if i < 0 || j < 0 || i == j {
		return
	}
	current := a.current()
	tab := a.tabs[i]
	if i < j {
		copy(a.tabs[i:j], a.tabs[i+1:j+1])
	} else {
		copy(a.tabs[j+1:i+1], a.tabs[j:i])
	}
	a.tabs[j] = tab
	if current != nil {
		a.focus(current)
	}
	a.resultEpoch++
	a.refresh()
}
func (s Screen) toolbarSearch() {
	a, c := s.a, s.c
	hints := []string{"Search documents", "Find a passage…", "Go to page: #12", "Run a command: >"}
	if a.searchHintStart.IsZero() {
		a.searchHintStart = c.Now()
	}
	elapsed := c.Now().Sub(a.searchHintStart)
	if elapsed < 0 {
		a.searchHintStart = c.Now()
		elapsed = 0
	}
	hint := hints[int(elapsed/(4*time.Second))%len(hints)]
	n := int(elapsed%(4*time.Second)/(42*time.Millisecond)) + 1
	r := []rune(hint)
	if n < len(r) {
		hint = string(r[:n])
		c.After(42 * time.Millisecond)
	} else {
		c.After(4*time.Second - elapsed%(4*time.Second))
	}
	if a.sync {
		hint = hints[0]
	}
	ui.Row(c.Key("toolbar-search")).Width(min(float32(236), max(144, (s.w-s.sw)*.24))).Height(34).Radius(10).Background(s.paper).Gap(8).Padding(0, 10).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icons["search"]).Size(15, 15).TextColor(s.mut)
		in := ui.TextInput(c.Key("toolbar-query"), &a.toolbarQuery).Grow(1).Basis(0).Height(30).Font("Onest").FontSize(12).Background(s.paper).TextColor(s.ink).Placeholder(hint).PlaceholderColor(s.mut).BorderWidth(0).Label("Search")
		open := func() { q := a.toolbarQuery; a.toolbarQuery = ""; a.togglePalette("All"); a.query = q }
		if in.Changed() {
			open()
		}
		in.OnSubmit(open)
	})
}
func (s Screen) settings() {
	a, c := s.a, s.c
	sections := []string{"Appearance", "Reading", "Library", "Shortcuts", "About"}
	if !slices.Contains(sections, a.settingsSection) {
		a.settingsSection = "Appearance"
	}
	ui.Column(c).Grow(1).Basis(0).Background(s.base).Children(func() {
		ui.Row(c).Height(76).Padding(0, 28).AlignItems(ui.Center).Gap(12).Children(func() {
			s.bold("Settings", 30).Grow(1)
			s.icon("Close settings", "x", false, func() { a.settings = false })
		})
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(min(176, (s.w-s.sw)*.27)).Padding(12, 8, 12, 24).Gap(5).Justify(ui.Start).Children(func() {
				for _, section := range sections {
					section := section
					s.menuItem(section, a.settingsSection == section, func() { a.settingsSection = section })
				}
			})
			ui.Scroll(c.Key("preferences:" + a.settingsSection)).Grow(1).Basis(0).Scrollbars(false).Children(func() {
				ui.Column(c).Padding(12, 28, 38, 14).Gap(18).FillWidth().Justify(ui.Start).Children(func() {
					s.bold(a.settingsSection, 23)
					card := func(title string, build func()) {
						ui.Column(c.Key(title)).FillWidth().Background(s.paper).Radius(14).Border(1, s.line).Padding(18).Gap(11).Children(func() { s.bold(title, 16); build() })
					}
					choice := func(label string, selected bool, f func()) {
						s.button(label, selected, func() { f(); a.save() }).Height(36)
					}
					switch a.settingsSection {
					case "Appearance":
						card("Theme", func() {
							ui.Row(c).Gap(8).Children(func() {
								choice("Light", !a.Dark, func() { a.Dark = false })
								choice("Dark", a.Dark, func() { a.Dark = true })
							})
						})
						card("Canvas color", func() {
							for i := 0; i < len(canvases); i += 2 {
								ui.Row(c).Gap(8).Children(func() {
									for _, p := range canvases[i:min(i+2, len(canvases))] {
										p := p
										col := p.Light
										if a.Dark {
											col = p.Dark
										}
										active := a.Canvas == p.Name || (a.Canvas == "" && p.Name == "Default")
										v := ui.Row(c.Key("color:" + p.Name)).Grow(1).Basis(0).Height(45).Radius(9).Padding(8).Gap(8).AlignItems(ui.Center).Background(s.roll).Cursor(ui.CursorPointer).Focusable().Label(p.Name).OnClick(func() { a.Canvas = p.Name; a.save() })
										if active {
											v.Border(2, s.mut)
										}
										v.Children(func() { ui.Row(c).Size(24, 24).Radius(6).Background(ui.Hex(col)); s.text(p.Name, 12).Grow(1) })
									}
								})
							}
						})
						card("Interface scale", func() {
							s.prefStepper("UI scale", fmt.Sprintf("%d%%", a.UIScale), func(d int) { a.UIScale = max(100, min(150, a.UIScale+d*10)); a.save() })
						})
					case "Reading":
						card("Page layout", func() {
							ui.Row(c).Gap(8).Children(func() {
								choice("Continuous", !a.DefaultPaged, func() {
									a.DefaultPaged = false
									if t := a.current(); t != nil && t.pos.Paged {
										a.togglePaged(t)
									}
								})
								choice("Single page", a.DefaultPaged, func() {
									a.DefaultPaged = true
									if t := a.current(); t != nil && !t.pos.Paged {
										a.togglePaged(t)
									}
								})
							})
						})
						card("Page appearance", func() {
							ui.Row(c).Gap(8).Children(func() {
								choice("Follow theme", a.InvertMode != "Manual", func() { a.InvertMode = "" })
								choice("Original", a.InvertMode == "Manual" && !a.Invert, func() { a.InvertMode = "Manual"; a.Invert = false })
								choice("Inverted", a.InvertMode == "Manual" && a.Invert, func() { a.InvertMode = "Manual"; a.Invert = true })
							})
						})
						card("Typography", func() {
							s.prefStepper("Font size", fmt.Sprintf("%d", a.DefaultFont), func(d int) {
								a.DefaultFont = max(13, min(32, a.DefaultFont+d))
								if t := a.current(); t != nil {
									t.pos.Font = a.DefaultFont
									a.record(t)
								}
								a.save()
							})
							s.prefStepper("Reading width", fmt.Sprint(a.DefaultMeasure), func(d int) {
								a.DefaultMeasure = max(360, min(900, a.DefaultMeasure+d*40))
								if t := a.current(); t != nil {
									t.pos.Measure = a.DefaultMeasure
									a.record(t)
								}
								a.save()
							})
							s.prefStepper("Line spacing", fmt.Sprintf("%.1f", a.DefaultLine), func(d int) {
								a.DefaultLine = max(1.2, min(2.4, a.DefaultLine+float32(d)*.1))
								if t := a.current(); t != nil {
									t.pos.Line = a.DefaultLine
									a.record(t)
								}
								a.save()
							})
						})
						if t := a.current(); t != nil && t.book != nil && !t.book.Reflow() {
							card("Current document", func() {
								ui.Row(c).Gap(8).Children(func() {
									choice("Fit page", t.fitPage, func() { t.fitPage = true; t.pos.Zoom = 100; t.zoomExact = 100; t.jump = true })
									choice("Fit width", !t.fitPage, func() { t.fitPage = false; t.pos.Zoom = 100; t.zoomExact = 100; t.jump = true })
								})
								if t.book.Format == "cbz" {
									s.menuItem("Two-page spread", t.spread, func() { t.spread = !t.spread; a.save() })
									s.menuItem("Right to left", t.rtl, func() { t.rtl = !t.rtl; a.save() })
								}
							})
						}
					case "Library":
						card("Folders", func() {
							if len(a.Roots) == 0 {
								s.mutText("No folders", 13)
							}
							for _, path := range a.Roots {
								path := path
								ui.Row(c).Height(40).AlignItems(ui.Center).Gap(8).Children(func() {
									s.text(path, 13).Grow(1).Basis(0)
									s.icon("Remove "+path, "x", false, func() { a.Roots = slices.DeleteFunc(a.Roots, func(x string) bool { return x == path }); a.save() })
								})
							}
							s.button("Add folder", true, func() { a.choose(true) }).AlignSelf(ui.Start)
						})
					case "Shortcuts":
						card("Keyboard", func() {
							for _, row := range [][2]string{{"Command palette", "Ctrl K"}, {"Open file", "Ctrl O"}, {"Open folder", "Ctrl Shift O"}, {"Search passages", "Ctrl F"}, {"Bookmark selection", "Ctrl B"}, {"Copy selection", "Ctrl C"}, {"Close tab", "Ctrl W"}, {"Next tab", "Ctrl Tab"}, {"Fullscreen", "F11"}, {"Close palette", "Esc"}} {
								ui.Row(c).Height(36).AlignItems(ui.Center).Children(func() { s.text(row[0], 13).Grow(1); s.mutText(row[1], 12) })
							}
						})
					case "About":
						card("Baca", func() {
							s.text("0.1.0-dev4", 14)
							s.mutText("PdfCraft 0.23.2   WordCraft 0.22.0   MyGo 0.11.1", 12)
							s.button("GitHub", false, func() {
								if !a.sync {
									_ = mygo.Shell.OpenExternal("https://github.com/ryandaaa/baca")
								}
							}).AlignSelf(ui.Start)
						})
					}
				})
			})
		})
	})
}
func (s Screen) prefStepper(label, value string, change func(int)) {
	c := s.c
	ui.Row(c).Height(39).AlignItems(ui.Center).Gap(8).Children(func() {
		s.text(label, 14).Grow(1)
		s.icon(label+" decrease", "minus", false, func() { change(-1) })
		s.text(strings.TrimSpace(value), 14).Width(57).TextAlign(ui.Center)
		s.icon(label+" increase", "plus", false, func() { change(1) })
	})
}

func (a *App) pageInverted() bool {
	if a.InvertMode == "Manual" {
		return a.Invert
	}
	return a.Dark
}
func (a *App) toggleInvert() {
	effective := a.pageInverted()
	a.InvertMode = "Manual"
	a.Invert = !effective
	a.save()
	a.refresh()
}
