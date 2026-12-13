// Package egress sends the app's requests to the web from an address of the
// listener's choosing, such as one on the link that reaches a service from
// another country.
package egress

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// chosen is the address requests leave from, nil for the system's own choice.
var chosen atomic.Pointer[net.TCPAddr]

// installed says the standard transport already leaves from chosen.
var installed atomic.Bool

// resolvers answer the names that an address chosen of the listener's own
// looks up. The system's resolver may answer through a tunnel with addresses
// only the tunnel reaches, so a name is resolved here, from the address chosen
// itself.
var resolvers = []string{"[2400:3200::1]:53", "[2400:3200:baba::1]:53"}

// resolved is what a name stood for when it was last looked up.
type resolved struct {
	ips []net.IP
	at  time.Time
}

var names sync.Map

// Install makes the app's web requests, those of plugins included, leave from
// the address Set chooses. It takes the standard transport's place, so it
// happens once, before anything goes out.
func Install() {
	if installed.Swap(true) {
		return
	}
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return
	}
	t = t.Clone()
	t.DialContext = dial
	t.Proxy = proxy
	http.DefaultTransport = t
}

// Set is the address requests leave from, such as "192.168.1.50" or an IPv6
// address of this computer. With one, they go out from there, not through the
// system's proxy; empty leaves the choice to the system.
func Set(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		chosen.Store(nil)
		return nil
	}
	ip := net.ParseIP(addr)
	if ip == nil {
		return fmt.Errorf("%q is not an IP address", addr)
	}
	chosen.Store(&net.TCPAddr{IP: ip})
	return nil
}

// dial opens the connection to addr from the address chosen, where that is
// the one it should leave from.
func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	src, _ := source(addr).(*net.TCPAddr)
	if src == nil || src.IP.To4() != nil {
		d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, LocalAddr: src}
		return d.DialContext(ctx, network, addr)
	}
	// The address is of this computer's IPv6. A name of the internet is
	// resolved here, from that address, as the system's answer may only be
	// reachable through a tunnel; only addresses of that family are dialled.
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return plain(ctx, network, addr)
	}
	d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, LocalAddr: src}
	if ip := net.ParseIP(host); ip != nil {
		return d.DialContext(ctx, "tcp6", addr)
	}
	ips := resolve(ctx, src, host)
	if len(ips) == 0 {
		// Nothing reaches this name over IPv6, so it is left to the system.
		return plain(ctx, network, addr)
	}
	var last error
	for _, ip := range ips {
		conn, err := d.DialContext(ctx, "tcp6", net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// plain opens the connection the system's own routes and proxy decide.
func plain(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	return d.DialContext(ctx, network, addr)
}

// resolve is the IPv6 addresses of host, looked up from src and kept for a
// minute.
func resolve(ctx context.Context, src *net.TCPAddr, host string) []net.IP {
	if v, ok := names.Load(host); ok {
		r := v.(resolved)
		if time.Since(r.at) < time.Minute {
			return r.ips
		}
	}
	for _, server := range resolvers {
		r := &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{Timeout: 4 * time.Second, LocalAddr: &net.UDPAddr{IP: src.IP, Zone: src.Zone}}
				return d.DialContext(ctx, "udp6", server)
			},
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		ips, err := r.LookupIP(c, "ip6", host)
		cancel()
		if err == nil && len(ips) > 0 {
			names.Store(host, resolved{ips: ips, at: time.Now()})
			return ips
		}
	}
	return nil
}

// proxy keeps the system's proxy for requests, unless an address is chosen:
// those go out from it directly, or they would leave from the proxy's address
// instead.
func proxy(req *http.Request) (*url.URL, error) {
	if chosen.Load() != nil {
		return nil, nil
	}
	return http.ProxyFromEnvironment(req)
}

// source is the address to connect from for addr, or nil to let the system
// choose. Only a connection to somewhere else on the internet can leave from
// the address chosen, as one to this computer or its own networks must still
// reach it.
func source(addr string) net.Addr {
	c := chosen.Load()
	if c == nil {
		return nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil {
		// A server reached by name is out on the internet, as local
		// servers are reached by their address.
		return c
	}
	if !elsewhere(ip) || (ip.To4() == nil) != (c.IP.To4() == nil) {
		return nil
	}
	return c
}

// elsewhere reports whether a connection to ip leaves this computer for the
// internet.
func elsewhere(ip net.IP) bool {
	return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast()
}
