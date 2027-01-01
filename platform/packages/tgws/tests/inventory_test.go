package transport

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"zm/androidapps"
)

func TestFreshInventory(t *testing.T) {
	const name = "org.example.client"
	catalog := []androidapps.ID{{Package: name, UID: 10001}}
	calls := 0
	var failure error
	list := func(context.Context) ([]androidapps.ID, error) { calls++; return catalog, failure }
	inspect := func(context.Context, socketKey) (observation, error) {
		return observation{matches: []flow{{uid: 10001}}, owners: map[int][]string{10001: {"stale.fake"}}, resourceOwner: "tgws"}, nil
	}
	lookup := freshInventory(inspect, list)
	for i := 1; i <= 2; i++ {
		obs, err := lookup(t.Context(), socketKey{})
		if err != nil || calls != i || len(obs.owners[10001]) != 1 || obs.owners[10001][0] != name {
			t.Fatal("fresh inventory not used", err)
		}
	}
	for _, bad := range [][]androidapps.ID{
		nil,
		{{Package: name, UID: 10002}},
		{{Package: name, UID: 10001}, {Package: "org.shared", UID: 10001}},
		{{Package: name, UID: 110001}},
		{{Package: "org.zapret.platform", UID: 10001}},
		{{Package: "", UID: 10001}},
	} {
		catalog = bad
		if _, e := lookup(t.Context(), socketKey{}); e == nil {
			t.Fatal("invalid or missing owner accepted")
		}
	}
	catalog = []androidapps.ID{{Package: "org.replaced", UID: 10001}}
	obs, err := lookup(t.Context(), socketKey{})
	if err != nil {
		t.Fatal(err)
	}
	p := policy{selected: map[int]string{10001: name}, proxyUID: 0, owners: obs.owners,
		networks: []netip.Prefix{netip.MustParsePrefix("149.154.0.0/16")}}
	if p.permits(flow{10001, netip.MustParseAddrPort("149.154.167.50:443")}) {
		t.Fatal("reused UID accepted for old selection")
	}
	failure = errors.New("inventory unavailable")
	if _, e := lookup(t.Context(), socketKey{}); e == nil {
		t.Fatal("reader failure ignored")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := lookup(ctx, socketKey{}); e == nil {
		t.Fatal("cancelled reader accepted")
	}
}
