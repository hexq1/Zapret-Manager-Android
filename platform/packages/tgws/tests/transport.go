// Package transport models the handoff after Android identifies an intercepted
// TCP flow. This package never sets routes or installs firewall rules.
package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/proxy"
)

type flow struct {
	uid         int
	destination netip.AddrPort
}

// Both endpoints of the accepted socket identify a flow. There is no
// Read method here: packet contents must never supply routing metadata.
type socketKey struct{ local, remote netip.AddrPort }
type listenerID struct {
	address netip.AddrPort
	inode   uint64
	uid     int
}
type observation struct {
	matches       []flow
	owners        map[int][]string
	listener      listenerID
	resourceOwner string
}
type lookup func(context.Context, socketKey) (observation, error)

type policy struct {
	selected map[int]string   // owner-profile UID -> selected package
	owners   map[int][]string // fresh inventory, including shared owners
	proxyUID int
	networks []netip.Prefix
}

func (p policy) permits(f flow) bool {
	a := f.destination.Addr()
	owners := p.owners[f.uid]
	if p.proxyUID < 0 || f.uid == p.proxyUID || f.uid < 10000 || f.uid > 19999 ||
		len(owners) != 1 || owners[0] == "" || owners[0] == "org.zapret.platform" || owners[0] != p.selected[f.uid] ||
		!a.IsGlobalUnicast() || a.IsPrivate() || a.Is4In6() || a.Zone() != "" || f.destination.Port() == 0 {
		return false
	}
	for _, prefix := range p.networks {
		if prefix.Contains(a) {
			return true
		}
	}
	return false
}

func (p policy) resolve(ctx context.Context, key socketKey, expected listenerID, inspect lookup) (flow, error) {
	if inspect == nil || expected.inode == 0 || !expected.address.Addr().IsLoopback() ||
		expected.address.Port() == 0 || expected.uid != p.proxyUID || ctx.Err() != nil {
		return flow{}, denied
	}
	r, err := inspect(ctx, key)
	if err != nil || len(r.matches) != 1 || r.listener != expected || r.resourceOwner != "tgws" {
		return flow{}, denied
	}
	p.owners = r.owners
	if !p.permits(r.matches[0]) {
		return flow{}, denied
	}
	return r.matches[0], nil
}

// The SOCKS wrapper exposes net.Conn only. Keep the underlying socket to
// propagate a TCP half-close without dropping a pending reply.
type localDialer struct {
	net.Dialer
	socket *net.TCPConn
	valid  func(context.Context) bool
}

func (d *localDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	c, e := d.Dialer.DialContext(ctx, network, addr)
	if e == nil {
		if !d.valid(ctx) {
			c.Close()
			return nil, denied
		}
		d.socket = c.(*net.TCPConn)
	}
	return c, e
}

var denied = errors.New("flow not eligible for Telegram")

// accept is called only with trusted kernel metadata, never with a destination
// read from the application byte stream. No direct fallback on SOCKS failure.
func (p policy) accept(ctx context.Context, client *net.TCPConn, listener listenerID, inspect lookup) error {
	defer client.Close()
	handshake, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	key := socketKey{client.LocalAddr().(*net.TCPAddr).AddrPort(), client.RemoteAddr().(*net.TCPAddr).AddrPort()}
	f, err := p.resolve(handshake, key, listener, inspect)
	if err != nil {
		return err
	}
	valid := func(c context.Context) bool {
		current, e := p.resolve(c, key, listener, inspect)
		return e == nil && current == f
	}
	forward := &localDialer{Dialer: net.Dialer{Timeout: 2 * time.Second}, valid: valid}
	d, err := proxy.SOCKS5("tcp", listener.address.String(), nil, forward)
	if err != nil {
		return err
	}
	upstream, err := d.(proxy.ContextDialer).DialContext(handshake, "tcp", f.destination.String())
	if err != nil {
		return err
	}
	defer upstream.Close()
	if !valid(handshake) {
		return denied
	}
	cancel()
	closeBoth := func() { client.Close(); upstream.Close() }
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()
	done := make(chan error, 2)
	pipe := func(to, from *net.TCPConn) {
		_, err := io.Copy(to, from)
		if err == nil {
			err = to.CloseWrite()
		}
		if err != nil {
			closeBoth()
		}
		done <- err
	}
	go pipe(client, forward.socket)
	go pipe(forward.socket, client)
	return errors.Join(<-done, <-done)
}
