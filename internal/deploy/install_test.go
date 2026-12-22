package deploy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/honorens/tunnelvision"
)

// server is an SSH server that answers commands from a script instead of running them.
type server struct {
	address string
	signer  ssh.Signer
	run     func(command, stdin string) (stdout, stderr string, code uint32)

	mu     sync.Mutex
	logins int
}

const secret = "s3cret"

func startServer(t *testing.T, run func(command, stdin string) (string, string, uint32)) *server {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &server{address: l.Addr().String(), signer: signer, run: run}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *server) serve(conn net.Conn) {
	defer conn.Close()
	config := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		s.mu.Lock()
		s.logins++
		s.mu.Unlock()
		if string(p) != secret {
			return nil, errors.New("wrong password")
		}
		return nil, nil
	}}
	config.AddHostKey(s.signer)
	_, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for c := range chans {
		ch, reqs, err := c.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range reqs {
				if r.Type != "exec" {
					_ = r.Reply(false, nil)
					continue
				}
				_ = r.Reply(true, nil)
				var exec struct{ Command string }
				_ = ssh.Unmarshal(r.Payload, &exec)
				stdin, _ := io.ReadAll(ch)
				out, errOut, code := s.run(exec.Command, string(stdin))
				_, _ = io.WriteString(ch, out)
				_, _ = io.WriteString(ch.Stderr(), errOut)
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{code}))
				ch.Close()
			}
		}()
	}
}

// linux answers like a server where install.sh prints the given output.
func linux(uid, installOutput string, code uint32, seen *[]string) func(string, string) (string, string, uint32) {
	return func(command, stdin string) (string, string, uint32) {
		*seen = append(*seen, command)
		switch {
		case strings.Contains(command, "uname"):
			return "Linux\n" + uid + "\n3\n", "", 0
		case strings.Contains(command, "sudo -n true"):
			return "", "sudo: a password is required\n", 1
		case strings.Contains(command, "mktemp"):
			return "/tmp/upload\n", "", 0
		case strings.Contains(command, "sudo -S") && stdin != secret+"\n":
			return "", "sudo: 1 incorrect password attempt\n", 1
		}
		return installOutput, "pulling images\r50%\r100%\n", code
	}
}

func newInstaller(t *testing.T) *Installer {
	return &Installer{
		KnownHosts: KnownHosts{File: filepath.Join(t.TempDir(), "config", "known_hosts")},
		Resolver:   fakeDNS{"vpn.example.com": "127.0.0.1"},
		HTTPSPort:  1, // nothing listens there
	}
}

func problemCode(err error) string {
	if p, ok := errors.AsType[*Problem](err); ok {
		return p.Code
	}
	return ""
}

func TestInstall(t *testing.T) {
	var commands []string
	s := startServer(t, linux("0", "@tv step check\n@tv step docker\n@tv domain vpn.example.com\n@tv link vless://x@vpn.example.com:443#a b\n", 0, &commands))
	in := newInstaller(t)
	i, err := in.Inspect(t.Context(), Request{Server: s.address, Password: secret, Domain: "vpn.example.com", Mode: ModeReality, NewLink: true})
	if err != nil {
		t.Fatal(err)
	}
	if i.Known || i.DNS != nil || i.Fingerprint != ssh.FingerprintSHA256(s.signer.PublicKey()) {
		t.Fatalf("unexpected inspection: %+v", i)
	}
	if s.logins != 0 {
		t.Fatal("the password was sent before the server was confirmed")
	}

	var steps []Step
	var log []string
	res, err := in.Install(t.Context(), i, func(p Progress) {
		if p.Step != "" {
			steps = append(steps, p.Step)
		} else {
			log = append(log, p.Log)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Link != "vless://x@vpn.example.com:443#a b" || res.Domain != "vpn.example.com" {
		t.Errorf("unexpected result: %+v", res)
	}
	if res.Warning == nil || res.Warning.Code != "blocked" {
		t.Errorf("a closed port was not reported: %+v", res.Warning)
	}
	if want := []Step{StepConnect, StepCheck, StepDocker}; !slices.Equal(steps, want) {
		t.Errorf("steps %v, want %v", steps, want)
	}
	if want := []string{"pulling images", "50%", "100%"}; !slices.Equal(log, want) {
		t.Errorf("log %q, want %q", log, want)
	}
	last := commands[len(commands)-1]
	for _, want := range []string{"--mode", "reality", "--new-link", "vpn.example.com", "rm -rf"} {
		if !strings.Contains(last, want) {
			t.Errorf("%q is missing in %s", want, last)
		}
	}

	again, err := in.Inspect(t.Context(), Request{Server: s.address})
	if err != nil || !again.Known {
		t.Errorf("the server was not remembered: %+v, %v", again, err)
	}
}

func TestInstallProblems(t *testing.T) {
	for _, tt := range []struct {
		name, uid, password, output string
		code                        uint32
		want                        string
	}{
		{name: "wrong password", uid: "0", password: "wrong", want: CodeAuth},
		{name: "error of the installer", uid: "0", password: secret, output: "@tv step check\n@tv error port_busy Port 443 is busy.\n", code: 1, want: "port_busy"},
		{name: "connection lost", uid: "0", password: secret, output: "@tv step check\n", code: 1, want: "interrupted"},
		{name: "sudo works", uid: "1000", password: secret, output: "@tv step check\n@tv error docker Broken.\n", code: 1, want: "docker"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var commands []string
			s := startServer(t, linux(tt.uid, tt.output, tt.code, &commands))
			in := newInstaller(t)
			i, err := in.Inspect(t.Context(), Request{Server: s.address, Password: tt.password})
			if err != nil {
				t.Fatal(err)
			}
			_, err = in.Install(t.Context(), i, func(Progress) {})
			if got := problemCode(err); got != tt.want {
				t.Errorf("got %q (%v), want %q", got, err, tt.want)
			}
			if strings.Contains(strings.Join(commands, "\n"), secret) {
				t.Error("the password is visible in the process list of the server")
			}
		})
	}
}

func TestChangedHostKeyIsRefused(t *testing.T) {
	var commands []string
	s := startServer(t, linux("0", "", 0, &commands))
	in := newInstaller(t)
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := in.KnownHosts.add(s.address, key); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Inspect(t.Context(), Request{Server: s.address}); problemCode(err) != "host_changed" {
		t.Errorf("got %v", err)
	}
}

func TestCancel(t *testing.T) {
	block := make(chan struct{})
	started := make(chan struct{}, 1)
	s := startServer(t, func(string, string) (string, string, uint32) { started <- struct{}{}; <-block; return "", "", 0 })
	defer close(block)
	in := newInstaller(t)
	i, err := in.Inspect(t.Context(), Request{Server: s.address, Password: secret})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-started; cancel() }()
	if _, err := in.Install(ctx, i, func(Progress) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// install.sh copies a fixed list of files; the bundle has to contain exactly those.
func TestBundleMatchesInstaller(t *testing.T) {
	script, err := tunnelvision.Server.ReadFile("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^FILES=\((.*)\)$`).FindSubmatch(script)
	if m == nil {
		t.Fatal("FILES not found in install.sh")
	}
	want := strings.Fields(string(m[1]))
	slices.Sort(want)

	var buf bytes.Buffer
	if err := WriteBundle(&buf); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		top, _, _ := strings.Cut(h.Name, "/")
		got = append(got, top)
		if _, err := os.Stat(filepath.Join("..", "..", h.Name)); err != nil {
			t.Error(err)
		}
	}
	slices.Sort(got)
	if got = slices.Compact(got); !slices.Equal(got, want) {
		t.Errorf("bundle has %v, install.sh copies %v", got, want)
	}
}
