package safehttp

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// NewEndpoint returns a client for one service the operator configured, such as a language model
// (ADR 0036). Unlike New it may reach private and loopback addresses, because self-hosted services
// live there, so it sends requests to that origin only and follows no redirect. Link-local
// addresses and the known cloud metadata addresses stay blocked. Never build one from a value a user can set.
func NewEndpoint(opts Options, base string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || checkURL(u) != nil {
		return nil, errors.New("safehttp: invalid endpoint URL")
	}
	c := newClient(opts, func(a netip.Addr) bool {
		a = a.Unmap()
		return a.IsValid() && !isMetadata(a) && !a.IsLinkLocalUnicast() && !a.IsMulticast() && !a.IsUnspecified()
	})
	c.http.Transport = originOnly{u.Scheme + "://" + strings.ToLower(u.Host), c.http.Transport}
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c, nil
}

// isMetadata matches cloud metadata services that are not link-local, and NAT64 addresses, which
// can stand for any IPv4 one.
func isMetadata(a netip.Addr) bool {
	return a == netip.AddrFrom4([4]byte{100, 100, 100, 200}) || a == netip.MustParseAddr("fd00:ec2::254") ||
		netip.MustParsePrefix("64:ff9b::/96").Contains(a)
}

// originOnly refuses every request to another origin, however the client is used.
type originOnly struct {
	origin string
	next   http.RoundTripper
}

func (o originOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	if o.origin != r.URL.Scheme+"://"+strings.ToLower(r.URL.Host) {
		return nil, fmt.Errorf("%w: not the configured service", ErrBlockedAddress)
	}
	return o.next.RoundTrip(r)
}
