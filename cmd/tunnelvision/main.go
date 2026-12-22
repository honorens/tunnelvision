// Command tunnelvision sets up a VPN server over SSH from a terminal.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/skip2/go-qrcode"
	"golang.org/x/term"

	"github.com/honorens/tunnelvision"
	"github.com/honorens/tunnelvision/internal/clients"
	"github.com/honorens/tunnelvision/internal/deploy"
)

const usage = `tunnelvision — your own VPN server in a few minutes

  tunnelvision                              guided setup: just answer the questions
  tunnelvision install [flags] <server>     set up or update a server
  tunnelvision link <server>                show the link and QR code again
  tunnelvision uninstall <server>           remove tunnelvision from the server
  tunnelvision bundle <file.tar.gz>         write the server files (used for releases)
  tunnelvision version

<server> is an address such as 203.0.113.7, admin@203.0.113.7 or root@vpn.example.com:2222.

Flags:
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(os.Stderr, "\nStopped. It is safe to run the setup again.")
		os.Exit(130)
	default:
		os.Exit(1)
	}
}

type cli struct {
	ui
	installer   *deploy.Installer
	request     deploy.Request
	keyFile     string
	fingerprint string
}

func run(ctx context.Context, args []string, stdin *os.File, stdout, stderr io.Writer) error {
	c := &cli{ui: newUI(stdin, stdout, stderr)}
	command := "install"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}

	flags := flag.NewFlagSet("tunnelvision", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, usage)
		flags.PrintDefaults()
		fmt.Fprint(stderr, "\nFor scripts, set the password in TUNNELVISION_PASSWORD.\n")
	}
	flags.StringVar(&c.request.Domain, "domain", "", "your own `name`, for example vpn.example.com (default: a free automatic one)")
	flags.StringVar((*string)(&c.request.Mode), "mode", "", "`tls or reality` (default: tls)")
	flags.StringVar(&c.keyFile, "key", "", "private SSH key `file` (default: your usual keys)")
	flags.StringVar(&c.fingerprint, "fingerprint", "", "expected `SHA256:…` of the server, instead of asking")
	flags.BoolVar(&c.request.NewLink, "new-link", false, "replace all keys; old links stop working")
	flags.BoolVar(&c.request.AllowRU, "allow-ru", false, "do not block Russian sites on the server (applies to new links)")
	if err := flags.Parse(args); err != nil {
		return err
	}

	switch command {
	case "install", "link", "uninstall":
		if flags.NArg() > 1 {
			flags.Usage()
			return errors.New("too many arguments")
		}
		c.request.Server = flags.Arg(0)
		err := c.serverCommand(ctx, command)
		if err != nil && ctx.Err() == nil {
			c.problem(err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	case "bundle":
		if flags.NArg() != 1 {
			flags.Usage()
			return errors.New("missing file name")
		}
		return writeBundle(flags.Arg(0))
	case "version":
		fmt.Fprintln(stdout, tunnelvision.Version())
		return nil
	case "help":
		flags.Usage()
		return nil
	}
	flags.Usage()
	return fmt.Errorf("unknown command %q", command)
}

func (c *cli) serverCommand(ctx context.Context, command string) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	c.installer = &deploy.Installer{KnownHosts: deploy.KnownHosts{File: filepath.Join(config, "tunnelvision", "known_hosts")}}
	if home, err := os.UserHomeDir(); err == nil {
		c.installer.SSHDir = filepath.Join(home, ".ssh")
		c.installer.KnownHosts.Also = []string{filepath.Join(home, ".ssh", "known_hosts")}
	}
	c.request.Password = os.Getenv("TUNNELVISION_PASSWORD")
	if c.keyFile != "" {
		if c.request.Key, err = os.ReadFile(c.keyFile); err != nil {
			return &deploy.Problem{Code: "key_file", Title: "Cannot read the SSH key.", Fix: "Check the file name after -key.", Err: err}
		}
	}

	c.banner()
	if c.request.Server == "" {
		if err := c.askServer(command); err != nil {
			return err
		}
	}
	inspection, err := c.installer.Inspect(ctx, c.request)
	if err != nil {
		return err
	}
	if err := c.confirm(inspection, command); err != nil {
		return err
	}

	for {
		err := c.execute(ctx, command, inspection)
		p, ok := errors.AsType[*deploy.Problem](err)
		canRetry := ok && c.interactive && (p.Code == deploy.CodeAuth || p.Code == deploy.CodeSudoPassword || p.Code == deploy.CodeKeyLocked)
		if !canRetry {
			return err
		}
		if inspection.Request.Password != "" {
			c.problem(err)
		}
		inspection.Request.Password, err = c.askSecret(fmt.Sprintf("Password for %s: ", inspection.Request.Target()))
		if err != nil {
			return err
		}
	}
}

func (c *cli) execute(ctx context.Context, command string, i *deploy.Inspection) error {
	progress := c.startProgress()
	defer progress.stop()
	switch command {
	case "uninstall":
		if err := c.installer.Uninstall(ctx, i, progress.report); err != nil {
			return err
		}
		progress.finish()
		fmt.Fprintln(c.out, "tunnelvision was removed from the server.")
		return nil
	case "link":
		res, err := c.installer.Link(ctx, i, progress.report)
		if err != nil {
			return err
		}
		progress.finish()
		return c.showLink(res)
	default:
		res, err := c.installer.Install(ctx, i, progress.report)
		if err != nil {
			return err
		}
		progress.finish()
		return c.showLink(res)
	}
}

func (c *cli) askServer(command string) error {
	if !c.interactive {
		return &deploy.Problem{Code: "usage", Title: "No server given.", Fix: "Example: tunnelvision " + command + " root@203.0.113.7"}
	}
	fmt.Fprintln(c.out, "You need a server with Ubuntu or Debian. Its address and password are in the")
	fmt.Fprintln(c.out, "e-mail or control panel of your hosting provider.")
	fmt.Fprintln(c.out)
	for {
		server, err := c.ask("Server address: ")
		if err != nil {
			return err
		}
		c.request.Server = server
		if _, err := c.request.Normalize(); err != nil {
			c.problem(err)
			continue
		}
		break
	}
	if !strings.Contains(c.request.Server, "@") {
		user, err := c.ask("User name [root]: ")
		if err != nil {
			return err
		}
		c.request.User = user
	}
	if command != "install" || c.request.Domain != "" {
		return nil
	}
	for {
		domain, err := c.ask("Your domain [none, use a free automatic one]: ")
		if err != nil {
			return err
		}
		c.request.Domain = domain
		if _, err := c.request.Normalize(); err != nil {
			c.problem(err)
			continue
		}
		return nil
	}
}

func (c *cli) confirm(i *deploy.Inspection, command string) error {
	if c.fingerprint != "" && c.fingerprint != i.Fingerprint {
		return &deploy.Problem{
			Code: "fingerprint", Title: "The fingerprint of the server is different: " + i.Fingerprint,
			Fix: "Check the address. If it is correct, someone may be intercepting the connection.",
		}
	}
	if !i.Known && c.fingerprint == "" {
		fmt.Fprintf(c.out, "First connection to %s.\nFingerprint: %s\n", i.Address, i.Fingerprint)
		if !c.interactive {
			return &deploy.Problem{Code: "unknown_host", Title: "This server is not known yet.", Fix: "Pass -fingerprint " + i.Fingerprint + " if it is correct."}
		}
		if err := c.agree("Is this your server?"); err != nil {
			return err
		}
	}
	if command == "install" && i.DNS != nil {
		c.problem(i.DNS)
		if c.interactive {
			if err := c.agree("Continue anyway?"); err != nil {
				return err
			}
		}
	}
	if command == "uninstall" && c.interactive {
		return c.agree("Remove tunnelvision and its keys? All links stop working.")
	}
	return nil
}

func (c *cli) showLink(res *deploy.Result) error {
	if res.Warning != nil {
		c.problem(res.Warning)
	}
	if c.interactive {
		code, err := qrcode.New(res.Link, qrcode.Low)
		if err != nil {
			return err
		}
		fmt.Fprint(c.out, code.ToSmallString(false))
		fmt.Fprintln(c.out, "1. Get a VPN app:")
		for _, app := range clients.For(runtime.GOOS, runtime.GOARCH) {
			fmt.Fprintf(c.out, "   %-8s for %-14s %s\n", app.Name, app.Device, app.URL)
		}
		fmt.Fprint(c.out, "2. Scan the code with it, or import this link:\n\n")
	}
	fmt.Fprintln(c.stdout, res.Link)
	if c.interactive {
		fmt.Fprintln(c.out, "\n3. Connect.\n\nAnyone with this link can use your server: share it only privately.")
	}
	return nil
}

func writeBundle(name string) (err error) {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	return errors.Join(deploy.WriteBundle(w), w.Flush(), f.Close())
}

func isTerminal(f any) bool {
	file, ok := f.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}
