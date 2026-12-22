package gui

import (
	"errors"
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/honorens/tunnelvision/internal/clients"
	"github.com/honorens/tunnelvision/internal/deploy"
)

var screenshots = flag.String("screenshots", "", "write every screen as a PNG file to this `directory`")

var errNoGPU = errors.New("this machine cannot render")

// scene is a screen with example data.
type scene struct {
	name  string
	phone bool
	setup func(*App) error
}

func scenes() []scene {
	inspection := func(dns *deploy.Problem) *deploy.Inspection {
		r, _ := deploy.Request{Server: "203.0.113.7"}.Normalize()
		return &deploy.Inspection{Request: r, Fingerprint: "SHA256:4mZ0hQbYyqfV1o5sJ3tXw8uRkE2nLcPd7aGiTfHvB9M", DNS: dns}
	}
	result := deploy.Result{
		Domain: "vpn.example.com",
		Link:   "vless://00000000-0000-4000-8000-000000000000@vpn.example.com:443?encryption=example&flow=xtls-rprx-vision&type=xhttp&path=%2Fexample%2F&security=tls#example",
	}
	form := func(a *App) error {
		a.server.SetText("203.0.113.7")
		a.password.SetText("correct horse")
		a.domain.SetText("vpn.example.com")
		return nil
	}
	return []scene{
		{name: "form", setup: form},
		{name: "form-phone", phone: true, setup: form},
		{name: "options-phone", phone: true, setup: func(a *App) error { a.showMore = true; return nil }},
		{name: "confirm-phone", phone: true, setup: func(a *App) error {
			a.inspection = inspection(&deploy.Problem{Title: "vpn.example.com does not exist yet.", Fix: "At your domain provider, add an A record: vpn.example.com → 203.0.113.7."})
			a.show(screenConfirm)
			return nil
		}},
		{name: "work", setup: work},
		{name: "work-phone", phone: true, setup: work},
		{name: "done", setup: func(a *App) error { return a.finish(&result) }},
		{name: "done-phone", phone: true, setup: func(a *App) error { return a.finish(&result) }},
		{name: "apps-phone", phone: true, setup: func(a *App) error {
			err := a.finish(&result)
			a.list.Position = layout.Position{First: 3, BeforeEnd: true}
			return err
		}},
		{name: "problem-phone", phone: true, setup: func(a *App) error {
			a.step = deploy.StepCheck
			a.fail(&deploy.Problem{Title: "Port 443 is already used by \"nginx\".", Fix: "Use a server without another website on it."})
			return nil
		}},
	}
}

func work(a *App) error {
	a.setStep(deploy.StepConfig)
	a.show(screenWork)
	return nil
}

// render draws the scene without a window.
func (s scene) render() (*image.RGBA, error) {
	size, scale := image.Pt(940, 620), float32(1.5)
	if s.phone {
		size, scale = image.Pt(390, 844), 2
	}
	now := time.Unix(1_700_000_000, 0)
	goos := "windows"
	if s.phone {
		goos = "android"
	}
	a, err := New(nil, Options{Phone: s.phone, Clients: clients.For(goos, "amd64"), Invalidate: func() {}, Now: func() time.Time { return now }})
	if err != nil {
		return nil, err
	}
	if err := s.setup(a); err != nil {
		return nil, err
	}
	px := image.Pt(int(float32(size.X)*scale), int(float32(size.Y)*scale))
	w, err := headless.NewWindow(px.X, px.Y)
	if err != nil {
		return nil, errors.Join(errNoGPU, err)
	}
	defer w.Release()
	var ops op.Ops
	var router input.Router
	// The second frame has settled state, such as scroll positions.
	for range 2 {
		ops.Reset()
		gtx := layout.Context{
			Ops: &ops, Now: now, Source: router.Source(),
			Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
			Constraints: layout.Exact(px),
		}
		a.Layout(gtx, layout.Inset{})
		router.Frame(&ops)
	}
	if err := w.Frame(&ops); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rectangle{Max: px})
	return img, w.Screenshot(img)
}

func TestScenes(t *testing.T) {
	for _, s := range scenes() {
		t.Run(s.name, func(t *testing.T) {
			img, err := s.render()
			if errors.Is(err, errNoGPU) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			colors := map[uint32]bool{}
			for i := 0; i < len(img.Pix); i += 4 * 97 {
				colors[uint32(img.Pix[i])<<16|uint32(img.Pix[i+1])<<8|uint32(img.Pix[i+2])] = true
			}
			if len(colors) < 20 {
				t.Errorf("the screen is almost empty: %d colors", len(colors))
			}
			if *screenshots != "" {
				if err := save(filepath.Join(*screenshots, s.name+".png"), img); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func save(name string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return errors.Join(enc.Encode(f, img), f.Close())
}
