package transport

import (
	"context"
	"crypto/sha256"
	"net"
	"os"
	"testing"
	"zm/procowner"
)

func TestProxyResource(t *testing.T) {
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	l := loopback(t)
	address := l.Addr().(*net.TCPAddr).AddrPort()
	proof, ok := procowner.Listener(os.Getpid(), int(address.Port()))
	if !ok {
		t.Fatal("no listener")
	}
	r, e := captureResource(t.Context(), os.Getpid(), proof.Owner.Start, exe, sha256.Sum256(raw), address)
	if e != nil || !r.valid(t.Context()) {
		t.Fatal("live resource unavailable", e)
	}
	inspect := func(context.Context, socketKey) (observation, error) {
		return observation{listener: r.listener, resourceOwner: "forged"}, nil
	}
	obs, e := resourceLookup(inspect, r)(t.Context(), socketKey{})
	if e != nil || obs.resourceOwner != "tgws" {
		t.Fatal("live owner not bound", e)
	}
	if _, e := resourceLookup(inspect, nil)(t.Context(), socketKey{}); e == nil {
		t.Fatal("tag without proof accepted")
	}
	r.proof.Inode++
	if _, e := resourceLookup(inspect, r)(t.Context(), socketKey{}); e == nil {
		t.Fatal("changed proof accepted")
	}
	r.proof.Inode--
	r.proof.Owner.Start++
	if r.valid(t.Context()) {
		t.Fatal("changed starttime accepted")
	}
	r.proof.Owner.Start--
	stale := func(context.Context, socketKey) (observation, error) {
		bad := r.listener
		bad.inode++
		return observation{listener: bad, resourceOwner: "tgws"}, nil
	}
	if _, e := resourceLookup(stale, r)(t.Context(), socketKey{}); e == nil {
		t.Fatal("changed listener accepted")
	}
	closing := func(context.Context, socketKey) (observation, error) {
		l.Close()
		return observation{listener: r.listener}, nil
	}
	if _, e := resourceLookup(closing, r)(t.Context(), socketKey{}); e == nil {
		t.Fatal("owner lost during inspection accepted")
	}
}
