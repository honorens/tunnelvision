package deploy

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestNormalize(t *testing.T) {
	for _, tt := range []struct {
		name, server, user, domain   string
		wantTarget, wantDomain, want string // want is the field with the error
	}{
		{name: "address", server: "203.0.113.7", wantTarget: "root@203.0.113.7"},
		{name: "spaces", server: " 203.0.113.7\n", wantTarget: "root@203.0.113.7"},
		{name: "ssh command", server: "ssh admin@203.0.113.7", wantTarget: "admin@203.0.113.7"},
		{name: "url", server: "ssh://admin@Example.COM:2222/", wantTarget: "admin@example.com:2222"},
		{name: "user in address wins", server: "admin@example.com", user: "root", wantTarget: "admin@example.com"},
		{name: "user field", server: "example.com", user: " ubuntu ", wantTarget: "ubuntu@example.com"},
		{name: "ipv6", server: "2001:db8::1", wantTarget: "root@2001:db8::1"},
		{name: "ipv6 with port", server: "[2001:db8::1]:2222", wantTarget: "root@[2001:db8::1]:2222"},
		{name: "domain cleaned", server: "203.0.113.7", domain: "https://VPN.example.com./", wantTarget: "root@203.0.113.7", wantDomain: "vpn.example.com"},
		{name: "punycode", server: "203.0.113.7", domain: "vpn.xn--e1afmkfd.xn--p1ai", wantTarget: "root@203.0.113.7", wantDomain: "vpn.xn--e1afmkfd.xn--p1ai"},
		{name: "empty", want: "server"},
		{name: "incomplete address", server: "203.0.113", want: "server"},
		{name: "bad port", server: "example.com:99999", want: "server"},
		{name: "option injection", server: "-oProxyCommand@example.com", want: "user"},
		{name: "bad domain", server: "203.0.113.7", domain: "my vpn", want: "domain"},
		{name: "shell in domain", server: "203.0.113.7", domain: "a.b;reboot", want: "domain"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Request{Server: tt.server, User: tt.user, Domain: tt.domain}.Normalize()
			field, _ := errors.AsType[*FieldError](err)
			if tt.want != "" {
				if field == nil || field.Field != tt.want {
					t.Fatalf("got error %v, want one about %q", err, tt.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.Target() != tt.wantTarget || r.Domain != tt.wantDomain {
				t.Errorf("got %q and domain %q", r.Target(), r.Domain)
			}
		})
	}
}

type fakeDNS map[string]string

func (f fakeDNS) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if a, ok := f[host]; ok {
		return []netip.Addr{netip.MustParseAddr(a)}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func TestCheckDomain(t *testing.T) {
	dns := fakeDNS{"good.example.com": "203.0.113.7", "old.example.com": "198.51.100.1"}
	for _, tt := range []struct{ name, server, address, domain, want, problem string }{
		{name: "own domain", server: "203.0.113.7", domain: "good.example.com", want: "good.example.com"},
		{name: "points elsewhere", server: "203.0.113.7", domain: "old.example.com", want: "old.example.com", problem: "dns_elsewhere"},
		{name: "missing", server: "203.0.113.7", domain: "new.example.com", want: "new.example.com", problem: "dns_missing"},
		{name: "automatic", server: "203.0.113.7", want: "203-0-113-7.sslip.io"},
		{name: "server name", server: "good.example.com", want: "good.example.com"},
		{name: "private address", server: "192.168.1.5", address: "192.168.1.5", want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Request{Server: tt.server, Domain: tt.domain}.Normalize()
			if err != nil {
				t.Fatal(err)
			}
			address := "203.0.113.7"
			if tt.address != "" {
				address = tt.address
			}
			got, p := checkDomain(t.Context(), dns, r, netip.MustParseAddr(address))
			code := ""
			if p != nil {
				code = p.Code
			}
			if got != tt.want || code != tt.problem {
				t.Errorf("got %q, problem %q", got, code)
			}
		})
	}
}
