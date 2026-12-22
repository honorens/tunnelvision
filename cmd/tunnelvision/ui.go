package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"

	"github.com/honorens/tunnelvision/internal/deploy"
)

// ui talks to people on out (stderr); only results go to stdout, so they can be piped.
type ui struct {
	stdin       *os.File
	lines       *bufio.Reader
	stdout, out io.Writer
	interactive bool
	amber, green,
	red, dim, off string
}

func newUI(stdin *os.File, stdout, stderr io.Writer) ui {
	u := ui{stdin: stdin, lines: bufio.NewReader(stdin), stdout: stdout, out: stderr}
	u.interactive = isTerminal(stdin) && isTerminal(stderr)
	if u.interactive && os.Getenv("NO_COLOR") == "" && enableColor(stderr) {
		u.amber, u.green, u.red, u.dim, u.off = "\x1b[33m", "\x1b[32m", "\x1b[31m", "\x1b[2m", "\x1b[0m"
	}
	return u
}

func (u *ui) banner() {
	if !u.interactive {
		return
	}
	fmt.Fprintf(u.out, `%[1]s
      .-"""""-.
    .' .-"""-. '.
   /  / .-"-. \  \     %[2]stunnelvision%[1]s
   | | |  %[3]s●%[1]s  | | |    %[4]syour own VPN server%[1]s
   | | |     | | |
%[2]s
`, u.amber, u.off, u.green, u.dim)
}

func (u *ui) ask(question string) (string, error) {
	fmt.Fprint(u.out, question)
	answer, err := u.lines.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("no answer: %w", err)
	}
	return strings.TrimSpace(answer), nil
}

func (u *ui) askSecret(question string) (string, error) {
	fmt.Fprint(u.out, question)
	secret, err := term.ReadPassword(int(u.stdin.Fd()))
	fmt.Fprintln(u.out)
	return string(secret), err
}

func (u *ui) agree(question string) error {
	answer, err := u.ask(question + " [y/N]: ")
	if err != nil {
		return err
	}
	switch strings.ToLower(answer) {
	case "y", "yes":
		return nil
	}
	return &deploy.Problem{Code: "declined", Title: "Nothing was changed.", Fix: "Run the command again when you are ready."}
}

func (u *ui) problem(err error) {
	if f, ok := errors.AsType[*deploy.FieldError](err); ok {
		fmt.Fprintf(u.out, "%s%s%s\n", u.red, f.Message, u.off)
		return
	}
	p := deploy.AsProblem(err)
	fmt.Fprintf(u.out, "\n%s✗ %s%s\n  %s\n", u.red, p.Title, u.off, p.Fix)
	if p.Err != nil {
		fmt.Fprintf(u.out, "  %sDetails: %v%s\n", u.dim, p.Err, u.off)
	}
	fmt.Fprintln(u.out)
}

// progress shows the running step; on a terminal with a moving light and the elapsed time.
type progress struct {
	ui     *ui
	mu     sync.Mutex
	step   deploy.Step
	since  time.Time
	ticker *time.Ticker
	quit   chan struct{}
	once   sync.Once
}

func (u *ui) startProgress() *progress {
	p := &progress{ui: u, ticker: time.NewTicker(120 * time.Millisecond), quit: make(chan struct{})}
	if u.interactive {
		go p.animate()
	}
	return p
}

func (p *progress) report(e deploy.Progress) {
	if e.Step == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.complete()
	p.step, p.since = e.Step, time.Now()
	if !p.ui.interactive {
		fmt.Fprintf(p.ui.out, "%s...\n", e.Step.Title())
	}
}

// complete marks the current step as done; p.mu is held.
func (p *progress) complete() {
	if p.step != "" && p.ui.interactive {
		fmt.Fprintf(p.ui.out, "\r\x1b[K%s✓%s %s\n", p.ui.green, p.ui.off, p.step.Title())
	}
	p.step = ""
}

func (p *progress) animate() {
	const lights = 5
	for frame := 0; ; frame++ {
		select {
		case <-p.quit:
			return
		case <-p.ticker.C:
		}
		p.mu.Lock()
		if p.step != "" {
			lane := []rune(strings.Repeat("·", lights))
			lane[frame%lights] = '●'
			fmt.Fprintf(p.ui.out, "\r\x1b[K%s%s%s %s %s%s%s", p.ui.amber, string(lane), p.ui.off,
				p.step.Title(), p.ui.dim, time.Since(p.since).Round(time.Second), p.ui.off)
		}
		p.mu.Unlock()
	}
}

func (p *progress) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.complete()
}

// stop ends the animation; a step that did not complete disappears.
func (p *progress) stop() {
	p.once.Do(func() {
		p.ticker.Stop()
		close(p.quit)
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.step != "" && p.ui.interactive {
			fmt.Fprint(p.ui.out, "\r\x1b[K")
		}
		p.step = ""
	})
}
