package reader

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"golang.org/x/net/html"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func safeName(s string) bool {
	return s != "" && !strings.Contains(s, "\\") && !strings.ContainsRune(s, 0) && !strings.HasPrefix(s, "/") && !strings.Contains(s, ":") && path.Clean(s) == strings.TrimSuffix(s, "/") && s != ".." && !strings.HasPrefix(s, "../")
}
func (b *Book) openArchive(ctx context.Context) error {
	z, e := zip.OpenReader(b.Path)
	if e != nil {
		return e
	}
	b.archive = z
	if len(z.File) > maxArchiveEntries {
		return errors.New("Too many archive entries")
	}
	b.entries = map[string]*zip.File{}
	var total uint64
	for _, f := range z.File {
		if e := ctx.Err(); e != nil {
			return e
		}
		if !safeName(f.Name) || f.Mode()&os.ModeSymlink != 0 {
			return errors.New("Unsafe archive entry")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if _, ok := b.entries[f.Name]; ok {
			return errors.New("Duplicate archive entry")
		}
		if f.UncompressedSize64 > MaxEntry || total > maxUnpacked-f.UncompressedSize64 {
			return errors.New("Archive exceeds unpacked size limit")
		}
		total += f.UncompressedSize64
		b.entries[f.Name] = f
	}
	if b.Format == "cbz" {
		type namedImage struct{ name, key string }
		var images []namedImage
		for n := range b.entries {
			if e := ctx.Err(); e != nil {
				return e
			}
			switch Extension(n) {
			case "jpg", "jpeg", "png", "webp":
				if !strings.HasPrefix(path.Base(n), ".") && !strings.HasPrefix(n, "__MACOSX/") {
					images = append(images, namedImage{n, naturalKey(n)})
				}
			}
		}
		// Compute natural numeric order once per entry, not once per
		// comparison. Ties use the full name for deterministic ordering.
		slices.SortFunc(images, func(a, b namedImage) int {
			if c := strings.Compare(a.key, b.key); c != 0 {
				return c
			}
			return strings.Compare(a.name, b.name)
		})
		b.Images = make([]string, len(images))
		for i, im := range images {
			b.Images[i] = im.name
		}
		b.Pages = len(b.Images)
		if b.Pages == 0 {
			return errors.New("No supported images in comic archive")
		}
		return nil
	}
	return b.epub(ctx)
}

var digits = regexp.MustCompile("[0-9]+")

func naturalKey(s string) string {
	return digits.ReplaceAllStringFunc(strings.ToLower(s), func(x string) string {
		if len(x) > 16 {
			return x
		}
		return strings.Repeat("0", 16-len(x)) + x
	})
}
func (b *Book) ReadEntry(n string, limit int64) ([]byte, error) {
	return b.ReadEntryContext(context.Background(), n, limit)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.reader.Read(p)
}
func (b *Book) ReadEntryContext(ctx context.Context, n string, limit int64) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	f, ok := b.entries[n]
	if !ok {
		return nil, fmt.Errorf("Missing archive entry %s", n)
	}
	if f.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("Entry exceeds size limit")
	}
	r, e := f.Open()
	if e != nil {
		return nil, e
	}
	defer r.Close()
	p, e := io.ReadAll(io.LimitReader(contextReader{ctx, r}, limit+1))
	if int64(len(p)) > limit {
		return nil, errors.New("Entry exceeds size limit")
	}
	return p, e
}
func resolveHref(base, href string) string {
	u, e := url.Parse(href)
	if e != nil || u.Scheme != "" || u.Host != "" || strings.HasPrefix(u.Path, "/") {
		return ""
	}
	p := path.Clean(path.Join(path.Dir(base), u.Path))
	if !safeName(p) {
		return ""
	}
	return p
}
func (b *Book) epub(ctx context.Context) error {
	p, e := b.ReadEntryContext(ctx, "META-INF/container.xml", 1<<20)
	if e != nil {
		return e
	}
	var c struct {
		Root []struct {
			File string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if e = xml.Unmarshal(p, &c); e != nil || len(c.Root) == 0 {
		return errors.New("Invalid EPUB container")
	}
	opf := c.Root[0].File
	p, e = b.ReadEntryContext(ctx, opf, 2<<20)
	if e != nil {
		return e
	}
	if _, ok := b.entries["META-INF/encryption.xml"]; ok { // Only standard obfuscated fonts are harmless, but encrypted books must fail closed.
		x, _ := b.ReadEntryContext(ctx, "META-INF/encryption.xml", 1<<20)
		if !bytes.Contains(x, []byte("http://www.idpf.org/2008/embedding")) || bytes.Contains(x, []byte("aes")) {
			return errors.New("Encrypted EPUB not supported")
		}
	}
	var pkg struct {
		Metadata struct {
			Title   string `xml:"title"`
			Creator string `xml:"creator"`
			Meta    []struct {
				Name    string `xml:"name,attr"`
				Content string `xml:"content,attr"`
			} `xml:"meta"`
		} `xml:"metadata"`
		Manifest []struct {
			ID    string `xml:"id,attr"`
			Href  string `xml:"href,attr"`
			Media string `xml:"media-type,attr"`
			Props string `xml:"properties,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			ID     string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"spine>itemref"`
	}
	if e = xml.Unmarshal(p, &pkg); e != nil {
		return e
	}
	if pkg.Metadata.Title != "" {
		b.Title = pkg.Metadata.Title
	}
	b.Author = pkg.Metadata.Creator
	refs := map[string]string{}
	for _, m := range pkg.Manifest {
		refs[m.ID] = resolveHref(opf, m.Href)
		if slices.Contains(strings.Fields(m.Props), "cover-image") {
			b.CoverPath = refs[m.ID]
		}
	}
	if b.CoverPath == "" {
		for _, m := range pkg.Metadata.Meta {
			if m.Name == "cover" {
				b.CoverPath = refs[m.Content]
			}
		}
	}
	var total int
	for _, s := range pkg.Spine {
		if s.Linear == "no" {
			continue
		}
		n := refs[s.ID]
		if n == "" {
			continue
		}
		raw, e := b.ReadEntryContext(ctx, n, 4<<20)
		if e != nil {
			return e
		}
		total += len(raw)
		if total > maxText {
			return errors.New("EPUB text exceeds limit")
		}
		ch, e := chapterContext(ctx, n, raw)
		if e != nil {
			return e
		}
		if ch.Title == "" {
			ch.Title = fmt.Sprintf("Chapter %d", len(b.Chapters)+1)
		}
		b.Chapters = append(b.Chapters, ch)
	}
	b.Pages = len(b.Chapters)
	if b.Pages == 0 {
		return errors.New("EPUB has no readable chapters")
	}
	return nil
}
func chapter(n string, data []byte) (Chapter, error) {
	return chapterContext(context.Background(), n, data)
}
func chapterContext(ctx context.Context, n string, data []byte) (Chapter, error) {
	root, e := html.Parse(contextReader{ctx, bytes.NewReader(data)})
	ch := Chapter{Path: n}
	if e != nil {
		return ch, e
	}
	var buf, textBuf strings.Builder
	flush := func(kind string) {
		s := strings.TrimSpace(buf.String())
		buf.Reset()
		if s != "" {
			ch.Blocks = append(ch.Blocks, Block{Text: s, Kind: kind})
			textBuf.WriteString(s)
			textBuf.WriteByte('\n')
			if kind == "heading" && ch.Title == "" {
				ch.Title = s
			}
		}
	}
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if ctx.Err() != nil {
			return
		}
		if x.Type == html.TextNode {
			first, _ := utf8.DecodeRuneInString(x.Data)
			if len(x.Data) > 0 && unicode.IsSpace(first) && buf.Len() > 0 && !strings.HasSuffix(buf.String(), " ") {
				buf.WriteByte(' ')
			}
			buf.WriteString(strings.Join(strings.Fields(x.Data), " "))
			if strings.HasSuffix(x.Data, " ") {
				buf.WriteByte(' ')
			}
			return
		}
		if x.Type == html.ElementNode {
			switch x.Data {
			case "head", "script", "style", "iframe", "object", "svg", "audio", "video", "nav":
				return
			case "img":
				flush("p")
				for _, a := range x.Attr {
					if a.Key == "src" {
						if p := resolveHref(n, a.Val); p != "" {
							ch.Blocks = append(ch.Blocks, Block{Kind: "image", Image: p})
						}
					}
				}
				return
			case "br":
				buf.WriteByte('\n')
				return
			case "h1", "h2", "h3", "h4", "h5", "h6", "p", "li", "blockquote", "pre", "div", "section", "article":
				flush("p")
				for c := x.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
				k := "p"
				if strings.HasPrefix(x.Data, "h") {
					k = "heading"
				}
				flush(k)
				return
			}
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if e := ctx.Err(); e != nil {
		return Chapter{}, e
	}
	flush("p")
	ch.Text = textBuf.String()
	return ch, nil
}
