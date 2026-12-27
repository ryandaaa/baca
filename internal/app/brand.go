package app

import "github.com/egoist/mygo/ui"

var brandMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 28"><path fill="currentColor" d="M1 6 11 9v16L1 22zM13 8l7-6v17l-7 6z"/><path fill="#2b628f" d="M22 8l7-3v16l-14 4 7-5z"/></svg>`))

func positionName(format string) string {
	if format == "EPUB" {
		return "Chapter"
	}
	return "Page"
}
