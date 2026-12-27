package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A reproducible many-page PDF assembled from original text. The test
// does not depend on external documents or a PDF generation package.
func syntheticPDF(t testing.TB, pages int) string {
	t.Helper()
	objs := make([]string, 3+2*pages)
	objs[0] = "<< /Type /Catalog /Pages 2 0 R >>"
	var kids strings.Builder
	for i := 0; i < pages; i++ {
		fmt.Fprintf(&kids, "%d 0 R ", 4+i*2)
	}
	objs[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, kids.String())
	objs[2] = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
	for i := 0; i < pages; i++ {
		n := 4 + i*2
		objs[n-1] = fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", n+1)
		stream := fmt.Sprintf("BT /F1 18 Tf 72 700 Td (Synthetic page %d: searchable text) Tj ET\n", i+1)
		objs[n] = fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream)
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, object := range objs {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, off := range offsets[1:] {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), start)
	path := filepath.Join(t.TempDir(), "Synthetic long.pdf")
	if e := os.WriteFile(path, buf.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	return path
}

func TestLongPDFRapidViewport(t *testing.T) {
	setup(t)
	fonts()
	path := syntheticPDF(t, 400)
	a := newApp("")
	posts := make(chan func(), 16)
	a.documentJobs.launch = func(f func()) { go f() }
	a.documentJobs.post = func(f func()) { posts <- f }
	a.documentJobs.priority = a.documentPriority
	clock := time.Now()
	a.open(path)
	tab := a.current()
	wait := func(v *ui.Tester, pred func() bool) {
		t.Helper()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for !pred() {
			if len(a.documentJobs.running) > documentWorkers {
				t.Fatal("worker bound exceeded")
			}
			select {
			case f := <-posts:
				f()
				if v != nil {
					v.Frame()
				}
			case <-timer.C:
				t.Fatalf("timed out: page=%d running=%d pending=%d errors=%v", tab.pos.Page, len(a.documentJobs.running), len(a.documentJobs.pending), tab.renderErrors)
			}
		}
	}
	wait(nil, func() bool { return tab.book != nil })
	t.Logf("400-page metadata ready in %s", time.Since(clock))
	if tab.book.Pages != 400 {
		t.Fatal("page count")
	}
	v := ui.NewTester(a.view, 1280, 800)
	wait(v, func() bool { _, ok := v.Find("Rendered page 1"); return ok })
	t.Logf("first page visible in %s", time.Since(clock))
	// Repeated interaction without waiting for the old raster(s).
	for i := 0; i < 25; i++ {
		a.page(tab, 1+i*13)
		tab.pos.Rotation = (i % 4) * 90
		a.InvertMode = "Manual"
		a.Invert = i%2 == 1
		a.setPageZoom(tab, float32(70+(i%3)*55), 300, 350)
		v.Frame()
		if len(a.documentJobs.pending) > 8 || len(a.documentJobs.running) > documentWorkers {
			t.Fatal("obsolete requests accumulated")
		}
	}
	a.page(tab, 397)
	tab.pos.Rotation = 90
	a.Invert = true
	a.setPageZoom(tab, 170, 300, 350)
	v.Frame()
	wait(v, func() bool {
		pix := a.bitmap(tab, 397, 156, 90)
		return pix != nil && tab.words[397] != nil
	})
	if len(tab.renderErrors) != 0 || tab.pos.Page != 397 {
		t.Fatalf("wrong page or stale error: page=%d %v", tab.pos.Page, tab.renderErrors)
	}
	t.Logf("25 jumps/zoom/rotations and final page ready in %s", time.Since(clock))
	a.close()
	wait(nil, func() bool { return len(a.documentJobs.running) == 0 })
	if len(a.documentJobs.pending) != 0 {
		t.Fatal("work leaked")
	}
}
