package app

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/ryandaaa/baca/internal/reader"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func Run() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Baca 0.1.0-dev3")
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--verify-file" {
		if e := verifyFile(os.Args[2]); e != nil {
			log.Fatal(e)
		}
		return
	}
	mygo.App.SetName("Baca")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	dir, e := os.UserConfigDir()
	if e != nil {
		log.Fatal(e)
	}
	a := newApp(filepath.Join(dir, "Baca"))
	defer a.close()
	mygo.App.SetOpenFileExtensions(reader.Formats...)
	mygo.App.OnOpenFile(func(path string) { a.open(path) })
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		if a.win != nil {
			a.win.Show()
			a.win.Focus()
		}
		for _, p := range args {
			if !filepath.IsAbs(p) {
				p = filepath.Join(wd, p)
			}
			a.open(p)
		}
	})
	mygo.App.WhenReady(func() {
		fonts()
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "Baca", Width: 1280, Height: 800, MinWidth: 720, MinHeight: 520, Content: ui.View(a.view)})
		a.win.OnLeaveFullScreen(func() { a.full = false; a.refresh() })
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			for _, p := range e.Paths {
				a.open(p)
			}
		})
		for _, p := range os.Args[1:] {
			if !strings.HasPrefix(p, "-") {
				a.open(p)
			}
		}
	})
	if e = mygo.App.Run(); e != nil {
		log.Fatal(e)
	}
}
