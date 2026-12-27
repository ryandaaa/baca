package reader

import (
	"image"
	"image/color"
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
