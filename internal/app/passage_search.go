package app

import (
	"context"
	"fmt"
	"strings"
)

// Small searches remain immediate. Larger libraries use a single CPU
// worker, independent of raster/engine scheduling. Typing a newer query
// cancels the old scan and replaces the pending request, so rapid input
// cannot leave a backlog of obsolete searches.
const asyncPassageThreshold = 1 << 20

type passageHit struct {
	tabID uint64
	page  int
	title string
}
type searchDocument struct {
	tabID uint64
	pages []passagePage
}
type passageRequest struct {
	key, query string
	docs       []searchDocument
}

type passageSearch struct {
	launch, post     func(func())
	wanted, readyKey string
	pending          *passageRequest
	hits             []passageHit
	running          bool
	cancel           context.CancelFunc
	preserveID       string
}

func findPassages(ctx context.Context, docs []searchDocument, query string) []passageHit {
	var hits []passageHit
	for _, doc := range docs {
		for i, p := range doc.pages {
			if ctx.Err() != nil {
				return nil
			}
			if title := p.snippet(query); title != "" {
				hits = append(hits, passageHit{doc.tabID, i + 1, title})
				if len(hits) >= 250 {
					return hits
				}
			}
		}
	}
	return hits
}
func (a *App) cancelPassageSearch() {
	s := &a.passageSearch
	s.wanted = ""
	s.pending = nil
	s.preserveID = ""
	if s.cancel != nil {
		s.cancel()
	}
}
func (a *App) passageSearchPending() bool {
	s := &a.passageSearch
	return s.wanted != "" && s.readyKey != s.wanted && (s.running || s.pending != nil)
}
func (a *App) searchPassageResults() ([]passageHit, bool) {
	query := strings.ToLower(strings.TrimSpace(a.query))
	size := 0
	for _, t := range a.tabs {
		size += t.passageBytes
	}
	if a.sync || size < asyncPassageThreshold || query == "" || strings.HasPrefix(query, ">") || strings.HasPrefix(query, "#") || (a.category != "All" && a.category != "Passages") {
		a.cancelPassageSearch()
		return nil, false
	}
	s := &a.passageSearch
	key := fmt.Sprintf("%d:%s", a.textEpoch, query)
	if s.readyKey == key {
		if s.wanted != key {
			a.cancelPassageSearch()
		}
		return s.hits, true
	}
	if s.wanted != key {
		a.cancelPassageSearch()
		req := &passageRequest{key: key, query: query}
		for _, t := range a.tabs {
			if t.book != nil && len(t.passages) > 0 {
				req.docs = append(req.docs, searchDocument{t.ID, t.passages})
			}
		}
		s.wanted = key
		s.pending = req
		a.pumpPassageSearch()
	}
	return nil, true
}
func (a *App) pumpPassageSearch() {
	s := &a.passageSearch
	if s.running || s.pending == nil {
		return
	}
	if s.launch == nil {
		s.launch = func(f func()) { go f() }
		s.post = a.dispatch
	}
	req := s.pending
	s.pending = nil
	ctx, cancel := context.WithCancel(context.Background())
	s.running, s.cancel = true, cancel
	s.launch(func() {
		hits := findPassages(ctx, req.docs, req.query)
		s.post(func() {
			s.running = false
			s.cancel = nil
			if ctx.Err() == nil && s.wanted == req.key {
				// If the user moved the selection while searching, don't silently
				// change the chosen command/book when passage hits insert above it.
				if a.choiceTouched && a.choice >= 0 && a.choice < len(a.resultCache) {
					s.preserveID = a.resultCache[a.choice].ID
				}
				s.readyKey, s.hits = req.key, hits
				a.resultCacheKey = ""
				a.refresh()
			}
			cancel()
			a.pumpPassageSearch()
		})
	})
}
