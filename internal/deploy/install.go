package deploy

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/honorens/tunnelvision"
)

// Step is one visible part of the work.
type Step string

const (
	StepConnect Step = "connect"
	StepCheck   Step = "check"
	StepDocker  Step = "docker"
	StepConfig  Step = "config"
	StepStart   Step = "start"
	StepVerify  Step = "verify"
	StepRemove  Step = "remove"
)

// Steps lists the steps of an installation in order.
var Steps = []Step{StepConnect, StepCheck, StepDocker, StepConfig, StepStart, StepVerify}

// Title says what happens during the step.
func (s Step) Title() string {
	switch s {
	case StepConnect:
		return "Logging in"
	case StepCheck:
		return "Checking the server"
	case StepDocker:
		return "Preparing Docker"
	case StepConfig:
		return "Creating your keys"
	case StepStart:
		return "Starting the tunnel"
	case StepVerify:
		return "Getting a security certificate"
	case StepRemove:
		return "Removing tunnelvision"
	}
	return string(s)
}

// Progress is reported while an operation runs. Exactly one field is set.
type Progress struct {
	Step Step
	Log  string // one line of technical output
}

// Result is a finished installation.
type Result struct {
	Link    string // vless:// link for the VPN app; a secret
	Domain  string
	Warning *Problem // installed, but not reachable yet
}

// Install sets the server up, or updates it if it already is.
// It must only be called when the user has accepted i.Fingerprint or i.Known is set.
func (in *Installer) Install(ctx context.Context, i *Inspection, report func(Progress)) (*Result, error) {
	r := i.Request
	var args []string
	if r.Mode != ModeDefault {
		args = append(args, "--mode", string(r.Mode))
	}
	if r.NewLink {
		args = append(args, "--new-link")
	}
	// A domain that was only derived must not conflict with the one of an existing setup.
	domain := r.Domain
	env := map[string]string{"BLOCK_RU": "1"}
	if r.AllowRU {
		env["BLOCK_RU"] = "0"
	}
	if domain == "" {
		env["DEFAULT_DOMAIN"] = i.Domain
	} else {
		args = append(args, domain)
	}
	res, err := in.run(ctx, i, args, env, report)
	if err != nil {
		return nil, err
	}
	if res.Link == "" {
		return nil, errors.New("the server did not return a link")
	}
	if res.Warning == nil {
		res.Warning = in.probe(ctx, i.Address, res.Domain)
	}
	return res, nil
}

// Link fetches the link of an installed server.
func (in *Installer) Link(ctx context.Context, i *Inspection, report func(Progress)) (*Result, error) {
	return in.run(ctx, i, []string{"--link"}, nil, report)
}

// Uninstall removes tunnelvision and its keys from the server.
func (in *Installer) Uninstall(ctx context.Context, i *Inspection, report func(Progress)) error {
	_, err := in.run(ctx, i, []string{"--uninstall"}, nil, report)
	return err
}

// run uploads the server files and executes install.sh.
func (in *Installer) run(ctx context.Context, i *Inspection, args []string, env map[string]string, report func(Progress)) (*Result, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	report(Progress{Step: StepConnect})
	client, err := in.connect(ctx, i)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	defer context.AfterFunc(ctx, func() { client.Close() })()
	go keepAlive(ctx, client)

	res, err := deploy(client, i.Request, args, env, report)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return res, err
}

func deploy(client *ssh.Client, r Request, args []string, env map[string]string, report func(Progress)) (*Result, error) {
	who, err := output(client, "uname -s; id -u; for c in bash tar gzip; do command -v $c; done | wc -l", nil)
	facts := strings.Fields(who)
	if err != nil || len(facts) != 3 || facts[0] != "Linux" {
		return nil, remoteProblem("unsupported_os", "This is not a Linux server.")
	}
	if facts[2] != "3" {
		return nil, remoteProblem("unsupported_os", "This Linux system is too minimal: bash, tar or gzip is missing.")
	}

	sudo, stdin := "", ""
	if facts[1] != "0" {
		sudo = "sudo -n "
		if _, err := output(client, "sudo -n true", nil); err != nil {
			if r.Password == "" {
				return nil, &Problem{
					Code: CodeSudoPassword, Title: fmt.Sprintf("The user %s needs a password for administrator rights.", r.User),
					Fix: "Enter the password of this user, or log in as root.", Err: err,
				}
			}
			sudo, stdin = "sudo -S -p '' ", r.Password+"\n"
		}
	}

	var bundle bytes.Buffer
	if err := WriteBundle(&bundle); err != nil {
		return nil, err
	}
	dir, err := output(client, `d=$(mktemp -d) && tar -xzf - -C "$d" && echo "$d"`, &bundle)
	if err != nil {
		return nil, &Problem{
			Code: "upload", Title: "Could not copy the files to the server.",
			Fix: "Check that the disk of the server is not full, then try again.", Err: err,
		}
	}
	dir = strings.TrimSpace(dir)

	command := sudo + "env"
	for name, value := range env {
		command += " " + name + "=" + quote(value)
	}
	// sudo drops SSH_CONNECTION, which setup.sh needs so that the guard never blocks this user.
	command += ` SSH_CONNECTION="$SSH_CONNECTION" bash ` + quote(dir+"/install.sh") + " --events"
	for _, a := range args {
		command += " " + quote(a)
	}
	command += "; code=$?; rm -rf " + quote(dir) + "; exit $code"
	return execute(client, command, stdin, report)
}

// execute runs install.sh and follows its "@tv" events.
func execute(client *ssh.Client, command, stdin string, report func(Progress)) (*Result, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()
	session.Stdin = strings.NewReader(stdin)
	stdout, err := session.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := session.Start(posix(command)); err != nil {
		return nil, err
	}

	type line struct {
		text  string
		event bool
	}
	lines := make(chan line)
	done := make(chan struct{}, 2)
	read := func(src io.Reader, events bool) {
		defer func() { done <- struct{}{} }()
		s := bufio.NewScanner(src)
		s.Buffer(nil, 1<<20)
		s.Split(scanLines)
		for s.Scan() {
			text, isEvent := strings.CutPrefix(s.Text(), "@tv ")
			lines <- line{text, events && isEvent}
		}
		_, _ = io.Copy(io.Discard, src) // never block the server on an overlong line
	}
	go read(stdout, true)
	go read(stderr, false)
	go func() { <-done; <-done; close(lines) }()

	res := &Result{}
	var failure *Problem
	started, last := false, ""
	for l := range lines {
		if !l.event {
			if text := strings.TrimSpace(l.text); text != "" {
				last = text
				report(Progress{Log: text})
			}
			continue
		}
		started = true
		name, rest, _ := strings.Cut(l.text, " ")
		switch name {
		case "step":
			report(Progress{Step: Step(rest)})
		case "domain":
			res.Domain = rest
		case "link":
			res.Link = rest
		case "warn":
			code, message, _ := strings.Cut(rest, " ")
			res.Warning = remoteProblem(code, message)
		case "error":
			code, message, _ := strings.Cut(rest, " ")
			failure = remoteProblem(code, message)
		}
	}
	err = session.Wait()
	if failure != nil {
		if last != "" {
			failure.Err = errors.New(last)
		}
		return nil, failure
	}
	if err != nil && !started && stdin != "" {
		return nil, &Problem{
			Code: CodeSudoPassword, Title: "The server refused administrator rights.",
			Fix: "Check the password, or log in as root.", Err: errors.Join(err, errors.New(last)),
		}
	}
	if err != nil {
		return nil, &Problem{
			Code: "interrupted", Title: "The setup was interrupted.",
			Fix: "Try again: it continues safely where it stopped.", Err: err,
		}
	}
	return res, nil
}

// scanLines is bufio.ScanLines that also splits at the carriage returns of progress bars.
func scanLines(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func output(client *ssh.Client, command string, stdin io.Reader) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	session.Stdin = stdin
	var stderr bytes.Buffer
	session.Stderr = &stderr
	out, err := session.Output(posix(command))
	if err != nil && stderr.Len() > 0 {
		err = fmt.Errorf("%w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return string(out), err
}

// posix runs a command in sh, whatever the login shell of the user is.
func posix(command string) string { return "sh -c " + quote(command) }

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// probe checks from here that the server answers, which finds firewalls of hosting providers.
func (in *Installer) probe(ctx context.Context, address, domain string) *Problem {
	port := in.HTTPSPort
	if port == 0 {
		port = 443
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{
		ServerName: domain,
		// Only reachability matters and nothing is sent. The server has validated its own certificate
		// chain, and the trust store of an old phone may be outdated.
		InsecureSkipVerify: true, //nolint:gosec // see above
		VerifyConnection: func(s tls.ConnectionState) error {
			return s.PeerCertificates[0].VerifyHostname(domain)
		},
	}}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		return &Problem{
			Code:  "blocked",
			Title: "Your server works, but it cannot be reached from here.",
			Fix:   "Open ports 80 and 443 in the firewall of your hosting provider. Then the link starts to work by itself.",
			Err:   err,
		}
	}
	conn.Close()
	return nil
}

// WriteBundle writes the server files as a .tar.gz.
func WriteBundle(w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	err := fs.WalkDir(tunnelvision.Server, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(tunnelvision.Server, path)
		if err != nil {
			return err
		}
		mode := int64(0o644)
		if strings.HasSuffix(path, ".sh") {
			mode = 0o755
		}
		// A fixed time keeps the archive reproducible.
		h := &tar.Header{Name: path, Mode: mode, Size: int64(len(data)), ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	})
	return errors.Join(err, tw.Close(), gz.Close())
}
