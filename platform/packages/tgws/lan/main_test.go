package main

import (
	"io"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"
)

func TestSubnet(t *testing.T) {
	c := choice{"wlan0", netip.MustParsePrefix("192.168.10.17/28")}
	if !c.allows(netip.MustParseAddr("192.168.10.30")) {
		t.Fatal("local peer rejected")
	}
	for _, s := range []string{"192.168.10.16", "192.168.10.17", "192.168.10.31", "192.168.10.32", "127.0.0.1", "::1", "::ffff:192.168.10.30"} {
		if c.allows(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"10.0.1.1/8", "10.0.1.1/31", "127.0.0.1/24", "203.0.113.1/24", "fc00::1/64", "0.0.0.0/0"} {
		if (choice{"ap0", netip.MustParsePrefix(s)}).valid() {
			t.Fatal(s)
		}
	}
	for _, name := range []string{"rmnet0", "lo", "tun0", "wlan0;bad"} {
		if (choice{name, c.Prefix}).valid() {
			t.Fatal(name)
		}
	}
}
func TestRelay(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	pid := os.Getpid()
	proof, ok := listener(pid, port)
	_, initOwned := listener(1, port)
	_, missingOwned := listener(pid+10000000, port)
	if !ok || initOwned || missingOwned || proof.Owner.UID != uint32(os.Getuid()) || proof.Owner.Start == 0 {
		t.Fatal("listener owner")
	}
	for _, owned := range []bool{true, false} {
		a, b := net.Pipe()
		go relay(a, l.Addr().String(), func() bool { current, valid := listener(pid, port); return owned && valid && current == proof })
		l.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
		upstream, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		upstream.SetDeadline(time.Now().Add(time.Second))
		b.SetDeadline(time.Now().Add(time.Second))
		if owned {
			go b.Write([]byte("ping"))
			data := make([]byte, 4)
			if _, err = io.ReadFull(upstream, data); err != nil || string(data) != "ping" {
				t.Fatal("request", err)
			}
			upstream.Write([]byte("pong"))
			if _, err = io.ReadFull(b, data); err != nil || string(data) != "pong" {
				t.Fatal("reply", err)
			}
		} else if n, err := upstream.Read(make([]byte, 1)); n != 0 || err != io.EOF {
			t.Fatal("unowned forwarded", err)
		}
		b.Close()
		upstream.Close()
	}
	l.Close()
	if _, owned := listener(pid, port); owned {
		t.Fatal("stale socket")
	}
}
