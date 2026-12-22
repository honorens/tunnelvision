package deploy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const (
	dialTimeout       = 15 * time.Second
	keepAliveInterval = 15 * time.Second
)

// Inspection is what can be learned about a server before logging in.
type Inspection struct {
	Request     Request // normalized
	Fingerprint string  // SHA256:… of the host key
	Known       bool    // the host key was seen and accepted before
	Address     string  // IP address
	Domain      string  // the domain that will be used; empty if the server decides
	DNS         *Problem

	key ssh.PublicKey
}

// Installer talks to servers.
type Installer struct {
	KnownHosts KnownHosts
	Resolver   Resolver // default net.DefaultResolver
	HTTPSPort  int      // default 443, where the finished server is checked from outside
	// SSHDir holds the user's own keys (~/.ssh). Empty on phones.
	SSHDir string
}

func dial(ctx context.Context, r Request) (net.Conn, error) {
	d := net.Dialer{Timeout: dialTimeout}
	conn, err := d.DialContext(ctx, "tcp", r.address())
	if err == nil {
		return conn, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	p := &Problem{
		Code:  "unreachable",
		Title: fmt.Sprintf("Cannot reach %s.", r.address()),
		Fix:   "Check the address and your internet connection, and that the server is running.",
		Err:   err,
	}
	if dns, ok := errors.AsType[*net.DNSError](err); ok && dns.IsNotFound {
		p.Title = fmt.Sprintf("There is no server called %s.", r.host)
		p.Fix = "Check the spelling, or use the IP address from the e-mail of your hosting provider."
	}
	return nil, p
}

// Inspect finds out who answers at the address. No credentials are sent.
func (in *Installer) Inspect(ctx context.Context, r Request) (*Inspection, error) {
	r, err := r.Normalize()
	if err != nil {
		return nil, err
	}
	known, err := in.KnownHosts.keys(r.address())
	if err != nil {
		return nil, err
	}
	conn, err := dial(ctx, r)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	res := &Inspection{Request: r}
	errSeen := errors.New("host key seen")
	_ = conn.SetDeadline(time.Now().Add(dialTimeout))
	_, _, _, err = ssh.NewClientConn(conn, r.address(), &ssh.ClientConfig{
		User:              r.User,
		HostKeyAlgorithms: algorithms(known),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			res.key = key
			return errSeen
		},
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if res.key == nil {
		if len(known) > 0 && strings.Contains(err.Error(), "no common algorithm") {
			return nil, changedKey(r, err)
		}
		return nil, &Problem{
			Code:  "not_ssh",
			Title: fmt.Sprintf("%s answers, but not like a server that can be set up.", r.address()),
			Fix:   "Wait a minute if the server was just created. Otherwise check the address and the SSH port.",
			Err:   err,
		}
	}
	for _, k := range known {
		res.Known = res.Known || bytes.Equal(k.Marshal(), res.key.Marshal())
	}
	if len(known) > 0 && !res.Known {
		return nil, changedKey(r, nil)
	}
	res.Fingerprint = ssh.FingerprintSHA256(res.key)

	remote, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	if err != nil {
		return nil, err
	}
	ip := remote.Addr().Unmap()
	res.Address = ip.String()
	resolver := in.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	res.Domain, res.DNS = checkDomain(ctx, resolver, r, ip)
	return res, nil
}

func changedKey(r Request, err error) *Problem {
	return &Problem{
		Code:  "host_changed",
		Title: "This is not the same server as last time.",
		Fix: fmt.Sprintf("If you reinstalled it, remove %s from the known hosts file and try again. "+
			"If you did not, stop: someone may be intercepting the connection.", r.host),
		Err: err,
	}
}

// connect logs in to the server that was inspected, and to no other.
func (in *Installer) connect(ctx context.Context, i *Inspection) (*ssh.Client, error) {
	r := i.Request
	methods, closeAgent, err := in.authMethods(r)
	if err != nil {
		return nil, err
	}
	defer closeAgent()
	conn, err := dial(ctx, r)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(2 * dialTimeout))
	c, chans, reqs, err := ssh.NewClientConn(conn, r.address(), &ssh.ClientConfig{
		User:              r.User,
		Auth:              methods,
		HostKeyAlgorithms: algorithms([]ssh.PublicKey{i.key}),
		HostKeyCallback:   ssh.FixedHostKey(i.key),
	})
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			fix := "Check the user name and the password. They are in the e-mail or the control panel of your hosting provider."
			if len(r.Key) > 0 {
				fix = "The server does not accept this key. Check the user name and that the key belongs to this server."
			}
			return nil, &Problem{Code: CodeAuth, Title: "The server did not let us in.", Fix: fix, Err: err}
		}
		return nil, &Problem{
			Code: "ssh", Title: "The connection to the server broke.",
			Fix: "Check your internet connection and try again.", Err: err,
		}
	}
	_ = conn.SetDeadline(time.Time{})
	if !i.Known {
		if err := in.KnownHosts.add(r.address(), i.key); err != nil {
			c.Close()
			return nil, fmt.Errorf("remember the server: %w", err)
		}
		i.Known = true
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func (in *Installer) authMethods(r Request) (methods []ssh.AuthMethod, closeAgent func(), err error) {
	closeAgent = func() {}
	if len(bytes.TrimSpace(r.Key)) > 0 {
		signer, err := parseKey(r.Key, r.Password)
		if err != nil {
			return nil, closeAgent, err
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, closeAgent, nil
	}
	if r.Password != "" {
		answer := func(_, _ string, questions []string, _ []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range answers {
				answers[i] = r.Password
			}
			return answers, nil
		}
		methods = append(methods, ssh.Password(r.Password), ssh.KeyboardInteractive(answer))
	}
	// The user's own keys: also with a password, which may be meant for sudo.
	var signers []ssh.Signer
	if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" && in.SSHDir != "" {
		if conn, err := net.Dial("unix", sock); err == nil {
			closeAgent = func() { conn.Close() }
			if s, err := agent.NewClient(conn).Signers(); err == nil {
				signers = append(signers, s...)
			}
		}
	}
	if in.SSHDir != "" {
		for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			pem, err := os.ReadFile(filepath.Join(in.SSHDir, name))
			if err != nil {
				continue
			}
			if s, err := ssh.ParsePrivateKey(pem); err == nil {
				signers = append(signers, s)
			}
		}
	}
	if len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}
	return methods, closeAgent, nil
}

func parseKey(pem []byte, passphrase string) (ssh.Signer, error) {
	signer, err := ssh.ParsePrivateKey(pem)
	if _, locked := errors.AsType[*ssh.PassphraseMissingError](err); locked {
		if passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(pem, []byte(passphrase))
		}
		if err != nil {
			return nil, &Problem{
				Code: CodeKeyLocked, Title: "The SSH key is protected.",
				Fix: "Enter the passphrase of the key as the password.", Err: err,
			}
		}
	}
	if err != nil {
		return nil, &Problem{
			Code: "key_invalid", Title: "This is not a private SSH key.",
			Fix: "Paste the whole file, from “-----BEGIN” to “KEY-----”. The file name does not end in .pub.", Err: err,
		}
	}
	return signer, nil
}

// keepAlive keeps routers from dropping the connection while a step is silent.
func keepAlive(ctx context.Context, c *ssh.Client) {
	t := time.NewTicker(keepAliveInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, _, err := c.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				return
			}
		}
	}
}
