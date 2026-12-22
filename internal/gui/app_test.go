package gui

import (
	"context"
	"errors"
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/honorens/tunnelvision/internal/clients"
	"github.com/honorens/tunnelvision/internal/deploy"
)

type fakeBackend struct {
	inspection deploy.Inspection
	err        error
	installed  *deploy.Inspection
	hang       bool
}

func (f *fakeBackend) Inspect(_ context.Context, r deploy.Request) (*deploy.Inspection, error) {
	r, err := r.Normalize()
	if err != nil {
		return nil, err
	}
	i := f.inspection
	i.Request = r
	return &i, nil
}

func (f *fakeBackend) Install(ctx context.Context, i *deploy.Inspection, report func(deploy.Progress)) (*deploy.Result, error) {
	f.installed = i
	report(deploy.Progress{Step: deploy.StepDocker})
	report(deploy.Progress{Log: "pulling"})
	if f.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.err != nil {
		return nil, f.err
	}
	return &deploy.Result{Link: "vless://example", Domain: "vpn.example.com"}, nil
}

type harness struct {
	*App
	t      *testing.T
	router input.Router
	ops    op.Ops
	wake   chan struct{}
	opened chan string
}

func newHarness(t *testing.T, b *fakeBackend) *harness {
	h := &harness{t: t, wake: make(chan struct{}, 100), opened: make(chan string, 1)}
	a, err := New(b, Options{
		Clients:    []clients.App{{Name: "App", URL: "https://example.com/app"}},
		OpenURL:    func(url string) error { h.opened <- url; return errors.New("no browser") },
		Invalidate: func() { h.wake <- struct{}{} },
	})
	if err != nil {
		t.Fatal(err)
	}
	h.App = a
	return h
}

func (h *harness) frame() {
	h.ops.Reset()
	h.Layout(layout.Context{
		Ops: &h.ops, Now: time.Now(), Source: h.router.Source(),
		Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(400, 800)),
	}, layout.Inset{})
	h.router.Frame(&h.ops)
}

func (h *harness) waitFor(s screen) {
	h.t.Helper()
	timeout := time.After(10 * time.Second)
	for h.frame(); h.screen != s; h.frame() {
		select {
		case <-h.wake:
		case <-timeout:
			h.t.Fatalf("still on screen %d, want %d", h.screen, s)
		}
	}
}

func TestSetup(t *testing.T) {
	b := &fakeBackend{}
	h := newHarness(t, b)
	h.frame()
	h.start.Click()
	h.frame()
	if h.screen != screenForm || h.server.problem == "" {
		t.Fatal("an empty form was accepted")
	}

	h.server.SetText("admin@203.0.113.7")
	h.password.SetText("secret")
	h.start.Click()
	h.waitFor(screenConfirm)
	if b.installed != nil {
		t.Fatal("installation started before the server was confirmed")
	}
	h.accept.Click()
	h.waitFor(screenDone)
	if b.installed.Request.Target() != "admin@203.0.113.7" || b.installed.Request.Password != "secret" {
		t.Errorf("unexpected request: %+v", b.installed.Request)
	}
	if h.password.Text() != "" {
		t.Error("the password is still in memory after the setup")
	}
}

func TestKnownServerNeedsNoQuestions(t *testing.T) {
	h := newHarness(t, &fakeBackend{inspection: deploy.Inspection{Known: true}})
	h.server.SetText("203.0.113.7")
	h.start.Click()
	h.waitFor(screenDone)
}

func TestProblem(t *testing.T) {
	h := newHarness(t, &fakeBackend{
		inspection: deploy.Inspection{Known: true},
		err:        &deploy.Problem{Code: deploy.CodeExists, Title: "Exists", Err: errors.New("details")},
	})
	h.server.SetText("203.0.113.7")
	h.start.Click()
	h.waitFor(screenProblem)
	if !h.showMore || len(h.log) != 2 {
		t.Errorf("more options %v, log %q", h.showMore, h.log)
	}
	h.Back()
	h.waitFor(screenForm)
	if h.server.Text() == "" {
		t.Error("the form was cleared")
	}
}

func TestCancelIgnoresLateResults(t *testing.T) {
	h := newHarness(t, &fakeBackend{inspection: deploy.Inspection{Known: true}, hang: true})
	h.server.SetText("203.0.113.7")
	h.start.Click()
	h.waitFor(screenWork)
	h.Back()
	if h.screen != screenWork {
		t.Fatal("the back button stopped a running setup")
	}
	h.stop.Click()
	h.waitFor(screenForm)
	time.Sleep(50 * time.Millisecond)
	h.frame()
	if h.screen != screenForm {
		t.Errorf("a cancelled job changed the screen to %d", h.screen)
	}
}

func TestDownloadLink(t *testing.T) {
	h := newHarness(t, &fakeBackend{inspection: deploy.Inspection{Known: true}})
	h.server.SetText("203.0.113.7")
	h.start.Click()
	h.waitFor(screenDone)
	h.clients[0].Click()
	h.frame()
	if url := <-h.opened; url != "https://example.com/app" {
		t.Errorf("opened %q", url)
	}
	for deadline := time.Now().Add(5 * time.Second); h.openByHand == ""; h.frame() {
		if time.Now().After(deadline) {
			t.Fatal("the address is not shown when no browser opens")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
