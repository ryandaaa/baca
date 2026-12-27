package reader

import (
	"strings"
	"testing"
)

func TestTextLayerReadingOrderAndRotation(t *testing.T) {
	l, e := parseLayer(strings.NewReader(`<doc><page width="100" height="200"><line><word xMin="10" yMin="20" xMax="30" yMax="40">First</word><word xMin="32" yMin="20" xMax="50" yMax="40">second</word></line><line><word xMin="10" yMin="60" xMax="30" yMax="80">next</word></line></page></doc>`))
	if e != nil || len(l.Words) != 3 {
		t.Fatalf("parse: %+v %v", l, e)
	}
	if l.Words[0].Line != l.Words[1].Line || l.Words[2].Line == l.Words[1].Line {
		t.Fatal("line grouping")
	}
	for _, angle := range []int{0, 90, 180, 270} {
		b := NormalizedBox(l.Words[0].Box, l.Width, l.Height, angle)
		if i := l.Nearest((b.X0+b.X1)/2, (b.Y0+b.Y1)/2, angle, true); i != 0 {
			t.Fatalf("rotation %d: word %d", angle, i)
		}
	}
	if l.Nearest(.99, .99, 0, true) != -1 {
		t.Fatal("whitespace selects a word")
	}
}
