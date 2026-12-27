package app

import (
	"github.com/ryandaaa/baca/internal/reader"
)

type Position struct {
	Path, Title, Author, Format                string
	Page, Total, Zoom, Rotation, Font, Measure int
	Line                                       float32
	Scroll                                     float32
	Updated                                    int64
	Bookmarks                                  []int
	Paged                                      bool
	PageOffset                                 float32
	EpubBlock                                  int `json:",omitempty"`
}
type State struct {
	InvertMode                  string
	Dark, Collapsed             bool
	Sidebar                     float32
	Roots                       []string
	Recent                      []Position
	UIScale                     int
	Canvas                      string
	Invert                      bool
	DefaultPaged                bool
	DefaultFont, DefaultMeasure int
	DefaultLine                 float32
	Annotations                 map[string][]reader.Annotation
}
