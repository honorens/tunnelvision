// Package gui is the graphical installer. It looks like a drive through a road tunnel:
// sodium lamps on asphalt, highway lettering, and a green exit at the end.
package gui

import (
	"embed"
	"fmt"
	"image/color"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var (
	asphalt = rgb(0x14181b)
	surface = rgb(0x20262a)
	outline = rgb(0x46515a)
	chalk   = rgb(0xf4f1e8)
	muted   = rgb(0xa9b2b8)
	sodium  = rgb(0xffb02e)
	exit    = rgb(0x12805a)
	exitLit = rgb(0x4fe0a6)
	alarm   = rgb(0xff6b57)
	white   = rgb(0xffffff)
)

// Background is the color around the content, for system bars.
var Background = asphalt

const mono font.Typeface = "Overpass Mono"

//go:embed fonts/*.otf
var fontFiles embed.FS

func newTheme() (*material.Theme, error) {
	var faces []font.FontFace
	for _, f := range []struct {
		file string
		font font.Font
	}{
		{"overpass-regular", font.Font{Typeface: "Overpass"}},
		{"overpass-bold", font.Font{Typeface: "Overpass", Weight: font.Bold}},
		{"overpass-extrabold", font.Font{Typeface: "Overpass", Weight: font.ExtraBold}},
		{"overpass-mono-regular", font.Font{Typeface: mono}},
	} {
		data, err := fontFiles.ReadFile("fonts/" + f.file + ".otf")
		if err != nil {
			return nil, err
		}
		face, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("font %s: %w", f.file, err)
		}
		faces = append(faces, font.FontFace{Font: f.font, Face: face})
	}
	th := material.NewTheme()
	// Only the bundled fonts: the app looks the same everywhere, whatever is installed.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	th.Face = "Overpass"
	th.Palette = material.Palette{Bg: asphalt, Fg: chalk, ContrastBg: sodium, ContrastFg: asphalt}
	return th, nil
}

func title(th *material.Theme, s string) material.LabelStyle {
	l := material.Label(th, 30, s)
	l.Font.Weight = font.ExtraBold
	l.LineHeightScale = 1.1
	return l
}

func body(th *material.Theme, s string) material.LabelStyle {
	l := material.Label(th, 16, s)
	l.LineHeightScale = 1.35
	return l
}

func strong(th *material.Theme, s string) material.LabelStyle {
	l := body(th, s)
	l.Font.Weight = font.Bold
	return l
}

func hint(th *material.Theme, s string) material.LabelStyle {
	l := material.Label(th, 14, s)
	l.Color = muted
	l.LineHeightScale = 1.3
	return l
}

func code(th *material.Theme, s string, size unit.Sp) material.LabelStyle {
	l := material.Label(th, size, s)
	l.Font.Typeface = mono
	l.Color = muted
	l.WrapPolicy = text.WrapGraphemes
	return l
}

func selectable(l material.LabelStyle, s *widget.Selectable) material.LabelStyle {
	l.State = s
	l.SelectionColor = alpha(sodium, 0x60)
	return l
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{A: 0xff, R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c)}
}

func alpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// mix blends from a (t=0) to b (t=1).
func mix(a, b color.NRGBA, t float32) color.NRGBA {
	t = min(max(t, 0), 1)
	f := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}
