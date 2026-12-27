package reader

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/net/html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var Formats = []string{"pdf", "docx", "doc", "odt", "rtf", "html", "htm", "md", "markdown", "txt", "tex", "epub", "cbz"}

const maxSource = 512 << 20
const maxArchiveEntries = 16000
const MaxEntry = 64 << 20
const maxUnpacked = 768 << 20
const maxText = 16 << 20
const maxPixels = 32_000_000
const bitmapSide = 2200

var engineGate = make(chan struct{}, 2)

func Extension(p string) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(p), ".")) }
func ValidFile(p string) bool   { return slices.Contains(Formats, Extension(p)) }

type Block struct{ Text, Kind, Image string }
type Chapter struct {
	Title, Path string
	Blocks      []Block
	Text        string
}
type OutlineItem struct {
	Title       string
	Page, Depth int
}
type Book struct {
	Path, Title, Author, Format, PDF, Work, Warning string
	CoverPath                                       string
	Pages                                           int
	PageRatio                                       float32
	Fingerprint                                     string
	HasJS                                           bool
	Outline                                         []OutlineItem
	Chapters                                        []Chapter
	Images                                          []string
	archive                                         *zip.ReadCloser
	entries                                         map[string]*zip.File
}

func (b *Book) Close() {
	if b == nil {
		return
	}
	if b.archive != nil {
		b.archive.Close()
	}
	if b.Work != "" {
		os.RemoveAll(b.Work)
	}
}
func (b *Book) Reflow() bool { return b.Format == "epub" }
func (b *Book) Location(n int) string {
	if !b.Reflow() {
		for _, item := range b.Outline {
			if item.Page == n {
				return item.Title
			}
		}
	}
	if b.Reflow() && n >= 1 && n <= len(b.Chapters) {
		return b.Chapters[n-1].Title
	}
	return fmt.Sprintf("Page %d", n)
}
func TitleFor(p string) string { return strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)) }
func engine(name string) (string, error) {
	if n := os.Getenv("BACA_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))); n != "" {
		return filepath.Abs(n)
	}
	if exe, e := os.Executable(); e == nil {
		p := filepath.Join(filepath.Dir(exe), "engines", name)
		if st, e := os.Stat(p); e == nil && st.Mode().IsRegular() {
			return p, nil
		}
	}
	p := filepath.Join("/usr/lib/baca/engines", name)
	if st, e := os.Stat(p); e == nil && st.Mode().IsRegular() {
		return p, nil
	}
	return "", fmt.Errorf("%s is missing; reinstall Baca", name)
}

type limited struct {
	bytes.Buffer
	Max int
}

func (w *limited) Write(p []byte) (int, error) {
	if len(p) > w.Max-w.Len() {
		return 0, errors.New("engine output limit exceeded")
	}
	return w.Buffer.Write(p)
}
func Command(ctx context.Context, name string, args ...string) ([]byte, error) {
	return commandWithFileLimit(ctx, name, 536870912, args...)
}
func commandWithFileLimit(ctx context.Context, name string, fileLimit int64, args ...string) ([]byte, error) {
	select {
	case engineGate <- struct{}{}:
		defer func() { <-engineGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	p, e := engine(name)
	if e != nil {
		return nil, e
	}
	child, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(child, p, args...)
	if runtime.GOOS == "linux" {
		if limit, e := exec.LookPath("prlimit"); e == nil {
			cmd = exec.CommandContext(child, limit, append([]string{"--as=2147483648", "--fsize=" + strconv.FormatInt(fileLimit, 10), "--cpu=40", "--", p}, args...)...)
		}
	}
	cmd.Env = append(os.Environ(), "WORDCRAFT_NO_PREFS=1", "WORDCRAFT_REGION=en-GB", "RUST_LOG=error")
	var out = limited{Max: maxText}
	var stderr = limited{Max: 128 << 10}
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	e = cmd.Run()
	if e != nil {
		if child.Err() != nil {
			return nil, child.Err()
		}
		str := strings.TrimSpace(stderr.String())
		if len(str) > 350 {
			str = str[:350]
		}
		if str == "" {
			str = e.Error()
		}
		return nil, fmt.Errorf("%s: %s", name, str)
	}
	return out.Bytes(), nil
}
func OpenBook(ctx context.Context, p string) (b *Book, err error) {
	p, err = filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxSource || !ValidFile(p) {
		return nil, errors.New("Unsupported file or file exceeds 512 MB")
	}
	b = &Book{Path: p, Title: TitleFor(p), Format: Extension(p), PageRatio: 1.414, Fingerprint: fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano())}
	owned := b
	defer func() {
		if err != nil {
			owned.Close()
		}
	}()
	if b.Format == "epub" || b.Format == "cbz" {
		err = b.openArchive(ctx)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	if b.Format == "pdf" {
		b.PDF = p
	} else {
		b.Work, err = os.MkdirTemp("", "baca-doc-")
		if err != nil {
			return nil, err
		}
		// Import via WordCraft, retain a temporary rendered PDF only.
		// Standalone HTML is sanitized to prevent script or external-resource loading.
		src := p
		if b.Format == "html" || b.Format == "htm" {
			if st.Size() > maxText {
				return nil, errors.New("HTML too large")
			}
			f, e := os.Open(p)
			if e != nil {
				return nil, e
			}
			raw, e := io.ReadAll(io.LimitReader(f, maxText+1))
			closeErr := f.Close()
			if e != nil {
				return nil, e
			}
			if closeErr != nil {
				return nil, closeErr
			}
			if len(raw) > maxText {
				return nil, errors.New("HTML too large")
			}

			clean, e := SanitizeHTML(raw)
			if e != nil {
				return nil, e
			}
			src = filepath.Join(b.Work, "input.html")
			if e = os.WriteFile(src, clean, 0600); e != nil {
				return nil, e
			}
		}
		b.PDF = filepath.Join(b.Work, "render.pdf")
		if _, err = Command(ctx, "wordcraft-cli", "convert", src, b.PDF); err != nil {
			return nil, err
		}
		if s, e := os.Stat(b.PDF); e != nil || s.Size() > maxSource || s.Size() < 16 {
			return nil, errors.New("Invalid rendered document")
		}
	}
	data, e := Command(ctx, "pdfcraft-cli", "info", b.PDF)
	if e != nil {
		return nil, e
	}
	var info struct {
		Title, Author string
		Pages         int
		Encrypted     bool
		Warnings      []string
		Bookmarks     int
		Javascript    bool
		FirstPage     []float32 `json:"first_page_pt"`
	}
	if e = json.Unmarshal(data, &info); e != nil {
		return nil, e
	}
	if info.Encrypted {
		return nil, errors.New("Password-protected PDF is not supported yet")
	}
	if info.Pages < 1 || info.Pages > 100000 {
		return nil, errors.New("Invalid page count")
	}
	b.Pages = info.Pages
	b.HasJS = info.Javascript
	if len(info.FirstPage) == 2 && info.FirstPage[0] > 0 && info.FirstPage[1] > 0 {
		b.PageRatio = info.FirstPage[1] / info.FirstPage[0]
	}
	if strings.TrimSpace(info.Title) != "" {
		b.Title = info.Title
	}
	b.Author = info.Author
	if info.Bookmarks > 0 && !info.Javascript {
		b.Outline = b.loadOutline(ctx)
	}
	if len(info.Warnings) > 0 {
		b.Warning = info.Warnings[0]
	}
	return b, nil
}
func SanitizeHTML(data []byte) ([]byte, error) {
	n, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	var prune func(*html.Node)
	prune = func(p *html.Node) {
		for c := p.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode {
				switch c.Data {
				case "script", "style", "iframe", "object", "embed", "link", "img", "audio", "video", "source", "base", "form", "meta", "svg":
					p.RemoveChild(c)
					c = next
					continue
				}
				c.Attr = nil
			}
			prune(c)
			c = next
		}
	}
	prune(n)
	var out bytes.Buffer
	e = html.Render(&out, n)
	return out.Bytes(), e
}
func (b *Book) Text(ctx context.Context) ([]string, error) {
	if b.Reflow() {
		r := make([]string, b.Pages)
		for i, ch := range b.Chapters {
			r[i] = ch.Text
		}
		return r, nil
	}
	if b.Format == "cbz" {
		return nil, nil
	}
	data, e := Command(ctx, "pdfcraft-cli", "text", b.PDF)
	if e != nil {
		return nil, e
	}
	if !utf8.Valid(data) {
		return nil, errors.New("Text extraction returned invalid UTF-8")
	}
	// Do not allocate a slice entry for every delimiter in malformed text.
	// The verified PDF page count bounds the number of retained passages.
	remaining := string(data)
	r := make([]string, b.Pages)
	for i := range r {
		var found bool
		r[i], remaining, found = strings.Cut(remaining, "\f")
		if !found {
			break
		}
	}

	return r, nil
}

// The engine's read-only outline adapter uses a bounded two-step report.
// PDF files with declared JavaScript are never opened in automation mode.
func (b *Book) loadOutline(ctx context.Context) []OutlineItem {
	temp, e := os.MkdirTemp("", "baca-outline-")
	if e != nil {
		return nil
	}
	defer os.RemoveAll(temp)
	script := []map[string]any{{"tool": "doc_open", "args": map[string]any{"path": b.PDF}}, {"tool": "bookmark_list", "args": map[string]any{"doc": 1, "limit": 1000}}}
	raw, _ := json.Marshal(script)
	p := filepath.Join(temp, "outline.json")
	if os.WriteFile(p, raw, 0600) != nil {
		return nil
	}
	data, e := Command(ctx, "pdfcraft-cli", "run", "--script", p, "--report")
	if e != nil {
		return nil
	}
	type node struct {
		Title    string
		Page     int
		Children []node
	}
	var report struct {
		Ok    bool
		Steps []struct{ Result []struct{ Bookmarks []node } }
	}
	if json.Unmarshal(data, &report) != nil || !report.Ok || len(report.Steps) < 2 || len(report.Steps[1].Result) == 0 {
		return nil
	}
	var out []OutlineItem
	var walk func([]node, int)
	walk = func(nodes []node, depth int) {
		if depth > 32 {
			return
		}
		for _, x := range nodes {
			if x.Page >= 1 && x.Page <= b.Pages && len(out) < 1000 {
				out = append(out, OutlineItem{x.Title, x.Page, depth})
			}
			walk(x.Children, depth+1)
		}
	}
	walk(report.Steps[1].Result[0].Bookmarks, 0)
	return out
}
