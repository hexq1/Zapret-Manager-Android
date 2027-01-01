package transport

import (
	"context"
	"net"
	"net/netip"
	"syscall"
	"testing"
)

func TestOriginalDestination(t *testing.T) {
	server := loopback(t)
	c, err := net.DialTCP("tcp4", nil, server.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	accepted, err := server.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()
	k := socketKey{server.Addr().(*net.TCPAddr).AddrPort(), c.LocalAddr().(*net.TCPAddr).AddrPort()}
	dst := netip.MustParseAddrPort("149.154.167.50:443")
	peer := flow{uid: 10001}
	owners := []flow{peer}
	inspect := func(context.Context, socketKey) (observation, error) { return observation{matches: owners}, nil }
	// With no NAT rule a real direct connection must be rejected on all kernels.
	if _, e := kernelLookup(accepted, inspect, nil)(t.Context(), k); e == nil {
		t.Fatal("direct connection approved")
	}
	run := func(key socketKey, addr netip.AddrPort, err error) bool {
		reader := func(socket net.Conn) (netip.AddrPort, error) {
			if socket != accepted {
				t.Fatal("wrong socket")
			}
			return addr, err
		}
		obs, e := originalLookup(accepted, inspect, reader, func(context.Context, netip.AddrPort, netip.AddrPort) (socketOwner, error) {
			return socketOwner{10001, 123}, nil
		})(t.Context(), key)
		if e != nil {
			return false
		}
		if len(obs.matches) != 1 || obs.matches[0] != (flow{peer.uid, dst}) {
			t.Fatal("wrong handoff")
		}
		return true
	}
	if !run(k, dst, nil) || owners[0] != peer {
		t.Fatal("owner-only lookup lost or modified")
	}
	if run(socketKey{k.remote, k.local}, dst, nil) || run(k, dst, syscall.ENOENT) || run(k, dst, syscall.EPERM) {
		t.Fatal("untrusted destination")
	}
	for _, bad := range []string{"127.0.0.1:443", "10.0.0.1:80", "[::ffff:149.154.167.50]:443", "[2001:b28:f23d::123]:443", "149.154.167.50:0"} {
		if run(k, netip.MustParseAddrPort(bad), nil) {
			t.Fatal(bad)
		}
	}
	owners = []flow{{uid: 10001, destination: netip.MustParseAddrPort("149.154.167.50:80")}}
	if run(k, dst, nil) {
		t.Fatal("conflicting destination")
	}
	owners = []flow{peer, peer}
	if run(k, dst, nil) {
		t.Fatal("ambiguous owner")
	}
}

func TestAndroidHandoff(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			host := "127.0.0.1"
			target := "149.154.167.50:443"
			if network == "tcp6" {
				host = "::1"
				target = "[2001:b28:f23d::123]:443"
			}
			l, e := net.ListenTCP(network, &net.TCPAddr{IP: net.ParseIP(host)})
			if e != nil {
				t.Fatal(e)
			}
			defer l.Close()
			c, e := net.DialTCP(network, nil, l.Addr().(*net.TCPAddr))
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			a, e := l.AcceptTCP()
			if e != nil {
				t.Fatal(e)
			}
			defer a.Close()
			p := fromRust(t)
			k := socketKey{l.Addr().(*net.TCPAddr).AddrPort(), c.LocalAddr().(*net.TCPAddr).AddrPort()}
			proxy := loopback(t)
			listener := listenerID{proxy.Addr().(*net.TCPAddr).AddrPort(), 123, p.proxyUID}
			inspect := func(context.Context, socketKey) (observation, error) {
				return observation{[]flow{{uid: 10001}}, p.owners, listener, "tgws"}, nil
			}
			dst := netip.MustParseAddrPort(target)
			read := func(net.Conn) (netip.AddrPort, error) { return dst, nil }
			f, e := p.resolve(t.Context(), k, listener, originalLookup(a, inspect, read, func(context.Context, netip.AddrPort, netip.AddrPort) (socketOwner, error) {
				return socketOwner{10001, 123}, nil
			}))
			if e != nil || f.destination != dst {
				t.Fatal("valid handoff failed", e)
			}
			// Payload is not evidence of redirection. A direct connection must
			// never get as far as the listener, even if it supplies a valid address.
			if _, e = c.Write([]byte(target)); e != nil {
				t.Fatal(e)
			}
			if e = p.acceptRedirected(t.Context(), a, listener, inspect, nil); e != denied {
				t.Fatal("direct connection", e)
			}
		})
	}
}

// NAT destination, inventory and client-owner reader are explicitly modeled.
// Real proc ownership is exercised separately by TestTCPConnectionOwner.
func TestOriginalOwnerBinding(t *testing.T) {
	server := loopback(t)
	client, err := net.DialTCP("tcp4", nil, server.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	accepted, err := server.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()
	key := socketKey{accepted.LocalAddr().(*net.TCPAddr).AddrPort(), accepted.RemoteAddr().(*net.TCPAddr).AddrPort()}
	dst := netip.MustParseAddrPort("149.154.167.50:443")
	read := func(net.Conn) (netip.AddrPort, error) { return dst, nil }
	inspect := func(context.Context, socketKey) (observation, error) {
		return observation{matches: []flow{{uid: 10001}}}, nil
	}
	owner := socketOwner{10001, 123}
	var failure error
	ownerReader := func(ctx context.Context, source, target netip.AddrPort) (socketOwner, error) {
		if source != key.remote || target != dst || ctx.Err() != nil {
			t.Fatal("wrong owner tuple")
		}
		return owner, failure
	}
	lookup := originalLookup(accepted, inspect, read, ownerReader)
	if _, e := lookup(t.Context(), key); e != nil {
		t.Fatal("matching owner denied", e)
	}
	for _, bad := range []socketOwner{{10002, 123}, {10001, 124}, {10001, 0}, {-1, 123}} {
		owner = bad
		if _, e := lookup(t.Context(), key); e == nil {
			t.Fatal("changed or invalid owner accepted")
		}
	}
	owner = socketOwner{10001, 123}
	failure = syscall.EACCES
	if _, e := lookup(t.Context(), key); e == nil {
		t.Fatal("proc denial ignored")
	}
	if _, e := originalLookup(accepted, inspect, read, nil)(t.Context(), key); e == nil {
		t.Fatal("absent owner verification allowed")
	}
}
