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

var chosen atomic.Pointer[net.TCPAddr]

var installed atomic.Bool

var resolvers = []string{"[2400:3200::1]:53", "[2400:3200:baba::1]:53"}

type resolved struct {
	ips []net.IP
	at  time.Time
}

var names sync.Map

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

func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	src, _ := source(addr).(*net.TCPAddr)
	if src == nil || src.IP.To4() != nil {
		d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, LocalAddr: src}
		return d.DialContext(ctx, network, addr)
	}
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

func plain(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	return d.DialContext(ctx, network, addr)
}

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

func proxy(req *http.Request) (*url.URL, error) {
	if chosen.Load() != nil {
		return nil, nil
	}
	return http.ProxyFromEnvironment(req)
}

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
		return c
	}
	if !elsewhere(ip) || (ip.To4() == nil) != (c.IP.To4() == nil) {
		return nil
	}
	return c
}

func elsewhere(ip net.IP) bool {
	return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast()
}
