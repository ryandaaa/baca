package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ryandaaa/baca/internal/reader"
	"os"
	"strings"
	"time"
)

func verifyFile(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	b, e := reader.OpenBook(ctx, path)
	if e != nil {
		return e
	}
	defer b.Close()
	result := map[string]any{"title": b.Title, "format": b.Format, "pages": b.Pages, "outline": len(b.Outline)}
	if b.Reflow() {
		result["first_chapter"] = b.Chapters[0].Title
	} else {
		bm, e := b.Render(ctx, 1, 110, 0)
		if e != nil {
			return e
		}
		w, h := bm.Size()
		result["width"] = w
		result["height"] = h
	}
	if b.Format != "cbz" {
		text, e := b.Text(ctx)
		if e != nil {
			return e
		}
		result["text_chars"] = len(strings.Join(text, ""))
	}
	if e := json.NewEncoder(os.Stdout).Encode(result); e != nil {
		return fmt.Errorf("verify: %w", e)
	}
	return nil
}
