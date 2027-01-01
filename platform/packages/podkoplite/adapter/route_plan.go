package main

import (
	"errors"
	"fmt"
	"net/netip"
)

// Local bypasses and the unreachable fallback follow Forkozz's proven
// Android routeOperations; PodKapot keeps its own table and TUN identity.
var podLocalNetworks = []string{
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
	"169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4", "240.0.0.0/4",
	"::1/128", "fe80::/10", "fc00::/7", "ff00::/8",
}

type routeIntent struct {
	IPv6        bool
	Kind        string
	Destination netip.Prefix
	LinkIndex   int
	Alias       string
}

func tunOwnerAlias(owner processOwner) string {
	return fmt.Sprintf("zm-podkapot:%s:%d:%d", owner.Boot, owner.PID, owner.Start)
}
func (r routeIntent) valid(owner processOwner) bool {
	p := r.Destination
	if !p.IsValid() || p != p.Masked() || p.Addr().Is4In6() || p.Addr().Is6() != r.IPv6 {
		return false
	}
	switch r.Kind {
	case "throw":
		if r.LinkIndex != 0 || r.Alias != "" {
			return false
		}
		for _, s := range podLocalNetworks {
			if p.String() == s {
				return true
			}
		}
	case "unreachable":
		return p.Bits() == 0 && r.LinkIndex == 0 && r.Alias == ""
	case "tun":
		return p.Bits() == 0 && r.LinkIndex > 0 && owner.valid() && r.Alias == tunOwnerAlias(owner)
	}
	return false
}
func ownedRoutePlan(owner processOwner, index int, dual bool) ([]routeIntent, error) {
	if !owner.valid() || index <= 0 {
		return nil, errors.New("invalid TUN route owner")
	}
	var routes []routeIntent
	for _, v6 := range []bool{false, true} {
		if v6 && !dual {
			continue
		}
		for _, s := range podLocalNetworks {
			p := netip.MustParsePrefix(s)
			if p.Addr().Is6() == v6 {
				routes = append(routes, routeIntent{IPv6: v6, Kind: "throw", Destination: p})
			}
		}
		def := netip.MustParsePrefix("0.0.0.0/0")
		if v6 {
			def = netip.MustParsePrefix("::/0")
		}
		routes = append(routes, routeIntent{IPv6: v6, Kind: "unreachable", Destination: def},
			routeIntent{IPv6: v6, Kind: "tun", Destination: def, LinkIndex: index, Alias: tunOwnerAlias(owner)})
	}
	return routes, nil
}
