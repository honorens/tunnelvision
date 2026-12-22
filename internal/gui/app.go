package gui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skip2/go-qrcode"

	"github.com/honorens/tunnelvision/internal/clients"
	"github.com/honorens/tunnelvision/internal/deploy"
)

// Backend does the work; *deploy.Installer in the real app.
type Backend interface {
	Inspect(context.Context, deploy.Request) (*deploy.Inspection, error)
	Install(context.Context, *deploy.Inspection, func(deploy.Progress)) (*deploy.Result, error)
}

// Options describe the device the app runs on.
type Options struct {
	Phone      bool               // no SSH keys on disk, and the VPN app is likely on this device
	Clients    []clients.App      // VPN apps to offer
	OpenURL    func(string) error // opens the browser or the app store; called from other goroutines
	Invalidate func()             // asks for a new frame; called from other goroutines
	Now        func() time.Time
}

type screen int

const (
	screenForm screen = iota
	screenConfirm
	screenWork
	screenDone
	screenProblem
)

const maxLog = 400 // lines

// App is the state of the window. All methods except post run on the event loop.
type App struct {
	backend Backend
	opts    Options
	theme   *material.Theme
	tunnel  tunnel
	updates chan func()

	screen     screen
	cancel     context.CancelFunc
	job        int // number of the current job; results of older ones are ignored
	inspection *deploy.Inspection
	step       deploy.Step
	stepSince  time.Time
	log        []string
	result     *deploy.Result
	qr         paint.ImageOp
	problem    *deploy.Problem

	server, user, password, domain, key field
	more                                widget.Clickable
	showMore                            bool
	reality, allowRU, replace           widget.Bool

	start, accept, back, stop, copyLink, copyLog, again, details widget.Clickable
	showDetails                                                  bool
	copiedAt                                                     time.Time
	linkText, fingerprint, logText                               widget.Selectable
	clients                                                      []widget.Clickable
	openByHand                                                   string // address that could not be opened
	list                                                         widget.List
}

// New creates the app.
func New(backend Backend, opts Options) (*App, error) {
	th, err := newTheme()
	if err != nil {
		return nil, err
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	a := &App{backend: backend, opts: opts, theme: th, updates: make(chan func(), 64)}
	a.clients = make([]widget.Clickable, len(opts.Clients))
	a.list.Axis = layout.Vertical
	a.server = newField("Server address", "203.0.113.7", "From the e-mail or control panel of your hosting provider.", key.HintURL)
	a.password = newField("Password", "", "", key.HintPassword)
	a.password.Mask = '•'
	if !opts.Phone {
		a.password.help = "Leave this empty if you log in with an SSH key from this computer."
	}
	a.domain = newField("Domain (optional)", "vpn.example.com", "No domain? Leave this empty and you get a free one automatically.", key.HintURL)
	a.user = newField("User name", "root", "", key.HintText)
	a.key = newField("SSH key (optional)", "-----BEGIN OPENSSH PRIVATE KEY-----", "Paste a private key to log in without a password. If the key has a passphrase, enter it as the password.", key.HintText)
	a.key.SingleLine, a.key.Submit, a.key.mono = false, false, true
	return a, nil
}

// post runs f on the event loop, unless the job was replaced in the meantime.
func (a *App) post(ctx context.Context, job int, f func()) {
	select {
	case a.updates <- func() {
		if job == a.job {
			f()
		}
	}:
		a.opts.Invalidate()
	case <-ctx.Done():
	}
}

func (a *App) begin() (context.Context, int) {
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.job++
	return ctx, a.job
}

func (a *App) show(s screen) {
	a.screen = s
	a.list.Position = layout.Position{}
}

func (a *App) request() deploy.Request {
	r := deploy.Request{
		Server:   a.server.Text(),
		User:     a.user.Text(),
		Password: a.password.Text(),
		Domain:   a.domain.Text(),
		Key:      []byte(strings.TrimSpace(a.key.Text())),
		NewLink:  a.replace.Value,
		AllowRU:  a.allowRU.Value,
	}
	if a.reality.Value {
		r.Mode = deploy.ModeReality
	}
	if len(r.Key) > 0 {
		r.Key = append(r.Key, '\n')
	}
	return r
}

func (a *App) submit() {
	r := a.request()
	a.server.problem, a.user.problem, a.domain.problem = "", "", ""
	if _, err := r.Normalize(); err != nil {
		if f, ok := errors.AsType[*deploy.FieldError](err); ok {
			switch f.Field {
			case "user":
				a.user.problem, a.showMore = f.Message, true
			case "domain":
				a.domain.problem = f.Message
			default:
				a.server.problem = f.Message
			}
			a.list.Position = layout.Position{}
			return
		}
	}
	ctx, job := a.begin()
	a.log, a.showDetails, a.result, a.inspection = nil, false, nil, nil
	a.setStep(deploy.StepConnect)
	a.show(screenWork)
	go func() {
		i, err := a.backend.Inspect(ctx, r)
		a.post(ctx, job, func() {
			if err != nil {
				a.fail(err)
				return
			}
			a.inspection = i
			if i.Known && i.DNS == nil {
				a.install()
				return
			}
			a.show(screenConfirm)
		})
	}()
}

func (a *App) install() {
	ctx, job := a.begin()
	i := a.inspection
	a.setStep(deploy.StepConnect)
	a.show(screenWork)
	go func() {
		res, err := a.backend.Install(ctx, i, func(p deploy.Progress) {
			a.post(ctx, job, func() {
				if p.Step != "" {
					a.setStep(p.Step)
					return
				}
				a.log = append(a.log, p.Log)
				if len(a.log) > maxLog {
					a.log = slices.Delete(a.log, 0, len(a.log)-maxLog)
				}
			})
		})
		a.post(ctx, job, func() {
			if err == nil {
				err = a.finish(res)
			}
			if err != nil {
				a.fail(err)
			}
		})
	}()
}

func (a *App) finish(res *deploy.Result) error {
	code, err := qrcode.New(res.Link, qrcode.Low)
	if err != nil {
		return err
	}
	code.DisableBorder = true
	// One pixel per module; the GPU scales it without blurring.
	a.qr = paint.NewImageOp(code.Image(len(code.Bitmap())))
	a.qr.Filter = paint.FilterNearest
	a.result = res
	a.linkText.SetText(res.Link)
	// The secrets are not needed any more.
	a.password.SetText("")
	a.key.SetText("")
	a.replace.Value = false
	a.show(screenDone)
	return nil
}

func (a *App) fail(err error) {
	a.problem = deploy.AsProblem(err)
	if a.problem.Err != nil {
		a.log = append(a.log, a.problem.Err.Error())
	}
	if a.problem.Code == deploy.CodeExists {
		a.showMore = true // the switch that the advice talks about
	}
	a.show(screenProblem)
}

func (a *App) setStep(s deploy.Step) {
	if a.step != s || a.screen != screenWork {
		a.stepSince = a.opts.Now()
	}
	a.step = s
}

func (a *App) home() {
	if a.cancel != nil {
		a.cancel()
	}
	a.job++
	a.show(screenForm)
}

// CanGoBack reports whether the back button should be handled; on the first screen it leaves the app.
func (a *App) CanGoBack() bool { return a.screen != screenForm }

// Back handles the back button of phones and the Escape key.
func (a *App) Back() {
	// Running work is only stopped with the Cancel button, not by accident.
	if a.screen != screenForm && a.screen != screenWork {
		a.home()
	}
}

// progress is the finished part of the work, from 0 to 1.
func (a *App) progress() float32 {
	return float32(max(slices.Index(deploy.Steps, a.step), 0)) / float32(len(deploy.Steps))
}

func (a *App) update(gtx layout.Context) {
	for {
		select {
		case f := <-a.updates:
			f()
			continue
		default:
		}
		break
	}
	submitted := false
	for _, f := range []*field{&a.server, &a.password, &a.domain, &a.user} {
		for {
			e, ok := f.Update(gtx)
			if !ok {
				break
			}
			switch e.(type) {
			case widget.ChangeEvent:
				f.problem = ""
			case widget.SubmitEvent:
				submitted = true
			}
		}
	}
	if a.more.Clicked(gtx) {
		a.showMore = !a.showMore
	}
	if a.start.Clicked(gtx) || submitted && a.screen == screenForm {
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
		gtx.Execute(key.FocusCmd{})
		a.submit()
	}
	if a.accept.Clicked(gtx) {
		a.install()
	}
	if a.back.Clicked(gtx) || a.stop.Clicked(gtx) {
		a.home()
	}
	if a.again.Clicked(gtx) {
		a.submit()
	}
	if a.details.Clicked(gtx) {
		a.showDetails = !a.showDetails
	}
	if a.copyLink.Clicked(gtx) {
		a.copy(gtx, a.result.Link)
	}
	for i := range a.clients {
		if a.clients[i].Clicked(gtx) {
			a.open(a.opts.Clients[i].URL)
		}
	}
	if a.copyLog.Clicked(gtx) {
		a.copy(gtx, strings.Join(a.log, "\n"))
	}
}

func (a *App) open(url string) {
	a.openByHand = ""
	job := a.job
	go func() {
		if err := a.opts.OpenURL(url); err != nil {
			a.post(context.Background(), job, func() { a.openByHand = url })
		}
	}()
}

func (a *App) copy(gtx layout.Context, s string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	a.copiedAt = gtx.Now
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(copiedFor)})
}

const copiedFor = 2 * time.Second

func (a *App) copyLabel(gtx layout.Context, label string) string {
	if gtx.Now.Sub(a.copiedAt) < copiedFor {
		return "Copied"
	}
	return label
}

// Layout draws the window; inset keeps the content clear of notches and system bars.
func (a *App) Layout(gtx layout.Context, inset layout.Inset) layout.Dimensions {
	a.update(gtx)
	m, frame := idle, time.Second/30
	switch a.screen {
	case screenWork:
		m, frame = driving, 0
	case screenDone:
		m, frame = arrived, 0
	case screenProblem:
		m = blocked
	}
	a.tunnel.step(gtx.Now, m, a.progress())
	if m != blocked || a.tunnel.speed > 0.01 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(frame)})
	}

	paint.Fill(gtx.Ops, asphalt)
	gtx.Constraints.Min = image.Point{}
	size := gtx.Constraints.Max
	if size.X >= gtx.Dp(760) {
		return layout.Flex{}.Layout(gtx,
			layout.Flexed(0.46, a.tunnel.Layout),
			layout.Flexed(0.54, func(gtx layout.Context) layout.Dimensions {
				inset.Left = 0
				return a.page(gtx, inset, 40)
			}),
		)
	}
	share := map[screen]float32{screenForm: 0.24, screenConfirm: 0.24, screenWork: 0.42, screenDone: 0.16, screenProblem: 0.24}[a.screen]
	view := int(float32(size.Y)*share) + gtx.Dp(inset.Top)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = view
			return a.tunnel.Layout(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			inset.Top = 0
			return a.page(gtx, inset, 22)
		}),
	)
}

// page scrolls the content of the screen and centers it when there is room.
func (a *App) page(gtx layout.Context, inset layout.Inset, margin unit.Dp) layout.Dimensions {
	rows := a.rows(gtx)
	gtx.Constraints.Min = gtx.Constraints.Max
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := material.List(a.theme, &a.list)
		l.AnchorStrategy = material.Overlay
		l.Indicator.MinorWidth, l.Indicator.Color = 4, alpha(muted, 0x60)
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return l.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
				side := layout.Inset{Left: margin, Right: margin}
				if i == 0 {
					side.Top = margin * 0.8
				}
				if i == len(rows)-1 {
					side.Bottom = margin
				}
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return side.Layout(gtx, rows[i])
			})
		})
	})
}

func (a *App) elapsed(now time.Time) string {
	d := now.Sub(a.stepSince)
	if d < 3*time.Second {
		return ""
	}
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}
