// Session-only MTProto relay. This helper never sees proxy configuration or
// credentials. The only possible upstream is the package's loopback listener.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

const target = "127.0.0.1:1443"

var wifi = regexp.MustCompile("^(wlan|swlan|ap)[0-9]+$")

type choice struct {
	Name   string       `json:"name"`
	Prefix netip.Prefix `json:"prefix"`
}

func (c choice) token() string { return c.Name + "@" + c.Prefix.String() }
func (c choice) valid() bool {
	p := c.Prefix
	return wifi.MatchString(c.Name) && p.Addr().Is4() && p.Addr().IsPrivate() &&
		p.Bits() >= 24 && p.Bits() <= 30 && host(p, p.Addr())
}
func host(p netip.Prefix, a netip.Addr) bool {
	return p.Contains(a) && p.Masked().Addr() != a && p.Contains(a.Next())
}
func (c choice) allows(a netip.Addr) bool {
	return c.valid() && c.Prefix.Addr() != a && host(c.Prefix, a)
}
func available() ([]choice, error) {
	devices, e := net.Interfaces()
	out := []choice{}
	if e != nil {
		return nil, e
	}
	for _, d := range devices {
		if d.Flags&net.FlagUp == 0 || !wifi.MatchString(d.Name) {
			continue
		}
		addrs, e := d.Addrs()
		if e != nil {
			return nil, e
		}
		for _, addr := range addrs {
			p, e := netip.ParsePrefix(addr.String())
			c := choice{d.Name, p}
			if e == nil && c.valid() {
				out = append(out, c)
			}
		}
	}
	return out, nil
}
func resolve(token string) (choice, bool) {
	list, e := available()
	if e == nil {
		for _, c := range list {
			if c.token() == token {
				return c, true
			}
		}
	}
	return choice{}, false
}

func relay(client net.Conn, upstream string, owned func() bool) {
	defer client.Close()
	server, e := net.DialTimeout("tcp4", upstream, 2*time.Second)
	if e != nil {
		return
	}
	defer server.Close()
	if !owned() {
		return
	}
	deadline := time.Now().Add(time.Hour)
	client.SetDeadline(deadline)
	server.SetDeadline(deadline)
	done := make(chan struct{})
	go func() {
		io.Copy(server, client)
		server.(*net.TCPConn).CloseWrite()
		close(done)
	}()
	io.Copy(client, server)
	client.Close()
	server.Close()
	<-done
}
func serve(c choice, pid int) error {
	proof, ok := listener(pid, 1443)
	if !ok {
		return os.ErrPermission
	}
	current := func() bool {
		actual, ok := resolve(c.token())
		now, owned := listener(pid, 1443)
		return ok && actual == c && owned && now == proof
	}
	cfg := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) error {
		var err error
		if e := raw.Control(func(fd uintptr) {
			err = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, c.Name)
		}); e != nil {
			return e
		}
		return err
	}}
	l, e := cfg.Listen(context.Background(), "tcp4", c.Prefix.Addr().String()+":1443")
	if e != nil {
		return e
	}
	defer l.Close()
	go func() {
		for range time.NewTicker(2 * time.Second).C {
			if !current() {
				l.Close()
				return
			}
		}
	}()
	slots := make(chan struct{}, 32)
	for {
		conn, e := l.Accept()
		if e != nil {
			return e
		}
		if !c.allows(conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()) {
			conn.Close()
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); relay(conn, target, current) }()
		default:
			conn.Close()
		}
	}
}
func main() {
	args := os.Args[1:]
	if len(args) == 2 && args[0] == "apps" {
		serveApps(args[1])
		return
	}
	if len(args) == 2 && args[0] == "list" {
		choices, e := available()
		if e != nil {
			os.Exit(1)
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"choices": choices, "active": args[1]})
		return
	}
	if len(args) == 1 && args[0] == "select" {
		var q struct{ Args []string }
		if json.NewDecoder(io.LimitReader(os.Stdin, 2<<20)).Decode(&q) == nil && len(q.Args) == 1 {
			if c, ok := resolve(q.Args[0]); ok {
				fmt.Println(c.token())
				return
			}
		}
	}
	if len(args) == 3 && args[0] == "serve" {
		pid, e := strconv.Atoi(args[2])
		if c, ok := resolve(args[1]); ok && e == nil {
			serve(c, pid)
		}
	}
	os.Exit(1)
}
