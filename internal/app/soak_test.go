package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// This opt-in test uses actual pinned engines and the native off-screen
// renderer. It is not a device FPS test. Ordinary CI runs the shorter
// deterministic regressions instead.
func TestDocumentSoak(t *testing.T) {
	raw := os.Getenv("BACA_SOAK_SECONDS")
	if raw == "" {
		t.Skip("set BACA_SOAK_SECONDS for sustained document stress")
	}
	seconds, e := strconv.Atoi(raw)
	if e != nil || seconds < 10 || seconds > 1800 {
		t.Fatal("BACA_SOAK_SECONDS must be 10 to 1800")
	}
	setup(t)
	fonts()
	pdf := syntheticPDF(t, 400)
	before, e := os.ReadFile(pdf)
	if e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256(before)
	pdf2 := filepath.Join(t.TempDir(), "Second long.pdf")
	if e = os.WriteFile(pdf2, before, 0600); e != nil {
		t.Fatal(e)
	}
	paths := []string{
		pdf,
		pdf2,
		syntheticEpub(t),
		fixture(t, "Books/Comics/Sky studies.cbz"),
		fixture(t, "Documents/River crossings.docx"),
		fixture(t, "Documents/Siak.html"),
	}
	dir := t.TempDir()
	a := newApp(dir)
	uiScale := 100
	if raw := os.Getenv("BACA_SOAK_UI_SCALE"); raw != "" {
		uiScale, e = strconv.Atoi(raw)
		if e != nil || uiScale < 100 || uiScale > 150 {
			t.Fatal("BACA_SOAK_UI_SCALE must be 100 to 150")
		}
	}
	deviceScale := float32(1)
	if raw := os.Getenv("BACA_SOAK_DEVICE_SCALE"); raw != "" {
		d, e := strconv.ParseFloat(raw, 32)
		if e != nil || !(d >= 1 && d <= 2) {
			t.Fatal("BACA_SOAK_DEVICE_SCALE must be 1 to 2")
		}
		deviceScale = float32(d)
	}
	dark := os.Getenv("BACA_SOAK_DARK") == "1"
	a.UIScale = uiScale
	a.Dark = dark
	posts := make(chan func(), 256)
	launch := func(f func()) { go f() }
	post := func(f func()) { posts <- f }
	a.documentJobs.launch = launch
	a.documentJobs.post = post
	a.documentJobs.priority = a.documentPriority
	a.passageSearch.launch = launch
	a.passageSearch.post = post
	a.folderScan.launch = launch
	a.folderScan.post = post
	a.folderScan.read = readExplorerFolder
	closed := false
	defer func() {
		if !closed {
			a.close()
		}
	}()
	for _, p := range paths {
		a.open(p)
	}
	var v *ui.Tester
	wait := func(label string, pred func() bool) {
		t.Helper()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for !pred() {
			if len(a.documentJobs.running) > documentWorkers || len(a.documentJobs.pending) > 100 {
				t.Fatal("document worker bound exceeded")
			}
			select {
			case f := <-posts:
				f()
				if v != nil {
					v.Frame()
				}
			case <-timer.C:
				t.Fatalf("%s timed out; running=%d pending=%d", label, len(a.documentJobs.running), len(a.documentJobs.pending))
			}
		}
	}
	wait("all metadata and indexes", func() bool {
		for _, tab := range a.tabs {
			if tab.err != "" {
				t.Fatalf("document failed to open: %s", tab.err)
			}
			if tab.book == nil || !tab.indexDone {
				return false
			}
		}
		return true
	})
	v = ui.NewTester(a.view, 1280, 800)
	v.SetScale(deviceScale)
	t.Logf("UI %d%%, device %.2fx, dark=%t", uiScale, deviceScale, dark)
	start := time.Now()
	duration := time.Duration(seconds) * time.Second
	var iterations, rasterChecks, wordsChecks, previewChecks, reopens, selections int
	var peakPixels int64
	var peakHeap, peakRSS uint64
	for time.Since(start) < duration {
		i := iterations
		path := paths[i%len(paths)]
		tab := a.find(path)
		if tab == nil {
			t.Fatal("missing tab")
		}
		a.focus(tab)
		p := 1 + (i*17)%tab.book.Pages
		a.page(tab, p)
		if tab.book.Reflow() {
			tab.pos.Font = 16 + i%9
			v.Frame()
			row := tab.ebookPlan.starts[p-1] + 1 + (i*53)%max(1, tab.ebookPlan.starts[p]-tab.ebookPlan.starts[p-1]-1)
			if row < tab.ebookPlan.starts[p] {
				tab.chapterList.ScrollTo(row, ui.Start)
			}
			v.Frame()
		} else {
			tab.pos.Rotation = (i % 4) * 90
			a.InvertMode = "Manual"
			a.Invert = i%2 == 1
			a.setPageZoom(tab, float32(70+(i%3)*45), 300, 350)
			v.Frame()
			key := a.pageKey(tab, p, pageDPI(tab), tab.pos.Rotation)
			wait("active raster", func() bool {
				if err := tab.renderErrors[key]; err != "" {
					t.Fatal(err)
				}
				for _, item := range tab.images {
					if item.Key == key && item.Bitmap != nil {
						return true
					}
				}
				return false
			})
			rasterChecks++
			if tab.book.PDF != "" {
				wait("active PDF text layer", func() bool { return tab.words[p] != nil })
				wordsChecks++
				if (path == pdf || path == pdf2) && i%7 == 0 {
					l := tab.words[p]
					if len(l.Words) > 0 {
						tab.selection = TextSelection{Page: p, Start: 0, End: min(3, len(l.Words)-1), Valid: true}
						a.addAnnotation(tab, "highlight")
						selections++
					}
				}
			}
		}
		if i%9 == 0 {
			a.togglePalette("Passages")
			a.query = "synthetic page 17"
			v.Frame()
			wait("palette result", func() bool { return len(a.results()) > 0 })
			choice := -1
			for j, r := range a.results() {
				if r.Tab != nil && r.Tab != tab && r.Tab.book != nil && r.Tab.book.PDF != "" {
					choice = j
					break
				}
			}
			if choice >= 0 {
				a.choice = choice
				a.choiceTouched = true
				a.paletteReveal = true
				v.Frame()
				target := a.previewTab
				key := a.pageKey(target, a.previewPage, 110, target.pos.Rotation)
				wait("inactive preview raster", func() bool {
					if err := target.renderErrors[key]; err != "" {
						t.Fatal(err)
					}
					for _, item := range target.images {
						if item.Key == key && item.Bitmap != nil {
							return true
						}
					}
					return false
				})
				previewChecks++
			}
			a.query = "no such synthetic result"
			v.Frame()
			if a.previewTab != nil {
				t.Fatal("empty query retained preview")
			}
			a.palette = false
			v.Frame()
		}
		if i%17 == 0 {
			otherPath := paths[(i+1)%len(paths)]
			other := a.find(otherPath)
			if other != nil && other != tab {
				a.closeTab(other)
				a.open(otherPath)
				wait("reopened metadata", func() bool {
					reopened := a.find(otherPath)
					if reopened != nil && reopened.err != "" {
						t.Fatal(reopened.err)
					}
					return reopened != nil && reopened.book != nil && reopened.indexDone
				})
				reopens++
			}
		}
		iterations++
		if n := cachedPixels(a); n > decodedVisibleBudget {
			t.Fatalf("decoded cache exceeded bound: %d", n)
		} else if n > peakPixels {
			peakPixels = n
		}
		if iterations%20 == 0 {
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			peakHeap = max(peakHeap, m.HeapAlloc)
			peakRSS = max(peakRSS, processRSS())
			t.Logf("elapsed=%s rounds=%d raster=%d textLayer=%d preview=%d reopen=%d heap=%d MiB rss=%d MiB cached=%d pixels", time.Since(start).Round(time.Second), iterations, rasterChecks, wordsChecks, previewChecks, reopens, m.HeapAlloc>>20, processRSS()>>20, cachedPixels(a))
		}
	}
	if iterations < 5 || rasterChecks == 0 || wordsChecks == 0 || previewChecks == 0 || reopens == 0 || selections == 0 {
		t.Fatalf("insufficient exercise: rounds=%d raster=%d text=%d preview=%d reopen=%d selection=%d", iterations, rasterChecks, wordsChecks, previewChecks, reopens, selections)
	}
	a.close()
	closed = true
	v = nil
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for len(a.documentJobs.running) > 0 || a.passageSearch.running || a.folderScan.running != nil {
		select {
		case f := <-posts:
			f()
		case <-ctx.Done():
			t.Fatal("background worker did not drain on close")
		}
	}
	if len(a.documentJobs.pending) != 0 {
		t.Fatal("pending work remained on close")
	}
	reopened := newApp(dir)
	if len(reopened.Recent) != len(paths) || len(reopened.Annotations[pdf])+len(reopened.Annotations[pdf2]) == 0 || reopened.UIScale != uiScale || reopened.Dark != dark {
		t.Fatal("saved positions or annotations did not survive")
	}
	after, e := os.ReadFile(pdf)
	if e != nil || sha256.Sum256(after) != hash || !bytes.Equal(before, after) {
		t.Fatal("source PDF changed")
	}
	runtime.GC()
	var end runtime.MemStats
	runtime.ReadMemStats(&end)
	t.Logf("completed %d rounds (%d raster, %d text layer, %d previews, %d reopens, %d selections) in %s; peak sampled heap=%d MiB, RSS=%d MiB, cached=%d base pixels; post-close heap=%d MiB", iterations, rasterChecks, wordsChecks, previewChecks, reopens, selections, time.Since(start).Round(time.Second), peakHeap>>20, peakRSS>>20, peakPixels, end.HeapAlloc>>20)
}

func processRSS() uint64 {
	raw, e := os.ReadFile("/proc/self/status")
	if e != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				n, _ := strconv.ParseUint(fields[1], 10, 64)
				return n * 1024
			}
		}
	}
	return 0
}
