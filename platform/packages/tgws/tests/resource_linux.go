package transport

import (
	"context"
	"net/netip"
	"zm/procowner"
)

// Captured only by the controller from a verified process.sh PID and the signed
// package path/hash. There is deliberately no JSON or UI constructor.
type proxyResource struct {
	pid        int
	executable string
	digest     [32]byte
	proof      procowner.Proof
	listener   listenerID
}

func captureResource(ctx context.Context, pid int, started uint64, executable string, digest [32]byte, address netip.AddrPort) (*proxyResource, error) {
	if address.Addr() != netip.MustParseAddr("127.0.0.1") || address.Port() == 0 {
		return nil, denied
	}
	proof, e := procowner.Verify(ctx, pid, int(address.Port()), executable, digest)
	if e != nil || started == 0 || proof.Owner.Start != started {
		return nil, denied
	}
	return &proxyResource{pid, executable, digest, proof, listenerID{address, proof.Inode, int(proof.Owner.UID)}}, nil
}

func (r *proxyResource) valid(ctx context.Context) bool {
	if r == nil {
		return false
	}
	proof, e := procowner.Verify(ctx, r.pid, int(r.listener.address.Port()), r.executable, r.digest)
	return e == nil && proof == r.proof
}

func resourceLookup(inspect lookup, resource *proxyResource) lookup {
	return func(ctx context.Context, key socketKey) (observation, error) {
		if inspect == nil || !resource.valid(ctx) {
			return observation{}, denied
		}
		obs, e := inspect(ctx, key)
		if e != nil || obs.listener != resource.listener || !resource.valid(ctx) {
			return observation{}, denied
		}
		obs.resourceOwner = "tgws"
		return obs, nil
	}
}
