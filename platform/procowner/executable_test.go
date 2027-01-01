package procowner

import (
	"context"
	"crypto/sha256"
	"net"
	"os"
	"testing"
)

func TestExecutableListener(t *testing.T) {
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(raw)
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	proof, e := Verify(t.Context(), os.Getpid(), port, exe, digest)
	if e != nil || proof.Owner.UID != uint32(os.Getuid()) || proof.Owner.Start == 0 || proof.Inode == 0 {
		t.Fatal("live proof unavailable", e)
	}
	bad := digest
	bad[0] ^= 1
	for _, tc := range []struct {
		path string
		hash [32]byte
	}{{exe, bad}, {exe + ".other", digest}, {"relative", digest}, {exe, [32]byte{}}} {
		if _, e := Verify(t.Context(), os.Getpid(), port, tc.path, tc.hash); e == nil {
			t.Fatal("wrong executable accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := Verify(ctx, os.Getpid(), port, exe, digest); e == nil {
		t.Fatal("cancelled proof accepted")
	}
	l.Close()
	if _, e := Verify(t.Context(), os.Getpid(), port, exe, digest); e == nil {
		t.Fatal("closed listener accepted")
	}
}
