package main

import (
	"net/url"
	"runtime"
	"sync"

	"gioui.org/app"
	"github.com/gioui-plugins/gio-plugins/hyperlink"
	"github.com/gioui-plugins/gio-plugins/hyperlink/giohyperlink"
)

// browser opens web addresses with the default program of the system.
type browser struct {
	window *app.Window
	mu     sync.Mutex
	link   *hyperlink.Hyperlink
}

// attach is called when the native window appears or changes; Android needs it to start other apps.
func (b *browser) attach(e app.ViewEvent) {
	if !e.Valid() {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	config := giohyperlink.NewConfigFromViewEvent(b.window, e)
	if b.link == nil {
		b.link = hyperlink.NewHyperlink(config)
		return
	}
	b.link.Configure(config)
}

func (b *browser) open(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.link == nil {
		return hyperlink.ErrNotReady
	}
	if runtime.GOOS == "ios" { // UIKit only works on the main thread
		b.window.Run(func() { err = b.link.Open(u) })
		return err
	}
	return b.link.Open(u)
}
