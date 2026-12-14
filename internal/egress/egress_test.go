package egress

import (
	"net"
	"net/http"
	"testing"
)

// A chosen address binds only what leaves the computer for the internet: local
// servers still reach it, and an address of another family is of no use.
func TestSourceBindsOnlyWhatLeaves(t *testing.T) {
	t.Cleanup(func() { Set("") })
	if err := Set(" 192.168.1.50 "); err != nil {
		t.Fatal(err)
	}
	binds := func(addr string) bool { return source(addr) != nil }
	for _, addr := range []string{"203.0.113.7:443", "music.163.com:443"} {
		if !binds(addr) {
			t.Errorf("a request to %s should leave from the address chosen", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:8080", "10.0.0.5:443", "192.168.10.1:80", "[::1]:8080", "localhost:8080"} {
		if binds(addr) {
			t.Errorf("a request to %s should reach it from the system's choice", addr)
		}
	}
	if binds("[2606:4700::1111]:443") {
		t.Error("an IPv6 server cannot be reached from an IPv4 address")
	}
	if err := Set("2606:4700::1111"); err != nil {
		t.Fatal(err)
	}
	if binds("203.0.113.7:443") {
		t.Error("an IPv4 server cannot be reached from an IPv6 address")
	}
}

// What is not an address is refused, and leaves the address in use as it was.
func TestSetRefusesWhatIsNotAnAddress(t *testing.T) {
	t.Cleanup(func() { Set("") })
	if err := Set("192.168.1.50"); err != nil {
		t.Fatal(err)
	}
	if err := Set("music.163.com"); err == nil {
		t.Error("a name should be refused")
	}
	if source("203.0.113.7:443") == nil {
		t.Error("a refused address should leave the one in use")
	}
	if err := Set(""); err != nil {
		t.Fatal(err)
	}
	if source("203.0.113.7:443") != nil {
		t.Error("no address should let the system choose")
	}
}

// An address chosen goes out directly: a proxy would send it from the proxy's
// address instead.
func TestChosenAddressBypassesTheSystemProxy(t *testing.T) {
	t.Cleanup(func() { Set("") })
	req, err := http.NewRequest(http.MethodGet, "https://music.163.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Set("192.168.1.50"); err != nil {
		t.Fatal(err)
	}
	if u, err := proxy(req); err != nil || u != nil {
		t.Fatalf("a chosen address should go out directly, got %v, %v", u, err)
	}
}

// Auto-detection chooses a stable public IPv6 address over a temporary one,
// skips addresses that cannot reach the internet, and falls back to IPv4.
func TestLocalIPRanking(t *testing.T) {
	stable := localAddress{net.ParseIP("2409:8a55:40cb:a1f1:c769:db91:49f1:b3b2"), 64}
	temporary := localAddress{net.ParseIP("2409:8a55:40cb:a1f1:258c:31df:598f:6fbe"), 128}
	public4 := localAddress{net.ParseIP("8.8.8.8"), 24}
	bad := []localAddress{
		{net.ParseIP("192.168.10.51"), 24},
		{net.ParseIP("198.18.0.1"), 30},
		{net.ParseIP("100.64.1.2"), 10},
		{net.ParseIP("fd00::1"), 64},
		{net.ParseIP("fe80::1"), 64},
		{net.ParseIP("2001:db8::1"), 64},
	}
	all := append([]localAddress{temporary, public4}, bad...)
	if got := pickLocalIP(append(all, stable)); got != stable.ip.String() {
		t.Errorf("preferred %q, want the stable IPv6 address %q", got, stable.ip)
	}
	if got := pickLocalIP(all); got != temporary.ip.String() {
		t.Errorf("preferred %q, want the temporary IPv6 address %q", got, temporary.ip)
	}
	if got := pickLocalIP(append(bad, public4)); got != public4.ip.String() {
		t.Errorf("preferred %q, want the public IPv4 address %q", got, public4.ip)
	}
	if got := pickLocalIP(bad); got != "" {
		t.Errorf("picked %q among unusable addresses", got)
	}
}
