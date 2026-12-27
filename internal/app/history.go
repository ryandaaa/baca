package app

import (
	"slices"
	"time"
)

func (a *App) record(t *Tab) {
	if t == nil || t.book == nil {
		return
	}
	p := t.pos
	p.Updated = time.Now().Unix()
	p.Scroll = t.scroll.Y
	if !p.Paged && t.pageStep > 0 {
		p.PageOffset = max(0, min(1, (t.scroll.Y-float32(p.Page-1)*t.pageStep)/t.pageStep))
	}
	a.Recent = slices.DeleteFunc(a.Recent, func(x Position) bool { return x.Path == p.Path })
	a.Recent = append([]Position{p}, a.Recent...)
	a.resultEpoch++
	if len(a.Recent) > 100 {
		a.Recent = a.Recent[:100]
	}
	a.save()
}
