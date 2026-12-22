package gui

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/honorens/tunnelvision/internal/deploy"
)

func (a *App) rows(gtx layout.Context) []layout.Widget {
	switch a.screen {
	case screenConfirm:
		return a.confirmScreen()
	case screenWork:
		return a.workScreen(gtx)
	case screenDone:
		return a.doneScreen(gtx)
	case screenProblem:
		return a.problemScreen(gtx)
	}
	return a.formScreen()
}

func (a *App) formScreen() []layout.Widget {
	th := a.theme
	on := func(f *field) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return f.Layout(gtx, th) }
	}
	rows := []layout.Widget{
		title(th, "Your own VPN server").Layout,
		gap(22),
		on(&a.server), gap(18),
		on(&a.password), gap(18),
		on(&a.domain), gap(8),
		func(gtx layout.Context) layout.Dimensions {
			label := "More options"
			if a.showMore {
				label = "Fewer options"
			}
			return textButton(gtx, th, &a.more, label)
		},
	}
	if a.showMore {
		rows = append(rows, gap(8),
			on(&a.user), gap(18),
			on(&a.key), gap(18),
			func(gtx layout.Context) layout.Dimensions {
				return option(gtx, th, &a.reality, "Reality mode", "Hides the VPN better from strict networks.")
			}, gap(16),
			func(gtx layout.Context) layout.Dimensions {
				return option(gtx, th, &a.allowRU, "Allow Russian sites", "Normally they open directly, not through your server.")
			}, gap(16),
			func(gtx layout.Context) layout.Dimensions {
				return option(gtx, th, &a.replace, "Replace the existing setup", "Creates a new link. Links you already shared stop working.")
			}, gap(16),
		)
	}
	return append(rows, gap(6), func(gtx layout.Context) layout.Dimensions {
		return signButton(gtx, th, &a.start, "Set up my server")
	})
}

func (a *App) confirmScreen() []layout.Widget {
	th, i := a.theme, a.inspection
	rows := []layout.Widget{title(th, "Is this your server?").Layout, gap(18)}
	if i.Known {
		rows = []layout.Widget{title(th, "Check your domain").Layout, gap(18)}
	} else {
		rows = append(rows,
			func(gtx layout.Context) layout.Dimensions {
				return panel(gtx, surface, outline, 18, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(strong(th, i.Request.Target()).Layout),
						layout.Rigid(gap(10)),
						layout.Rigid(hint(th, "Fingerprint").Layout),
						layout.Rigid(selectable(code(th, i.Fingerprint, 14), &a.fingerprint).Layout),
					)
				})
			}, gap(14),
			hint(th, "You connect to this server for the first time. If your hosting provider shows a fingerprint (ED25519), compare it with this one.").Layout,
			gap(18),
		)
	}
	if i.DNS != nil {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return notice(gtx, th, sodium, i.DNS.Title, i.DNS.Fix)
		}, gap(18))
	}
	return append(rows,
		func(gtx layout.Context) layout.Dimensions {
			label := "Yes, continue"
			if i.DNS != nil {
				label = "Continue anyway"
			}
			return signButton(gtx, th, &a.accept, label)
		}, gap(4),
		func(gtx layout.Context) layout.Dimensions { return textButton(gtx, th, &a.back, "Go back") },
	)
}

func (a *App) workScreen(gtx layout.Context) []layout.Widget {
	th := a.theme
	rows := []layout.Widget{
		title(th, "Building your tunnel").Layout, gap(6),
		hint(th, "This usually takes two to five minutes. Keep the app open.").Layout, gap(14),
	}
	rows = append(rows, a.stepRows(gtx, lampOn)...)
	rows = append(rows, gap(6), func(gtx layout.Context) layout.Dimensions {
		return textButton(gtx, th, &a.stop, "Cancel")
	})
	return rows
}

func (a *App) stepRows(gtx layout.Context, current lamp) []layout.Widget {
	var rows []layout.Widget
	at := slices.Index(deploy.Steps, a.step)
	for i, s := range deploy.Steps {
		state, detail := lampOff, ""
		switch {
		case i < at:
			state = lampDone
		case i == at:
			state = current
			if current == lampOn {
				detail = a.elapsed(gtx.Now)
			}
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return stepRow(gtx, a.theme, state, s.Title(), detail)
		})
	}
	return rows
}

func (a *App) doneScreen(gtx layout.Context) []layout.Widget {
	th, res := a.theme, a.result
	rows := []layout.Widget{title(th, "Your VPN is ready").Layout, gap(16)}
	if res.Warning != nil {
		rows = []layout.Widget{
			title(th, "Almost there").Layout, gap(14),
			func(gtx layout.Context) layout.Dimensions {
				return notice(gtx, th, sodium, res.Warning.Title, res.Warning.Fix)
			}, gap(18),
		}
	}
	next := "Then scan the code with it, or copy the link and import it, and connect."
	if a.opts.Phone {
		next = "Then copy the link, choose “Import from clipboard” in the app and connect. Other devices can scan the code."
	}
	rows = append(rows,
		a.exitSign, gap(16),
		func(gtx layout.Context) layout.Dimensions {
			return signButton(gtx, th, &a.copyLink, a.copyLabel(gtx, "Copy the link"))
		}, gap(22),
		strong(th, "No VPN app yet? Get one:").Layout, gap(10),
	)
	for i, c := range a.opts.Clients {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return linkCard(gtx, th, &a.clients[i], c.Name, "for "+c.Device)
		}, gap(8))
	}
	if a.openByHand != "" {
		rows = append(rows,
			hint(th, "The browser did not open. Go to this address yourself:").Layout,
			selectable(code(th, a.openByHand, 13), &a.linkText).Layout, gap(8))
	}
	return append(rows,
		gap(6), body(th, next).Layout, gap(14),
		hint(th, "Anyone with this link can use your server, so share it only privately. To see it again, set up the same server once more: nothing changes on it.").Layout,
		gap(4),
		func(gtx layout.Context) layout.Dimensions {
			return textButton(gtx, th, &a.back, "Set up another server")
		},
	)
}

// exitSign is the green sign at the end of the tunnel; the way out is the QR code.
func (a *App) exitSign(gtx layout.Context) layout.Dimensions {
	th := a.theme
	return panel(gtx, exit, alpha(white, 0xd0), 20, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := strong(th, a.result.Domain)
				l.Color, l.Alignment, l.MaxLines = white, text.Middle, 2
				return l.Layout(gtx)
			}),
			layout.Rigid(gap(14)),
			layout.Rigid(a.qrCode),
		)
	})
}

func (a *App) qrCode(gtx layout.Context) layout.Dimensions {
	modules := a.qr.Size().X
	quiet := 4 // light modules around the code, required by the standard
	// Whole pixels per module keep the code sharp and easy to scan.
	scale := max(min(gtx.Constraints.Max.X, gtx.Dp(300))/(modules+2*quiet), 1)
	size := scale * (modules + 2*quiet)
	rounded(gtx, image.Pt(size, size), 6, white)
	defer op.Offset(image.Pt(scale*quiet, scale*quiet)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(scale*modules, scale*modules)}.Push(gtx.Ops).Pop()
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(float32(scale), float32(scale)))).Push(gtx.Ops).Pop()
	a.qr.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (a *App) problemScreen(gtx layout.Context) []layout.Widget {
	th, p := a.theme, a.problem
	rows := []layout.Widget{
		title(th, "The tunnel is blocked").Layout, gap(16),
		func(gtx layout.Context) layout.Dimensions { return notice(gtx, th, alarm, p.Title, p.Fix) },
		gap(18),
		func(gtx layout.Context) layout.Dimensions { return signButton(gtx, th, &a.back, "Change the details") },
		gap(4),
		func(gtx layout.Context) layout.Dimensions { return textButton(gtx, th, &a.again, "Try again") },
	}
	if len(a.log) == 0 {
		return rows
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		label := "Show technical details"
		if a.showDetails {
			label = "Hide technical details"
		}
		return textButton(gtx, th, &a.details, label)
	})
	if a.showDetails {
		// The end of the log is what explains the failure.
		lines := a.log[max(0, len(a.log)-30):]
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return a.box(gtx, surface, selectable(code(th, strings.Join(lines, "\n"), 12), &a.logText).Layout)
		}, func(gtx layout.Context) layout.Dimensions {
			return textButton(gtx, th, &a.copyLog, a.copyLabel(gtx, "Copy the details"))
		})
	}
	return rows
}

func (a *App) box(gtx layout.Context, c color.NRGBA, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rounded(gtx, gtx.Constraints.Min, corner, c)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(14)).Layout(gtx, w)
		},
	)
}
