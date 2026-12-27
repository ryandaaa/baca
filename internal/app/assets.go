package app

import (
	"embed"
	"github.com/egoist/mygo/ui"
	"log"
	"strings"
)

//go:embed fonts/*
var fontFS embed.FS

//go:embed icons/*.svg
var iconFS embed.FS
var icons = map[string]*ui.SVG{}

func init() {
	entries, _ := iconFS.ReadDir("icons")
	for _, e := range entries {
		p, _ := iconFS.ReadFile("icons/" + e.Name())
		icons[strings.TrimSuffix(e.Name(), ".svg")] = ui.MustParseSVG(p)
	}
}
func fonts() {
	for name, file := range map[string]string{"Onest": "Onest-Regular.ttf", "Onest Bold": "Onest-Bold.ttf"} {
		p, _ := fontFS.ReadFile("fonts/" + file)
		if e := ui.RegisterFont(p, name); e != nil {
			log.Print(e)
		}
	}
}
