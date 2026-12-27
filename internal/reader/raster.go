package reader

import (
	"bytes"
	"context"
	"errors"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"
)

func CheckedImage(data []byte) (image.Image, error) {
	cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, errors.New("Image exceeds pixel limit")
	}
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	if max(cfg.Width, cfg.Height) > bitmapSide {
		scale := float64(bitmapSide) / float64(max(cfg.Width, cfg.Height))
		w, h := max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), im, im.Bounds(), draw.Src, nil)
		im = dst
	}
	return im, nil
}

// Rotate premultiplied RGBA pixels directly. Calling Image.At/Set through
// interfaces for every pixel boxes millions of color values on large pages.
func rotateImage(src image.Image, angle int) image.Image {
	angle = ((angle % 360) + 360) % 360
	if angle == 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	rgba, ok := src.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)
	}
	dw, dh := h, w
	if angle == 180 {
		dw, dh = w, h
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	// Stride is respected, including subimages with nonzero origins.
	for y := 0; y < h; y++ {
		row := rgba.Pix[y*rgba.Stride : y*rgba.Stride+w*4]
		for x := 0; x < w; x++ {
			var xx, yy int
			switch angle {
			case 90:
				xx, yy = h-1-y, x
			case 180:
				xx, yy = w-1-x, h-1-y
			default:
				xx, yy = y, w-1-x
			}
			d := yy*dst.Stride + xx*4
			copy(dst.Pix[d:d+4], row[x*4:x*4+4])
		}
	}
	return dst
}
func (b *Book) renderImage(ctx context.Context, page, dpi, rotation int) (image.Image, error) {
	if page < 1 || page > b.Pages {
		return nil, errors.New("Page out of range")
	}
	var data []byte
	var e error
	if b.Format == "cbz" {
		data, e = b.ReadEntryContext(ctx, b.Images[page-1], MaxEntry)
	} else if b.Reflow() {
		return nil, errors.New("Reflowable section")
	} else {
		tmp, err := os.MkdirTemp("", "baca-page-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		out := filepath.Join(tmp, "page.png")
		_, e = Command(ctx, "pdfcraft-cli", "render", b.PDF, "--page", strconv.Itoa(page), "--dpi", strconv.Itoa(max(48, min(180, dpi))), "--out", out)
		if e == nil {
			st, err := os.Stat(out)
			if err != nil || st.Size() > MaxEntry {
				return nil, errors.New("Rendered page exceeds size limit")
			}
			data, e = os.ReadFile(out)
		}
	}
	if e != nil {
		return nil, e
	}
	im, e := CheckedImage(data)
	if e != nil {
		return nil, e
	}
	im = rotateImage(im, rotation)
	// Ensure the bitmap owns a stable, zero-origin RGBA buffer.
	if rgba, ok := im.(*image.RGBA); !ok || rgba.Bounds().Min != (image.Point{}) || rgba.Stride != rgba.Bounds().Dx()*4 {
		r := image.NewRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
		draw.Draw(r, r.Bounds(), im, im.Bounds().Min, draw.Src)
		im = r
	}
	return im, nil
}
func (b *Book) Render(ctx context.Context, page, dpi, rotation int) (*ui.Bitmap, error) {
	return b.RenderMode(ctx, page, dpi, rotation, false)
}

// RenderPixels returns owned, immutable, tightly packed premultiplied RGBA.
// Keeping this pointer beside a MyGo Bitmap shares the same pixel buffer,
// so another orientation can be derived without restarting PdfCraft.
func (b *Book) RenderPixels(ctx context.Context, page, dpi, rotation int, invert bool) (*image.RGBA, error) {
	im, e := b.renderImage(ctx, page, dpi, rotation)
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	rgba := im.(*image.RGBA)
	if invert {
		invertRGBA(rgba)
	}
	return rgba, nil
}

func invertRGBA(im *image.RGBA) {
	for y := 0; y < im.Bounds().Dy(); y++ {
		row := im.Pix[y*im.Stride : y*im.Stride+im.Bounds().Dx()*4]
		for i := 0; i < len(row); i += 4 {
			a := row[i+3]
			row[i] = a - row[i]
			row[i+1] = a - row[i+1]
			row[i+2] = a - row[i+2]
		}
	}
}

// TransformPixels derives a variant from a cached immutable page.
// A no-op may return src; actual changes never mutate src.
func TransformPixels(src *image.RGBA, rotation int, invert bool) *image.RGBA {
	dst := rotateImage(src, rotation).(*image.RGBA)
	if invert {
		if dst == src {
			dst = image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
			draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
		}
		invertRGBA(dst)
	}
	return dst
}

func (b *Book) RenderMode(ctx context.Context, page, dpi, rotation int, invert bool) (*ui.Bitmap, error) {
	im, e := b.RenderPixels(ctx, page, dpi, rotation, invert)
	if e != nil {
		return nil, e
	}
	return ui.NewBitmap(im), nil
}

func (b *Book) Cover(ctx context.Context) (image.Image, error) {
	var im image.Image
	var e error
	if b.Reflow() {
		if b.CoverPath == "" {
			return nil, nil
		}
		data, err := b.ReadEntryContext(ctx, b.CoverPath, MaxEntry)
		if err != nil {
			return nil, err
		}
		im, e = CheckedImage(data)
	} else {
		im, e = b.renderImage(ctx, 1, 48, 0)
	}
	if e != nil || im == nil {
		return nil, e
	}
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	scale := min(1, float64(320)/float64(max(w, h)))
	thumb := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))))
	xdraw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), im, im.Bounds(), draw.Src, nil)
	return thumb, nil
}
