package reader

import (
	"archive/zip"
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkRotateRGBA2200(b *testing.B) {
	src := image.NewRGBA(image.Rect(0, 0, 1600, 2200))
	for y := 0; y < 2200; y++ {
		for x := 0; x < 1600; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x + y), 255})
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := rotateImage(src, 90); got.Bounds().Dx() != 2200 {
			b.Fatal("bad rotation")
		}
	}
}

func BenchmarkArchiveNaturalOrder(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = naturalKey("Images/Chapter 7/Panel 152.png")
	}
}

func TestDirectRotationMatchesReference(t *testing.T) {
	src := image.NewRGBA(image.Rect(13, 17, 52, 65))
	for y := 17; y < 65; y++ {
		for x := 13; x < 52; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), uint8(x + y), uint8(200 + x%21)})
		}
	}
	sub := src.SubImage(image.Rect(20, 24, 43, 47))
	for _, angle := range []int{90, 180, 270} {
		got := rotateImage(sub, angle)
		sw, sh := sub.Bounds().Dx(), sub.Bounds().Dy()
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				dx, dy := 0, 0
				switch angle {
				case 90:
					dx, dy = sh-1-y, x
				case 180:
					dx, dy = sw-1-x, sh-1-y
				case 270:
					dx, dy = y, sw-1-x
				}
				if got.At(dx, dy) != sub.At(sub.Bounds().Min.X+x, sub.Bounds().Min.Y+y) {
					t.Fatalf("pixel mismatch at %d,%d angle %d", x, y, angle)
				}
			}
		}
	}
}

func BenchmarkPDFVariant(b *testing.B) {
	pwd, _ := os.Getwd()
	b.Setenv("BACA_PDFCRAFT_CLI", filepath.Join(pwd, "../../.build/engines/pdfcraft-cli-0.23.2-linux-x86_64/pdfcraft-cli"))
	book, e := OpenBook(context.Background(), filepath.Join(pwd, "../../fixtures/Books/Field-guides/Reading the Sky.pdf"))
	if e != nil {
		b.Fatal(e)
	}
	defer book.Close()
	raw, e := book.RenderPixels(context.Background(), 1, 156, 0, false)
	if e != nil {
		b.Fatal(e)
	}
	b.Run("Engine", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, e := book.RenderMode(context.Background(), 1, 156, 90, true); e != nil {
				b.Fatal(e)
			}
		}
	})
	b.Run("Cache", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = ui.NewBitmap(TransformPixels(raw, 90, true))
		}
	})
}

func BenchmarkComicArchiveOrder(b *testing.B) {
	path := filepath.Join(b.TempDir(), "large.cbz")
	f, e := os.Create(path)
	if e != nil {
		b.Fatal(e)
	}
	z := zip.NewWriter(f)
	for i := 3999; i >= 0; i-- {
		// Only the central-directory ordering is under test; no payload decode.
		if _, e := z.Create(fmt.Sprintf("Chapter %d/Page %d.png", i/50, i%50)); e != nil {
			b.Fatal(e)
		}
	}
	if e = z.Close(); e != nil {
		b.Fatal(e)
	}
	if e = f.Close(); e != nil {
		b.Fatal(e)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		book, e := OpenBook(context.Background(), path)
		if e != nil {
			b.Fatal(e)
		}
		if book.Pages != 4000 {
			b.Fatal("page count")
		}
		book.Close()
	}
}

func BenchmarkChapterParse(b *testing.B) {
	raw := []byte("<html><body>" + strings.Repeat("<p> A synthetic EPUB paragraph with unicode αβγ. <strong>Inline content</strong> follows.</p>", 4000) + "</body></html>")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, e := chapter("chapter.xhtml", raw); e != nil {
			b.Fatal(e)
		}
	}
}

func TestOversizedHTMLRejectedBeforeReadOrEngine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.html")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(maxText + 1); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	book, e := OpenBook(context.Background(), path)
	if book != nil || e == nil || !strings.Contains(e.Error(), "HTML too large") {
		t.Fatalf("oversized HTML accepted: %v %v", book, e)
	}
}
