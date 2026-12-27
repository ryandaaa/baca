package reader

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPAMRejectsMalformedLengthsAndGeometry(t *testing.T) {
	for _, s := range []string{
		"P7\nWIDTH 999999999999\nHEIGHT 999999999999\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n",
		"P7\nWIDTH 10\nHEIGHT 10\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n",
		"P7\nWIDTH 1\nWIDTH 1\nHEIGHT 1\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n",
		"P7\n" + strings.Repeat("x", pamHeaderLimit+1),
		"P7\nWIDTH 1\nHEIGHT 1\nDEPTH 4\nMAXVAL 65535\nTUPLTYPE RGB_ALPHA\nENDHDR\n",
	} {
		if _, e := decodePAM(strings.NewReader(s), int64(len(s))); e == nil {
			t.Fatal("invalid PAM accepted")
		}
	}
}
func TestPAMTransparentPixelsPremultiplied(t *testing.T) {
	header := "P7\nWIDTH 2\nHEIGHT 1\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n"
	raw := append([]byte(header), []byte{123, 32, 250, 71, 10, 20, 30, 255}...)
	got, e := decodePAM(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal(e)
	}
	want := image.NewRGBA(image.Rect(0, 0, 2, 1))
	src := &image.NRGBA{Rect: want.Rect, Stride: 8, Pix: raw[len(header):]}
	draw.Draw(want, want.Bounds(), src, src.Bounds().Min, draw.Src)
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Fatalf("premultiplication differs: %v %v", got.Pix, want.Pix)
	}
}
func setupRasterEngine(t testing.TB) string {
	t.Helper()
	pwd, _ := os.Getwd()
	engine := filepath.Join(pwd, "../../.build/engines/pdfcraft-cli-0.23.2-linux-x86_64/pdfcraft-cli")
	t.Setenv("BACA_PDFCRAFT_CLI", engine)
	return engine
}
func TestPdfRawTransportMatchesPNGAndFallsBack(t *testing.T) {
	engine := setupRasterEngine(t)
	path := filepath.Join("../../fixtures", "Books/Field-guides/Reading the Sky.pdf")
	book, e := OpenBook(context.Background(), path)
	if e != nil {
		t.Fatal(e)
	}
	defer book.Close()
	dir := t.TempDir()
	for _, dpi := range []int{72, 110, 156} {
		var pixels [2]*image.RGBA
		for i, ext := range []string{"png", "pam"} {
			out := filepath.Join(dir, fmt.Sprintf("page-%d.%s", dpi, ext))
			if _, e = Command(context.Background(), "pdfcraft-cli", "render", book.PDF, "--page", "1", "--dpi", strconv.Itoa(dpi), "--out", out); e != nil {
				t.Fatal(e)
			}
			if ext == "pam" {
				pixels[i], e = readPAMFile(out)
			} else {
				f, err := os.Open(out)
				if err != nil {
					t.Fatal(err)
				}
				im, err := png.Decode(f)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
				pixels[i] = image.NewRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
				draw.Draw(pixels[i], pixels[i].Bounds(), im, im.Bounds().Min, draw.Src)
			}
			if e != nil {
				t.Fatal(e)
			}
		}
		if pixels[0].Bounds() != pixels[1].Bounds() || !bytes.Equal(pixels[0].Pix, pixels[1].Pix) {
			t.Fatalf("PNG and PAM pixels differ at %d DPI", dpi)
		}
	}
	// Older engine overrides or unusual pages may reject PAM. Keep PNG
	// working without requiring a changed document or a new dependency.
	wrapper := filepath.Join(dir, "pdfcraft-no-pam")
	script := fmt.Sprintf("#!/bin/sh\nfor arg in \"$@\"; do case \"$arg\" in *.pam) exit 1;; esac; done\nexec %q \"$@\"\n", engine)
	if e = os.WriteFile(wrapper, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("BACA_PDFCRAFT_CLI", wrapper)
	if im, e := book.RenderPixels(context.Background(), 1, 110, 0, false); e != nil || im == nil {
		t.Fatalf("PNG fallback failed: %v", e)
	}
}
