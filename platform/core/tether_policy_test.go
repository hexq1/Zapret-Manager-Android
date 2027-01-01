package main

// Model only. No package currently advertises transit support. Keep the
// policy independent of Android app UID selection and host DNS settings.

import (
	"encoding/json"
	"net/netip"
	"os"
	"slices"
	"testing"
)

type transitCapabilities struct {
	v4, v6                 bool
	clientDNS4, clientDNS6 bool
}
type transitPacket struct {
	from     clientKey
	to       netip.AddrPort
	protocol string
	local    bool // the client is talking to the phone itself, not a FORWARD flow
}

// A lease must be completely rechecked at use, not reused across offload,
// address or topology changes. Only exact tuples survive; a newly acquired
// address requires a new plan even when "all addresses" was selected.
type transitLease []clientKey

func prepareTransit(i tetherInventory, c transitCapabilities) transitLease {
	if i.Hardware != "off" || i.BPF != "off" || i.Warning != "" {
		return nil
	}
	targets := i.ResolveSelection()
	if !slices.Equal(i.Resolved, targets) {
		return nil
	}
	for _, target := range targets {
		ip, e := netip.ParseAddr(target.IP)
		if e != nil || clientAddress(target.IP) == "" || tetherKind(target.Interface) == "" || i.Interfaces[target.Interface] == "" {
			return nil
		}
		if ip.Is4() && (!c.v4 || !c.clientDNS4) || ip.Is6() && (!c.v6 || !c.clientDNS6) {
			return nil
		}
	}
	return targets // independent snapshot, never alias the RPC response
}

func (l transitLease) classify(now tetherInventory, c transitCapabilities, p transitPacket) string {
	if !slices.Contains(l, p.from) || !slices.Contains(prepareTransit(now, c), p.from) {
		return "unmanaged"
	}
	src, e := netip.ParseAddr(p.from.IP)
	dst := p.to.Addr()
	if e != nil || !dst.IsGlobalUnicast() || dst.Is4In6() || dst.Zone() != "" || src.Is4() != dst.Is4() || p.to.Port() == 0 {
		return "unmanaged"
	}
	if p.protocol != "udp" && p.protocol != "tcp" {
		return "unmanaged"
	}
	// Only plain DNS is eligible for the dedicated client resolver.
	// DoT and DoH remain ordinary encrypted transit and must never be
	// redirected to a plain DNS port.
	if p.to.Port() == 53 {
		return "client-dns"
	}
	if p.local {
		return "unmanaged"
	}
	return "forward"
}

func TestTransitBoundaries(t *testing.T) {
	caps := transitCapabilities{true, true, true, true}
	i := parseTethering(tetherFixture, neighborsFixture)
	i.Hardware, i.BPF = "off", "off"
	for _, client := range i.Clients {
		i.Selected = append(i.Selected, clientKey{Interface: client.Interface, MAC: client.MAC})
	}
	i.Resolved = i.ResolveSelection()
	lease := prepareTransit(i, caps)
	if len(lease) != 4 {
		t.Fatal(lease)
	}
	for _, src := range lease {
		dst := "198.51.100.1:53"
		if netip.MustParseAddr(src.IP).Is6() {
			dst = "[2001:db8:2::1]:53"
		}
		addr := netip.MustParseAddrPort(dst).Addr()
		for _, proto := range []string{"tcp", "udp"} {
			for _, sample := range []struct {
				port  uint16
				local bool
				want  string
			}{
				{53, true, "client-dns"}, {53, false, "client-dns"},
				{443, false, "forward"}, {853, false, "forward"}, {853, true, "unmanaged"},
				{5353, true, "unmanaged"}, {1080, true, "unmanaged"},
			} {
				packet := transitPacket{src, netip.AddrPortFrom(addr, sample.port), proto, sample.local}
				if result := lease.classify(i, caps, packet); result != sample.want {
					t.Fatal(packet, result)
				}
			}
		}
	}
	for _, bad := range []transitCapabilities{{true, false, true, false}, {true, true, true, false}, {true, true, false, true}} {
		if len(prepareTransit(i, bad)) != 0 {
			t.Fatal("partial dual stack")
		}
	}
	for _, key := range lease {
		original := transitPacket{key, netip.MustParseAddrPort("192.0.2.1:53"), "udp", true}
		if netip.MustParseAddr(key.IP).Is6() {
			original.to = netip.MustParseAddrPort("[2001:db8::1]:53")
		}
		for _, mutate := range []func(*tetherInventory){
			func(i *tetherInventory) { i.BPF = "unknown" },
			func(i *tetherInventory) { i.Hardware = "on" },
			func(i *tetherInventory) { i.BPF = "on" },
			func(i *tetherInventory) { i.Clients = nil },
			func(i *tetherInventory) { i.Selected = nil },
			func(i *tetherInventory) { i.Resolved = nil },
			func(i *tetherInventory) { i.Resolved = i.Resolved[:1] },
			func(i *tetherInventory) { i.Resolved = append(slices.Clone(i.Resolved), i.Resolved[0]) },
			func(i *tetherInventory) { i.Interfaces = Fields{} },
		} {
			current := i
			mutate(&current)
			if lease.classify(current, caps, original) != "unmanaged" {
				t.Fatal("invalidated lease reused")
			}
		}
		original.from.MAC = "02:00:00:00:00:ff"
		if lease.classify(i, caps, original) != "unmanaged" {
			t.Fatal("wrong client")
		}
	}
	// Old IPv6 must stop matching when a privacy address rotates.
	next := parseTethering(tetherFixture, neighborsFixture+"\n2001:db8::3 dev swlan0 lladdr 02:00:00:00:00:02 REACHABLE")
	next.BPF, next.Hardware, next.Selected = "off", "off", i.Selected
	next.Clients[2].Addresses = []string{"192.0.2.2", "2001:db8::3"}
	next.Resolved = next.ResolveSelection()
	packet := transitPacket{clientKey{"swlan0", "02:00:00:00:00:02", "2001:db8::2"}, netip.MustParseAddrPort("[2001:db8::1]:53"), "tcp", true}
	if lease.classify(next, caps, packet) != "unmanaged" {
		t.Fatal("expired address")
	}
	packet.from.IP = "2001:db8::3"
	if lease.classify(next, caps, packet) != "unmanaged" || prepareTransit(next, caps).classify(next, caps, packet) != "client-dns" {
		t.Fatal("new address must be revalidated")
	}
}

// Test-only transport description. A UID policy can never supply FORWARD
// traffic, and DNS interception inside a TUN doesn't serve tethered clients.
type transitProfile struct {
	Stack, Source, DNS     string
	IPv4, IPv6             bool
	ClientDNS4, ClientDNS6 bool
}

func (p transitProfile) capabilities(meta Manifest) transitCapabilities {
	if meta.EditorOnly || p.Stack != "gvisor" || p.Source != "forward" {
		return transitCapabilities{}
	}
	return transitCapabilities{
		v4: p.IPv4, v6: p.IPv6,
		clientDNS4: p.IPv4 && p.DNS == "client" && p.ClientDNS4,
		clientDNS6: p.IPv6 && p.DNS == "client" && p.ClientDNS6,
	}
}

func TestTransitPodKapot(t *testing.T) {
	// TestTransitProfile in the adapter verifies this fixture against the
	// original generator, render.Check and actual dry-run rules.
	var meta Manifest
	var profiles map[string]transitProfile
	for name, dst := range map[string]any{"manifest.json": &meta, "adapter/testdata/transit.json": &profiles} {
		raw, e := os.ReadFile("../packages/podkoplite/" + name)
		if e != nil || json.Unmarshal(raw, dst) != nil {
			t.Fatal(name, e)
		}
	}
	if meta.ID != "podkoplite" || !meta.EditorOnly || len(profiles) != 2 {
		t.Fatal("unexpected package")
	}
	m := Manager{Root: t.TempDir()}
	discover := func() tetherInventory {
		i := parseTethering(tetherFixture, neighborsFixture)
		i.BPF, i.Hardware = "off", "off"
		return i
	}
	req := Request{Method: "select", Values: Fields{"Interface": "swlan0", "MAC": "02:00:00:00:00:02"}}
	i := m.tetherRequest(req, discover)
	if len(i.Resolved) != 2 {
		t.Fatal("missing RPC addresses")
	}
	for name, p := range profiles {
		if !p.IPv4 || p.IPv6 != (name == "podkop") || p.Source != "uid" || p.DNS != "tun-hijack" || p.Stack != "gvisor" {
			t.Fatal(name, p)
		}
		// Removing the editor lock alone must not make UID rules eligible.
		runtime := meta
		runtime.EditorOnly = false
		if len(prepareTransit(i, p.capabilities(meta))) != 0 || p.capabilities(runtime) != (transitCapabilities{}) {
			t.Fatal(name, "UID became transit")
		}
		// Isolate each missing prerequisite in the model only.
		p.Source = "forward"
		if len(prepareTransit(i, p.capabilities(runtime))) != 0 {
			t.Fatal("TUN DNS became client DNS")
		}
		p.DNS = "client"
		p.ClientDNS4 = true
		if len(prepareTransit(i, p.capabilities(runtime))) != 0 {
			t.Fatal("partial client DNS")
		}
		p.ClientDNS6 = true
		if len(prepareTransit(i, p.capabilities(meta))) != 0 {
			t.Fatal("editor became eligible")
		}
		if got := prepareTransit(i, p.capabilities(runtime)); (len(got) == 2) != p.IPv6 {
			t.Fatal(name, got)
		}
		req.Values["IP"] = "192.0.2.2"
		one := m.tetherRequest(req, discover)
		lease := prepareTransit(one, p.capabilities(runtime))
		if len(lease) != 1 || lease[0].IP != "192.0.2.2" {
			t.Fatal("expanded selection", lease)
		}
		one.Resolved[0].IP = "192.0.2.100"
		if lease[0].IP != "192.0.2.2" || len(prepareTransit(one, p.capabilities(runtime))) != 0 {
			t.Fatal("stale RPC response")
		}
	}
}
