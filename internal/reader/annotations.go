package reader

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Rectangles are in the canonical displayed PDF's point space, before
// any rotation chosen in Baca. Text selection is word-granular.
type TextBox struct{ X0, Y0, X1, Y1 float32 }
type Word struct {
	Text string
	Box  TextBox
	Line int
}
type TextLayer struct {
	Width, Height float32
	Words         []Word
}

type Annotation struct {
	ID                       int64
	Page                     int
	Kind, Quote, Fingerprint string
	Width, Height            float32
	Boxes                    []TextBox
}

func invertImage(src image.Image) image.Image {
	bounds := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(out, out.Bounds(), src, bounds.Min, draw.Src)
	for i := 0; i < len(out.Pix); i += 4 {
		a := out.Pix[i+3]
		out.Pix[i] = a - out.Pix[i]
		out.Pix[i+1] = a - out.Pix[i+1]
		out.Pix[i+2] = a - out.Pix[i+2]
	}
	return out
}

// Poppler is used only for the word-position layer. Rendering and PDF
// annotations continue to use PdfCraft. No content is sent off-device.
func (b *Book) TextLayer(ctx context.Context, page int) (*TextLayer, error) {
	if b.PDF == "" || page < 1 || page > b.Pages {
		return nil, errors.New("No text layer")
	}
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return nil, errors.New("PDF text layer requires poppler-utils")
	}
	select {
	case engineGate <- struct{}{}:
		defer func() { <-engineGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	args := []string{"-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-cropbox", "-bbox-layout", b.PDF, "-"}
	cmd := exec.CommandContext(ctx, bin, args...)
	if limit, e := exec.LookPath("prlimit"); e == nil {
		cmd = exec.CommandContext(ctx, limit, append([]string{"--as=1073741824", "--cpu=20", "--", bin}, args...)...)
	}
	var out limited
	out.Max = 8 << 20
	var stderr limited
	stderr.Max = 128 << 10
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return parseLayer(&out.Buffer)
}
func parseLayer(r io.Reader) (*TextLayer, error) {
	d := xml.NewDecoder(r)
	d.Strict = false
	layer := &TextLayer{}
	line := 0
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		v, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch v.Name.Local {
		case "page":
			for _, a := range v.Attr {
				f, _ := strconv.ParseFloat(a.Value, 32)
				if a.Name.Local == "width" {
					layer.Width = float32(f)
				}
				if a.Name.Local == "height" {
					layer.Height = float32(f)
				}
			}
		case "line":
			line++
		case "word":
			var w struct {
				X0   float32 `xml:"xMin,attr"`
				Y0   float32 `xml:"yMin,attr"`
				X1   float32 `xml:"xMax,attr"`
				Y1   float32 `xml:"yMax,attr"`
				Text string  `xml:",chardata"`
			}
			if e = d.DecodeElement(&w, &v); e != nil {
				return nil, e
			}
			if len(layer.Words) >= 25000 {
				return nil, errors.New("Text layer exceeds word limit")
			}
			if w.Text != "" && w.X1 > w.X0 && w.Y1 > w.Y0 {
				layer.Words = append(layer.Words, Word{w.Text, TextBox{w.X0, w.Y0, w.X1, w.Y1}, line})
			}
		}
	}
	if layer.Width <= 0 || layer.Height <= 0 || math.IsNaN(float64(layer.Width+layer.Height)) {
		return nil, errors.New("Invalid page geometry")
	}
	return layer, nil
}
func NormalizedBox(b TextBox, w, h float32, rot int) TextBox {
	x0, y0, x1, y1 := b.X0/w, b.Y0/h, b.X1/w, b.Y1/h
	switch rot % 360 {
	case 90:
		return TextBox{1 - y1, x0, 1 - y0, x1}
	case 180:
		return TextBox{1 - x1, 1 - y1, 1 - x0, 1 - y0}
	case 270:
		return TextBox{y0, 1 - x1, y1, 1 - x0}
	}
	return TextBox{x0, y0, x1, y1}
}
func (l *TextLayer) Nearest(x, y float32, rotation int, strict bool) int {
	if l == nil {
		return -1
	}
	idx := -1
	best := float32(math.MaxFloat32)
	for i, w := range l.Words {
		b := NormalizedBox(w.Box, l.Width, l.Height, rotation)
		dx := max(b.X0-x, 0, x-b.X1)
		dy := max(b.Y0-y, 0, y-b.Y1)
		if strict && (dx > .012 || dy > .012) {
			continue
		}
		dist := dx*dx + dy*dy*5
		if dist < best {
			idx, best = i, dist
		}
	}
	return idx
}
func WriteAnnotatedPDF(ctx context.Context, b *Book, marks []Annotation, dest string) error {
	if b.Format != "pdf" || b.HasJS {
		return errors.New("This PDF cannot be exported with annotations")
	}
	if _, e := os.Lstat(dest); !os.IsNotExist(e) {
		return errors.New("Choose a new PDF filename")
	}
	st, e := os.Stat(b.Path)
	if e != nil || fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano()) != b.Fingerprint {
		return errors.New("PDF changed since it was opened")
	}
	tmp, e := os.MkdirTemp(filepath.Dir(dest), ".baca-export-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "annotated.pdf")
	steps := []map[string]any{{"tool": "doc_open", "args": map[string]any{"path": b.Path}}}
	for _, m := range marks {
		if m.Fingerprint != b.Fingerprint || m.Page < 1 || m.Page > b.Pages || len(m.Boxes) == 0 {
			continue
		}
		if m.Kind == "bookmark" {
			title := []rune(strings.Join(strings.Fields(m.Quote), " "))
			if len(title) > 180 {
				title = title[:180]
			}
			steps = append(steps, map[string]any{"tool": "bookmark_add", "args": map[string]any{"doc": 1, "page": m.Page, "title": string(title), "top": m.Boxes[0].Y0, "left": m.Boxes[0].X0}})
		}
		quads := make([][8]float32, 0, len(m.Boxes))
		for _, r := range m.Boxes {
			quads = append(quads, [8]float32{r.X0, r.Y0, r.X1, r.Y0, r.X0, r.Y1, r.X1, r.Y1})
		}
		color := "yellow"
		if m.Kind == "bookmark" {
			color = "blue"
		}
		steps = append(steps, map[string]any{"tool": "comment_add", "args": map[string]any{"doc": 1, "page": m.Page, "type": "highlight", "quads": quads, "color": color, "contents": m.Quote}})
	}
	steps = append(steps, map[string]any{"tool": "doc_save", "args": map[string]any{"doc": 1, "path": out}})
	raw, e := json.Marshal(steps)
	if e != nil {
		return e
	}
	script := filepath.Join(tmp, "annotations.json")
	if e = os.WriteFile(script, raw, 0600); e != nil {
		return e
	}
	data, e := Command(ctx, "pdfcraft-cli", "run", "--script", script, "--report")
	if e != nil {
		return e
	}
	var report struct{ Ok bool }
	if json.Unmarshal(data, &report) != nil || !report.Ok {
		return errors.New("PdfCraft could not save all annotations")
	}
	if _, e = os.Stat(out); e != nil {
		return e
	}
	return os.Link(out, dest) // atomic publication without replacing existing files
}
