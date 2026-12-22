// Package deploy installs tunnelvision on a server over SSH.
//
// The usual sequence is Normalize, Inspect (who is this server?), then Install.
package deploy

import (
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Mode selects who terminates TLS on the server; see docs/advanced.md.
type Mode string

const (
	ModeDefault Mode = "" // keep the mode of the server, or TLS on a new one
	ModeTLS     Mode = "tls"
	ModeReality Mode = "reality"
)

const (
	defaultUser = "root"
	defaultPort = 22
)

// Request is what the user has to tell us. Only Server is mandatory.
type Request struct {
	Server   string // address, user@address, address:port or ssh://user@address:port
	User     string // default root
	Password string // SSH and sudo password, or the passphrase of PrivateKey
	Key      []byte // PEM private key; without Key and Password the user's own SSH keys are tried

	Domain  string // default: Server if it is a name, else <ip>.sslip.io
	Mode    Mode
	NewLink bool // replace the keys of an existing installation
	AllowRU bool // do not block Russian destinations on the server

	host string
	port int
}

// FieldError points at the input that has to be corrected.
type FieldError struct {
	Field   string // "server", "user", "domain" or "mode"
	Message string
}

func (e *FieldError) Error() string { return e.Message }

var (
	domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])$`)
	userPattern   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._@\\-]*$`)
)

// Normalize validates the request and splits Server into its parts.
func (r Request) Normalize() (Request, error) {
	server := strings.TrimPrefix(strings.TrimSpace(r.Server), "ssh ")
	server = strings.TrimSpace(server)
	if i := strings.Index(server, "://"); i >= 0 {
		server = server[i+len("://"):]
	}
	server = strings.TrimRight(server, "/")
	r.User = strings.TrimSpace(r.User)
	if i := strings.LastIndex(server, "@"); i >= 0 {
		r.User, server = server[:i], server[i+1:]
	}
	if r.User == "" {
		r.User = defaultUser
	}
	if server == "" {
		return r, &FieldError{"server", "Enter the address of your server."}
	}

	r.host, r.port = server, defaultPort
	if addr, err := netip.ParseAddr(strings.Trim(server, "[]")); err == nil {
		r.host = addr.Unmap().String()
	} else if host, port, err := net.SplitHostPort(server); err == nil {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return r, &FieldError{"server", "The port after “:” must be a number from 1 to 65535."}
		}
		r.host, r.port = host, n
	}
	if _, err := netip.ParseAddr(r.host); err != nil {
		r.host = cleanDomain(r.host)
		if !domainPattern.MatchString(r.host) && r.host != "localhost" {
			return r, &FieldError{"server", "This does not look like a server address. Example: 203.0.113.7"}
		}
	}
	if !userPattern.MatchString(r.User) {
		return r, &FieldError{"user", "This does not look like a user name. It is usually “root”."}
	}

	r.Domain = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(r.Domain), "https://"), "http://")
	r.Domain = cleanDomain(strings.TrimRight(r.Domain, "/"))
	if r.Domain != "" && !domainPattern.MatchString(r.Domain) {
		return r, &FieldError{"domain", "This does not look like a domain. Example: vpn.example.com"}
	}
	switch r.Mode {
	case ModeDefault, ModeTLS, ModeReality:
	default:
		return r, &FieldError{"mode", "The mode must be tls or reality."}
	}
	return r, nil
}

func cleanDomain(s string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
}

func (r Request) address() string { return net.JoinHostPort(r.host, strconv.Itoa(r.port)) }

// Target is the server as the user knows it, for messages.
func (r Request) Target() string {
	if r.port == defaultPort {
		return r.User + "@" + r.host
	}
	return r.User + "@" + r.address()
}
