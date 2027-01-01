package transport

import (
	"context"
	"maps"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/sing/common/control"
	"zm/androidapps"
	"zm/procowner"
)

// Readiness is live evidence, not a successful spawn or a cached status string.
// This private worker never installs rules or exposes a non-loopback listener.
type workerReady struct {
	PID     int
	Address netip.AddrPort
	Proof   procowner.Proof
}

func (r workerReady) valid(ctx context.Context, proxy *proxyResource) bool {
	if ctx.Err() != nil || r.Address.Addr() != netip.MustParseAddr("127.0.0.1") || !proxy.valid(ctx) {
		return false
	}
	proof, ok := procowner.Listener(r.PID, int(r.Address.Port()))
	return ok && proof == r.Proof
}

func selectedCurrent(p policy, catalog []androidapps.ID) bool {
	if len(p.selected) == 0 || len(p.selected) > 1024 {
		return false
	}
	owners := map[int][]string{}
	for _, a := range catalog {
		owners[a.UID] = append(owners[a.UID], a.Package)
	}
	for uid, name := range p.selected {
		if uid < 10000 || uid > 19999 || uid == p.proxyUID || name == "" || name == "org.zapret.platform" || len(owners[uid]) != 1 || owners[uid][0] != name {
			return false
		}
	}
	return true
}

func workerInspect(client *net.TCPConn, resource *proxyResource) lookup {
	return func(ctx context.Context, key socketKey) (observation, error) {
		if ctx.Err() != nil || client.LocalAddr().(*net.TCPAddr).AddrPort() != key.local || client.RemoteAddr().(*net.TCPAddr).AddrPort() != key.remote {
			return observation{}, denied
		}
		dst, e := control.GetOriginalDestination(client)
		if e != nil {
			return observation{}, denied
		}
		source := netip.AddrPortFrom(key.remote.Addr().Unmap(), key.remote.Port())
		owner, e := tcpConnectionOwner(ctx, source, dst)
		if e != nil {
			return observation{}, denied
		}
		return observation{matches: []flow{{owner.uid, dst}}, listener: resource.listener}, nil
	}
}

func runProxyWorker(ctx context.Context, p policy, resource *proxyResource, ready func(workerReady) error, unready func() error) error {
	p.networks = telegramNetworks()
	return runWorker(ctx, p, resource, androidapps.List, ready, unready, nil)
}

// Dependencies are injectable only in the local model. The real entry point
// above always uses PackageManager and the kernel handoff, with no direct relay.
func runWorker(ctx context.Context, p policy, resource *proxyResource, list func(context.Context) ([]androidapps.ID, error), ready func(workerReady) error, unready func() error, ticks <-chan time.Time) error {
	return runWorkerAt(ctx, p, resource, list, ready, unready, ticks, "127.0.0.1:0")
}
func runWorkerAt(ctx context.Context, p policy, resource *proxyResource, list func(context.Context) ([]androidapps.ID, error), ready func(workerReady) error, unready func() error, ticks <-chan time.Time, bind string) error {
	if ready == nil || unready == nil || list == nil || !resource.valid(ctx) || p.proxyUID != resource.listener.uid {
		return denied
	}
	p.selected = maps.Clone(p.selected)
	p.networks = slices.Clone(p.networks)
	catalog, e := list(ctx)
	if e != nil || !selectedCurrent(p, catalog) || ctx.Err() != nil {
		return denied
	}
	addressConfig, e := net.ResolveTCPAddr("tcp4", bind)
	if e != nil || !addressConfig.IP.IsLoopback() {
		return denied
	}
	listener, e := net.ListenTCP("tcp4", addressConfig)
	if e != nil {
		return denied
	}
	address := listener.Addr().(*net.TCPAddr).AddrPort()
	proof, ok := procowner.Listener(os.Getpid(), int(address.Port()))
	if !ok {
		listener.Close()
		return denied
	}
	record := workerReady{os.Getpid(), address, proof}
	if !record.valid(ctx, resource) {
		listener.Close()
		return denied
	}
	// If publication partially succeeds, revoke it before closing this socket.
	if e := ready(record); e != nil {
		revoke := unready()
		listener.Close()
		if revoke != nil {
			return revoke
		}
		return e
	}
	handlers, cancel := context.WithCancel(context.Background())
	var group sync.WaitGroup
	slots := make(chan struct{}, 32)
	accepted := make(chan error, 1)
	go func() {
		for {
			client, e := listener.AcceptTCP()
			if e != nil {
				accepted <- e
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				client.Close()
				continue
			}
			group.Add(1)
			go func() {
				defer group.Done()
				defer func() { <-slots }()
				_ = p.acceptRedirected(handlers, client, resource.listener, workerInspect(client, resource), resource)
			}()
		}
	}()
	var ticker *time.Ticker
	if ticks == nil {
		ticker = time.NewTicker(2 * time.Second)
		ticks = ticker.C
		defer ticker.Stop()
	}
	var result error
	alive := true
	acceptFinished := false
	for alive {
		select {
		case <-ctx.Done():
			alive = false
		case e := <-accepted:
			result = e
			alive = false
			acceptFinished = true
		case <-ticks:
			if !record.valid(ctx, resource) {
				result = denied
				alive = false
				break
			}
			catalog, e := list(ctx)
			if e != nil || !selectedCurrent(p, catalog) {
				result = denied
				alive = false
			}
		}
	}
	// Revoke readiness while the listener still exists, then close every handler.
	revoke := unready()
	listener.Close()
	cancel()
	// The accept goroutine must finish before Wait, so Add cannot race with Wait.
	if !acceptFinished {
		<-accepted
	}
	group.Wait()
	if revoke != nil {
		return revoke
	}
	return result
}
