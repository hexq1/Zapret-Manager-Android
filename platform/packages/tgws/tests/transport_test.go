package transport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Read the pinned core's published CIDRs rather than maintaining a second list.
func fromRust(t *testing.T) policy {
	t.Helper()
	src, err := os.ReadFile("../../../../standalone/upstream/tg-ws-proxy-rs/src/inbound/socks.rs")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(src)) != "98c00166f5c0424b06545616d6cd527ac2d5f4f44847fe2cd92dc85a14ccba19" {
		t.Fatal("review new upstream address representation")
	}
	_, body, _ := strings.Cut(string(src), "const TELEGRAM_RANGES: &[(IpAddr, u8)] = &[")
	body, _, _ = strings.Cut(body, "];")
	re := regexp.MustCompile(`^\(v([46])\(([^)]+)\), ([0-9]+)\),$`)
	p := policy{selected: map[int]string{10001: "org.example.client"}, owners: map[int][]string{10001: {"org.example.client"}}, proxyUID: 10002}
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		m := re.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			t.Fatal(line)
		}
		words := strings.Split(m[2], ", ")
		ip := strings.Join(words, ".")
		if m[1] == "6" {
			ip = strings.ReplaceAll(strings.Join(words, ":"), "0x", "") + "::"
		}
		p.networks = append(p.networks, netip.MustParsePrefix(ip+"/"+m[3]).Masked())
	}
	return p
}

func TestBoundaries(t *testing.T) {
	p := fromRust(t)
	for _, n := range p.networks {
		if !p.permits(flow{10001, netip.AddrPortFrom(n.Addr(), 443)}) {
			t.Fatal(n)
		}
	}
	dst := netip.MustParseAddrPort("149.154.167.50:443")
	for _, uid := range []int{0, 1000, 2000, 9999, 10002, 20000, 99001, 110001} {
		p.selected[uid] = "selected"
		p.owners[uid] = []string{"selected"}
		if p.permits(flow{uid, dst}) {
			t.Fatal(uid)
		}
	}
	p.owners[10003] = []string{"other"}
	if p.permits(flow{10003, dst}) {
		t.Fatal("unselected")
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.0.0.2", "192.168.0.1", "169.254.1.1", "fe80::1", "224.0.0.1", "::ffff:149.154.167.50", "149.154.176.0", "1.1.1.1"} {
		if p.permits(flow{10001, netip.AddrPortFrom(netip.MustParseAddr(ip), 443)}) {
			t.Fatal(ip)
		}
	}
	for _, owners := range [][]string{nil, {"reused"}, {"org.example.client", "second"}} {
		p.owners[10001] = owners
		if p.permits(flow{10001, dst}) {
			t.Fatal("changed owner")
		}
	}
}

func loopback(t *testing.T) *net.TCPListener {
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	l.SetDeadline(time.Now().Add(3 * time.Second))
	return l
}
func TestConnect(t *testing.T) {
	p := fromRust(t)
	for _, dest := range []string{"149.154.167.50:443", "[2001:b28:f23d::123]:5222", "91.108.4.3:80", "127.0.0.1:1080"} {
		t.Run(dest, func(t *testing.T) {
			dst := netip.MustParseAddrPort(dest)
			app, server := loopback(t), loopback(t)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			client, e := net.DialTCP("tcp4", nil, app.Addr().(*net.TCPAddr))
			if e != nil {
				t.Fatal(e)
			}
			defer client.Close()
			client.SetDeadline(time.Now().Add(3 * time.Second))
			incoming, e := app.AcceptTCP()
			if e != nil {
				t.Fatal(e)
			}
			done := make(chan error, 1)
			listener := listenerID{server.Addr().(*net.TCPAddr).AddrPort(), 123, p.proxyUID}
			inspect := func(_ context.Context, key socketKey) (observation, error) {
				if key.local != app.Addr().(*net.TCPAddr).AddrPort() || key.remote != client.LocalAddr().(*net.TCPAddr).AddrPort() {
					return observation{}, denied
				}
				return observation{[]flow{{10001, dst}}, p.owners, listener, "tgws"}, nil
			}
			go func() { done <- p.accept(ctx, incoming, listener, inspect) }()
			if dst.Addr().IsLoopback() {
				if !errors.Is(<-done, denied) {
					t.Fatal("not denied")
				}
				server.SetDeadline(time.Now().Add(30 * time.Millisecond))
				if c, e := server.Accept(); e == nil {
					c.Close()
					t.Fatal("loop reached SOCKS")
				}
				return
			}
			socket, e := server.AcceptTCP()
			if e != nil {
				t.Fatal(e)
			}
			defer socket.Close()
			socket.SetDeadline(time.Now().Add(3 * time.Second))
			expect := func(c net.Conn, want []byte) {
				t.Helper()
				got := make([]byte, len(want))
				if _, e := io.ReadFull(c, got); e != nil || !bytes.Equal(got, want) {
					t.Fatalf("expected %x, got %x (%v)", want, got, e)
				}
			}
			expect(socket, []byte{5, 1, 0})
			socket.Write([]byte{5, 0})
			frame := []byte{5, 1, 0, 1}
			if dst.Addr().Is6() {
				frame[3] = 4
			}
			frame = append(frame, dst.Addr().AsSlice()...)
			expect(socket, binary.BigEndian.AppendUint16(frame, dst.Port()))
			reply := []byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}
			if dst.Port() == 80 {
				reply[1] = 5
				socket.Write(reply)
				if <-done == nil {
					t.Fatal("ignored rejection")
				}
				return
			}
			socket.Write(reply)
			msg := []byte("request " + strconv.Itoa(int(dst.Port())))
			client.Write(msg)
			client.CloseWrite()
			expect(socket, msg)
			if _, e = socket.Read(make([]byte, 1)); e != io.EOF {
				t.Fatal("half close", e)
			}
			socket.Write([]byte("reply"))
			socket.CloseWrite()
			expect(client, []byte("reply"))
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLostOwnership(t *testing.T) {
	p := fromRust(t)
	server := loopback(t)
	listener := listenerID{server.Addr().(*net.TCPAddr).AddrPort(), 123, p.proxyUID}
	f := flow{10001, netip.MustParseAddrPort("149.154.167.50:443")}
	good := observation{[]flow{f}, p.owners, listener, "tgws"}
	for _, mutate := range []func(*observation){
		func(o *observation) { o.matches = nil },
		func(o *observation) { o.matches = []flow{f, f} },
		func(o *observation) { o.resourceOwner = "bytetube" },
		func(o *observation) { o.listener.inode++ },
		func(o *observation) { o.listener.uid++ },
		func(o *observation) { o.owners = map[int][]string{10001: {"replaced"}} },
	} {
		r := good
		mutate(&r)
		if _, e := p.resolve(t.Context(), socketKey{}, listener, func(context.Context, socketKey) (observation, error) { return r, nil }); !errors.Is(e, denied) {
			t.Fatal("untrusted flow accepted")
		}
	}
	// Simulate port reuse between the first observation and connect. No SOCKS
	// hello or application bytes may reach the newly bound listener.
	app := loopback(t)
	client, e := net.DialTCP("tcp4", nil, app.Addr().(*net.TCPAddr))
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	incoming, e := app.AcceptTCP()
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	lookup := func(context.Context, socketKey) (observation, error) {
		calls++
		r := good
		if calls > 1 {
			r.listener.inode++
		}
		return r, nil
	}
	if e := p.accept(t.Context(), incoming, listener, lookup); !errors.Is(e, denied) {
		t.Fatal(e)
	}
	c, e := server.AcceptTCP()
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(time.Second))
	if n, e := c.Read(make([]byte, 1)); n != 0 || e != io.EOF {
		t.Fatal("sent data to another process", n, e)
	}
}
