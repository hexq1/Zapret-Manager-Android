package transport

import (
	"context"
	"net"
	"net/netip"
	"sync"

	"zm/androidapps"

	"github.com/sagernet/sing/common/control"
)

// kernelLookup binds ownership evidence to the exact accepted socket. A direct
// connection can return its own local address on kernels with conntrack.
func kernelLookup(client *net.TCPConn, inspect lookup, resource *proxyResource) lookup {
	return originalLookup(client, freshInventory(resourceLookup(inspect, resource), androidapps.List), control.GetOriginalDestination, tcpConnectionOwner)
}

func originalLookup(client *net.TCPConn, inspect lookup, read func(net.Conn) (netip.AddrPort, error),
	readOwner func(context.Context, netip.AddrPort, netip.AddrPort) (socketOwner, error)) lookup {
	var mu sync.Mutex
	var pinned socketOwner
	return func(ctx context.Context, key socketKey) (observation, error) {
		if ctx.Err() != nil || client == nil || inspect == nil || read == nil || readOwner == nil ||
			client.LocalAddr().(*net.TCPAddr).AddrPort() != key.local ||
			client.RemoteAddr().(*net.TCPAddr).AddrPort() != key.remote {
			return observation{}, denied
		}
		dst, err := read(client)
		if err != nil || !dst.IsValid() || dst.Port() == 0 || dst.Addr().Is4In6() ||
			dst.Addr().Zone() != "" || !dst.Addr().IsGlobalUnicast() || dst.Addr().IsPrivate() ||
			dst.Addr().BitLen() != key.remote.Addr().Unmap().BitLen() ||
			dst.Addr() == key.local.Addr().Unmap() || dst.Addr() == key.remote.Addr().Unmap() {
			return observation{}, denied
		}
		source := netip.AddrPortFrom(key.remote.Addr().Unmap(), key.remote.Port())
		owner, err := readOwner(ctx, source, dst)
		if err != nil || owner.uid < 0 || owner.inode == 0 || ctx.Err() != nil {
			return observation{}, denied
		}
		// An owner lookup may independently know the original destination. Never
		// substitute one endpoint for another on disagreement or pick among matches.
		obs, err := inspect(ctx, key)
		if err != nil || ctx.Err() != nil || len(obs.matches) != 1 {
			return observation{}, denied
		}
		match := obs.matches[0]
		if match.uid != owner.uid || (match.destination != (netip.AddrPort{}) && match.destination != dst) {
			return observation{}, denied
		}
		mu.Lock()
		defer mu.Unlock()
		if pinned.inode != 0 && pinned != owner {
			return observation{}, denied
		}
		pinned = owner
		match.destination = dst
		obs.matches = []flow{match}
		return obs, nil
	}
}

// acceptRedirected is the Linux/Android entry point. The caller still has to
// provide fresh Android package inventory, listener identity and a resource
// lease. Kernel UID/inode evidence is independently required by kernelLookup.
func (p policy) acceptRedirected(ctx context.Context, client *net.TCPConn, listener listenerID, inspect lookup, resource *proxyResource) error {
	return p.accept(ctx, client, listener, kernelLookup(client, inspect, resource))
}
