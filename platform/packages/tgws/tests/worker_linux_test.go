package transport

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"zm/androidapps"
	"zm/procowner"
)

func workerFixture(t *testing.T) (*net.TCPListener, *proxyResource, policy) {
	t.Helper()
	l := loopback(t)
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	address := l.Addr().(*net.TCPAddr).AddrPort()
	proof, ok := procowner.Listener(os.Getpid(), int(address.Port()))
	if !ok {
		t.Fatal("no owned listener")
	}
	r, e := captureResource(t.Context(), os.Getpid(), proof.Owner.Start, exe, sha256.Sum256(raw), address)
	if e != nil {
		t.Fatal(e)
	}
	return l, r, policy{selected: map[int]string{10001: "org.example.client"}, proxyUID: int(proof.Owner.UID)}
}

// Package inventory is modeled explicitly. Sockets, process proof and handler
// rejection are real. No REDIRECT, firewall rules or packets to Telegram.
func TestWorkerLifecycle(t *testing.T) {
	for _, mode := range []string{"cancel", "proxy lost", "inventory lost"} {
		t.Run(mode, func(t *testing.T) {
			proxy, r, p := workerFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ticks := make(chan time.Time, 1)
			ready := make(chan workerReady, 1)
			revoked := make(chan bool, 1)
			inventoryGood := make(chan bool, 1)
			inventoryGood <- true
			list := func(context.Context) ([]androidapps.ID, error) {
				good := <-inventoryGood
				inventoryGood <- good
				if !good {
					return nil, denied
				}
				return []androidapps.ID{{Package: "org.example.client", UID: 10001}}, nil
			}
			var record workerReady
			done := make(chan error, 1)
			go func() {
				done <- runWorker(ctx, p, r, list, func(v workerReady) error { record = v; ready <- v; return nil }, func() error {
					proof, ok := procowner.Listener(record.PID, int(record.Address.Port()))
					revoked <- (ok && proof == record.Proof)
					return nil
				}, ticks)
			}()
			select {
			case record = <-ready:
			case <-time.After(3 * time.Second):
				t.Fatal("worker not ready")
			}
			if !record.valid(t.Context(), r) {
				t.Fatal("readiness not live")
			}
			client, e := net.DialTimeout("tcp4", record.Address.String(), time.Second)
			if e != nil {
				t.Fatal(e)
			}
			client.SetDeadline(time.Now().Add(time.Second))
			client.Write([]byte("149.154.167.50:443"))
			data, e := io.ReadAll(client)
			client.Close()
			if len(data) != 0 || (e != nil && !errors.Is(e, net.ErrClosed)) { // Reset is also a valid close after unread input.
				if nerr, ok := e.(net.Error); ok && nerr.Timeout() {
					t.Fatal("direct client remained open")
				}
				if len(data) != 0 {
					t.Fatal("direct client received proxy data")
				}
			}
			switch mode {
			case "cancel":
				cancel()
			case "proxy lost":
				proxy.Close()
				ticks <- time.Now()
			case "inventory lost":
				<-inventoryGood
				inventoryGood <- false
				ticks <- time.Now()
			}
			select {
			case e := <-done:
				if mode != "cancel" && e == nil {
					t.Fatal("failure hidden")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("worker did not stop")
			}
			if !<-revoked {
				t.Fatal("listener closed before revocation")
			}
			if _, ok := procowner.Listener(record.PID, int(record.Address.Port())); ok {
				t.Fatal("worker listener leaked")
			}
		})
	}
}

func TestWorkerReadinessFailure(t *testing.T) {
	_, r, p := workerFixture(t)
	var record workerReady
	revoked := false
	failure := errors.New("publication failed")
	e := runWorker(t.Context(), p, r, func(context.Context) ([]androidapps.ID, error) {
		return []androidapps.ID{{Package: "org.example.client", UID: 10001}}, nil
	}, func(v workerReady) error { record = v; return failure }, func() error { revoked = true; return nil }, nil)
	if e != failure || !revoked {
		t.Fatal("partial readiness not revoked")
	}
	if _, ok := procowner.Listener(record.PID, int(record.Address.Port())); ok {
		t.Fatal("listener leaked after ready failure")
	}
}
