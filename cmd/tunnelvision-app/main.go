// Command tunnelvision-app is the graphical installer for desktops and phones.
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/honorens/tunnelvision/internal/clients"
	"github.com/honorens/tunnelvision/internal/deploy"
	"github.com/honorens/tunnelvision/internal/gui"
)

func main() {
	go func() {
		if err := run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run() error {
	phone := runtime.GOOS == "android" || runtime.GOOS == "ios"
	data, err := app.DataDir()
	if err != nil {
		return err
	}
	installer := &deploy.Installer{KnownHosts: deploy.KnownHosts{File: filepath.Join(data, "tunnelvision", "known_hosts")}}
	if home, err := os.UserHomeDir(); err == nil && !phone {
		installer.SSHDir = filepath.Join(home, ".ssh")
		installer.KnownHosts.Also = []string{filepath.Join(home, ".ssh", "known_hosts")}
	}

	var w app.Window
	w.Option(
		app.Title("Tunnelvision"),
		app.Size(940, 620),
		app.MinSize(340, 480),
		app.StatusColor(gui.Background),
		app.NavigationColor(gui.Background),
	)
	links := &browser{window: &w}
	ui, err := gui.New(installer, gui.Options{
		Phone:      phone,
		Clients:    clients.For(runtime.GOOS, runtime.GOARCH),
		OpenURL:    links.open,
		Invalidate: w.Invalidate,
	})
	if err != nil {
		return err
	}
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ViewEvent:
			links.attach(e)
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			event.Op(gtx.Ops, &w)
			for ui.CanGoBack() {
				ev, ok := gtx.Event(key.Filter{Name: key.NameBack}, key.Filter{Name: key.NameEscape})
				if !ok {
					break
				}
				if k, ok := ev.(key.Event); ok && k.State == key.Press {
					ui.Back()
				}
			}
			ui.Layout(gtx, layout.Inset{
				Top: e.Insets.Top, Bottom: e.Insets.Bottom,
				Left: e.Insets.Left, Right: e.Insets.Right,
			})
			e.Frame(gtx.Ops)
		}
	}
}
