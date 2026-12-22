package gui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

const corner = unit.Dp(10)

func gap(dp unit.Dp) layout.Widget { return layout.Spacer{Height: dp, Width: dp}.Layout }

func rounded(gtx layout.Context, size image.Point, radius unit.Dp, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius)).Op(gtx.Ops))
}

func border(gtx layout.Context, size image.Point, inset, radius, width unit.Dp, c color.NRGBA) {
	d := gtx.Dp(inset)
	r := image.Rectangle{Min: image.Pt(d, d), Max: size.Sub(image.Pt(d, d))}
	shape := clip.UniformRRect(r, gtx.Dp(radius))
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: shape.Path(gtx.Ops), Width: float32(gtx.Dp(width))}.Op())
}

// panel puts w on a rounded background with the inner line of a road sign.
func panel(gtx layout.Context, fill, line color.NRGBA, inset unit.Dp, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			rounded(gtx, size, corner, fill)
			border(gtx, size, 4, corner-3, 1.5, line)
			return layout.Dimensions{Size: size}
		},
		func(gtx layout.Context) layout.Dimensions { return layout.UniformInset(inset).Layout(gtx, w) },
	)
}

// signButton is the main action: a road sign to press.
func signButton(gtx layout.Context, th *material.Theme, click *widget.Clickable, label string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		fill := sodium
		switch {
		case click.Pressed():
			fill = mix(sodium, asphalt, 0.2)
		case click.Hovered(), gtx.Focused(click):
			fill = mix(sodium, white, 0.3)
		}
		return panel(gtx, fill, alpha(asphalt, 0xc0), 17, func(gtx layout.Context) layout.Dimensions {
			l := material.Label(th, 18, label)
			l.Color, l.Font.Weight, l.Alignment = asphalt, font.ExtraBold, text.Middle
			return optical(gtx, l.Layout)
		})
	})
}

// optical centers a line of Overpass, whose letters sit high in their line.
func optical(gtx layout.Context, w layout.Widget) layout.Dimensions {
	defer op.Offset(image.Pt(0, gtx.Dp(2))).Push(gtx.Ops).Pop()
	return w(gtx)
}

// textButton is a secondary action.
func textButton(gtx layout.Context, th *material.Theme, click *widget.Clickable, label string) layout.Dimensions {
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		return layout.Inset{Top: 13, Bottom: 13}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := strong(th, label)
			l.Color = sodium
			if click.Hovered() || gtx.Focused(click) {
				l.Color = mix(sodium, white, 0.5)
			}
			return l.Layout(gtx)
		})
	})
}

// linkCard leads out of the app, to a download.
func linkCard(gtx layout.Context, th *material.Theme, click *widget.Clickable, name, detail string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		line := outline
		if click.Hovered() || gtx.Focused(click) {
			line = sodium
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				rounded(gtx, gtx.Constraints.Min, corner, surface)
				border(gtx, gtx.Constraints.Min, 0, corner, 1.5, line)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 14, Bottom: 12, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(strong(th, name).Layout),
						layout.Rigid(gap(8)),
						layout.Flexed(1, hint(th, detail).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := strong(th, "Download →")
							l.Color = sodium
							return l.Layout(gtx)
						}),
					)
				})
			},
		)
	})
}

// field is a labelled text input.
type field struct {
	widget.Editor
	label, placeholder, help string
	problem                  string
	mono                     bool
}

func (f *field) Layout(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(strong(th, f.label).Layout),
		layout.Rigid(gap(6)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			line, width := outline, unit.Dp(1)
			if gtx.Focused(&f.Editor) {
				line, width = sodium, 2
			}
			if f.problem != "" {
				line = alarm
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Min
					rounded(gtx, size, corner, surface)
					border(gtx, size, 0, corner, width, line)
					// The whole box focuses the input, not only the line of text.
					defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
					pointer.CursorText.Add(gtx.Ops)
					return layout.Dimensions{Size: size}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Top: 16, Bottom: 12, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						e := material.Editor(th, &f.Editor, f.placeholder)
						e.TextSize, e.HintColor, e.SelectionColor = 17, alpha(muted, 0x90), alpha(sodium, 0x60)
						if f.mono {
							e.TextSize, e.Font.Typeface = 13, mono
						}
						return e.Layout(gtx)
					})
				},
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := hint(th, f.help)
			if f.problem != "" {
				l = hint(th, f.problem)
				l.Color = alarm
			}
			if l.Text == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, l.Layout)
		}),
	)
}

func newField(label, placeholder, help string, kind key.InputHint) field {
	return field{
		Editor: widget.Editor{SingleLine: true, Submit: true, InputHint: kind},
		label:  label, placeholder: placeholder, help: help,
	}
}

// option is a switch with an explanation; the whole row can be pressed.
func option(gtx layout.Context, th *material.Theme, state *widget.Bool, label, help string) layout.Dimensions {
	return state.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Switch.Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(strong(th, label).Layout),
					layout.Rigid(hint(th, help).Layout),
				)
			}),
			layout.Rigid(gap(16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(48), gtx.Dp(28))
				track, knob, x := outline, chalk, gtx.Dp(4)
				if state.Value {
					track, knob, x = sodium, asphalt, size.X-gtx.Dp(24)
				}
				rounded(gtx, size, 14, track)
				if gtx.Focused(state) {
					border(gtx, size, 0, 14, 2, white)
				}
				defer op.Offset(image.Pt(x, gtx.Dp(4))).Push(gtx.Ops).Pop()
				rounded(gtx, image.Pt(gtx.Dp(20), gtx.Dp(20)), 10, knob)
				return layout.Dimensions{Size: size}
			}),
		)
	})
}

// notice shows a problem with its solution.
func notice(gtx layout.Context, th *material.Theme, c color.NRGBA, heading, advice string) layout.Dimensions {
	return panel(gtx, mix(asphalt, c, 0.13), alpha(c, 0xb0), 18, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := strong(th, heading)
				l.Color = mix(c, white, 0.3)
				return l.Layout(gtx)
			}),
			layout.Rigid(gap(4)),
			layout.Rigid(body(th, advice).Layout),
		)
	})
}

// lamp is the state of one step.
type lamp int

const (
	lampOff lamp = iota
	lampOn
	lampDone
	lampFailed
)

func stepRow(gtx layout.Context, th *material.Theme, state lamp, label, detail string) layout.Dimensions {
	return layout.Inset{Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(30), gtx.Dp(14))
				c := map[lamp]color.NRGBA{lampOff: outline, lampOn: sodium, lampDone: exitLit, lampFailed: alarm}[state]
				if state == lampOn {
					glow := image.Rectangle{Max: size}.Inset(-gtx.Dp(4))
					paint.FillShape(gtx.Ops, alpha(c, 0x38), clip.UniformRRect(glow, glow.Dy()/2).Op(gtx.Ops))
				}
				rounded(gtx, size, 7, c)
				return layout.Dimensions{Size: size}
			}),
			layout.Rigid(gap(16)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := body(th, label)
				switch state {
				case lampOff:
					l.Color = muted
				case lampOn, lampFailed:
					l.Font.Weight = font.Bold
				}
				return optical(gtx, l.Layout)
			}),
			layout.Rigid(hint(th, detail).Layout),
		)
	})
}
