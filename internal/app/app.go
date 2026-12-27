package app

import (
	"context"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"image"
	"slices"
	"time"
)

type pageKey struct {
	Page, DPI, Rotation int
	Invert              bool
}
type pageItem struct {
	Key    pageKey
	Bitmap *ui.Bitmap
	Pixels *image.RGBA
}
type Tab struct {
	ID           uint64
	lastFocus    uint64
	pos          Position
	book         *reader.Book
	loading      bool
	err          string
	ctx          context.Context
	cancel       context.CancelFunc
	renders      map[pageKey]bool
	renderErrors map[pageKey]string
	images       []pageItem
	cover        *ui.Bitmap

	passages                  []passagePage
	passageBytes              int
	indexDone                 bool
	imageCache                map[string]*ui.Bitmap
	imageOrder                []string
	imageLoading, imageErrors map[string]bool
	imageWanted               map[string]uint64
	imageGeometry             map[string]ebookImageSize
	ebookEpoch                uint64
	ebookPlan                 *ebookPlan
	ebookPlaced               bool
	ebookJumpTarget           int
	ebookJumpHeld             bool
	outline                   bool
	outlineMode               string
	outlineList               ui.ListState
	spread, rtl, fitPage      bool
	scroll                    ui.ScrollState
	pageInput                 string
	jump                      bool
	pageStep                  float32
	viewCacheLimit            int
	renderFirst, renderLast   int
	jumpOffset                float32
	chapterList               ui.ListState
	chapterJump               bool
	words                     map[int]*reader.TextLayer
	wordLoading               map[int]bool
	selection                 TextSelection
	selectionCache            selectionCache
	annotationCache           annotationCache
	selecting                 bool
	zoomExact                 float32
	zoomPending               bool
	fontZoomExact             float32
}
type explorerEntry struct {
	Path, Label, Root, Key, Folded string
	Folder                         bool
	Depth                          int
}
type App struct {
	State
	dir                                  string
	win                                  *mygo.Window
	tabs                                 []*Tab
	active                               int
	serial                               uint64
	focusSerial                          uint64
	expanded                             map[string]bool
	folderCache                          map[string][]explorerEntry
	folderScan                           folderScanner
	explorerQuery, recentQuery           string
	showExplorerSearch, showRecentSearch bool
	explorerList                         ui.ListState
	treeRows, filteredTree               []explorerEntry
	treeValid                            bool
	treeFilter                           string
	palette                              bool
	query, category                      string
	choice, previewPage                  int
	previewKey                           string
	previewTab                           *Tab
	documentJobs                         documentQueue
	stateWriter                          *stateWriter
	previewSlider                        float64
	paletteList                          ui.ListState
	paletteRows                          []paletteRow
	paletteRowForResult                  []int
	paletteRowsVersion, resultVersion    uint64
	paletteReveal                        bool
	resultEpoch                          uint64
	annotationEpoch                      uint64
	annotationSizes                      annotationSizeCache
	textEpoch                            uint64
	passageSearch                        passageSearch
	choiceTouched                        bool
	resultCacheKey                       string
	resultCache                          []Result
	sidebarDrag                          bool
	settings, full                       bool
	message                              string
	coverKey                             string
	lastCover                            *ui.Bitmap
	coverCleanupStarted                  bool
	lastCoverPath                        string
	lastCoverCheck                       time.Time
	sync                                 bool
	settingsSection                      string
	chromeKey                            string
	toolbarQuery                         string
	searchHintStart                      time.Time
	paletteStart                         time.Time
}

func (a *App) refresh() {
	if a.win != nil {
		a.win.Invalidate()
	}
}
func (a *App) dispatch(f func()) {
	if a.sync {
		f()
	} else {
		mygo.RunOnMain(f)
	}
}
func (a *App) work(f func()) {
	if a.sync {
		f()
	} else {
		go f()
	}
}
func (a *App) current() *Tab {
	if a.active >= 0 && a.active < len(a.tabs) {
		return a.tabs[a.active]
	}
	return nil
}
func (a *App) find(path string) *Tab {
	for _, t := range a.tabs {
		if t.pos.Path == path {
			return t
		}
	}
	return nil
}
func (a *App) focus(t *Tab) {
	for i, x := range a.tabs {
		if t == x {
			a.active = i
			a.touchTab(t)
			a.trimImages()
			a.documentJobs.pump()
			a.settings = false
			a.refresh()
			return
		}
	}
}
func (a *App) touchTab(t *Tab) {
	if t != nil {
		a.focusSerial++
		t.lastFocus = a.focusSerial
	}
}
func (a *App) alive(t *Tab) bool { return slices.Contains(a.tabs, t) }
func (a *App) togglePalette(category string) {
	a.clearPreview()
	a.palette = true
	a.paletteStart = time.Now()
	a.category = category
	a.query = ""
	a.choice = 0
	a.choiceTouched = false
	a.paletteList.ScrollTo(0, ui.Start)
	a.previewKey = ""
	a.refresh()
}
func (a *App) fullscreen() {
	a.full = !a.full
	if a.win != nil {
		a.win.SetFullScreen(a.full)
	}
	a.refresh()
}
