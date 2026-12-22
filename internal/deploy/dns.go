package deploy

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Resolver is the part of net.Resolver that is needed here.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// automaticDomain needs no registration: sslip.io resolves names that contain an address.
func automaticDomain(ip netip.Addr) string {
	return strings.ReplaceAll(ip.String(), ".", "-") + ".sslip.io"
}

// checkDomain picks the domain and reports why it would not work, or nil.
func checkDomain(ctx context.Context, res Resolver, r Request, server netip.Addr) (string, *Problem) {
	domain := r.Domain
	if domain == "" {
		if _, err := netip.ParseAddr(r.host); err != nil && r.host != "localhost" {
			return r.host, nil // the name we have just connected to
		}
		if !server.Is4() || server.IsPrivate() || server.IsLoopback() {
			return "", nil // install.sh asks the server for its public address
		}
		return automaticDomain(server), nil
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	addrs, err := res.LookupNetIP(ctx, "ip4", domain)
	if err != nil || len(addrs) == 0 {
		return domain, &Problem{
			Code:  "dns_missing",
			Title: fmt.Sprintf("%s does not exist yet.", domain),
			Fix:   fmt.Sprintf("At your domain provider, add an A record: %s → %s. It can take a few minutes to work.", domain, server),
			Err:   err,
		}
	}
	for _, a := range addrs {
		if a.Unmap() == server {
			return domain, nil
		}
	}
	return domain, &Problem{
		Code:  "dns_elsewhere",
		Title: fmt.Sprintf("%s points to %s, not to your server.", domain, addrs[0].Unmap()),
		Fix:   fmt.Sprintf("At your domain provider, change the A record: %s → %s. If you use Cloudflare, turn the proxy (orange cloud) off.", domain, server),
	}
}

var _ Resolver = (*net.Resolver)(nil)
