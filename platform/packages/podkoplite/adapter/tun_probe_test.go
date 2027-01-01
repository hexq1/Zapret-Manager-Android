package main

import (
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/podkop-net/podkop-experimental/src/backend/engine"
	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

var tunProbePrefixes = []netip.Prefix{netip.MustParsePrefix("198.19.255.0/30"), netip.MustParsePrefix("2001:db8:2316:3::/126")}

// Default routes are not allocated subnets. Every other overlapping route
// or address makes the probe ineligible, regardless of its routing table.
func tunProbeOverlap(routes []netlink.Route, addresses []netlink.Addr) bool {
	overlap := func(network *net.IPNet, address bool) bool {
		if network == nil {
			return address
		}
		bits, total := network.Mask.Size()
		addr, ok := netip.AddrFromSlice(network.IP)
		if !ok || total == 0 {
			return true
		}
		if bits == 0 && !address {
			return false
		}
		p := netip.PrefixFrom(addr.Unmap(), bits).Masked()
		if !p.IsValid() {
			return true
		}
		for _, probe := range tunProbePrefixes {
			if p.Overlaps(probe) {
				return true
			}
		}
		return false
	}
	for _, route := range routes {
		if overlap(route.Dst, false) {
			return true
		}
	}
	for _, address := range addresses {
		if overlap(address.IPNet, true) {
			return true
		}
	}
	return false
}
func tunProbeConfig(t *testing.T) []byte {
	t.Helper()
	config := object{"log": object{"disabled": true}, "inbounds": []object{{
		"type": "tun", "tag": "tun-in", "interface_name": podTunName,
		"address": []string{"198.19.255.1/30", "2001:db8:2316:3::1/126"},
		"stack":   "gvisor", "auto_route": false, "auto_redirect": false,
	}}, "outbounds": []object{{"type": "direct", "tag": "direct"}}}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func TestTunProbeAddressBoundaries(t *testing.T) {
	_, default4, _ := net.ParseCIDR("0.0.0.0/0")
	if !tunProbeOverlap(nil, []netlink.Addr{{IPNet: default4}}) {
		t.Fatal("zero-prefix interface allocation ignored")
	}
	if !tunProbeOverlap(nil, []netlink.Addr{{IPNet: &net.IPNet{IP: net.ParseIP("::ffff:198.19.255.1"), Mask: net.CIDRMask(128, 128)}}}) {
		t.Fatal("ambiguous mapped allocation ignored")
	}
	if !tunProbeOverlap(nil, []netlink.Addr{{}}) {
		t.Fatal("unknown interface allocation ignored")
	}
	if tunProbeOverlap([]netlink.Route{{Dst: default4}}, nil) {
		t.Fatal("default mistaken for allocated subnet")
	}
	for _, cidr := range []string{"198.18.0.0/15", "198.19.255.1/32", "2001:db8:2316::/48", "2001:db8:2316:3::2/128"} {
		_, prefix, _ := net.ParseCIDR(cidr)
		if !tunProbeOverlap([]netlink.Route{{Dst: prefix}}, nil) || !tunProbeOverlap(nil, []netlink.Addr{{IPNet: prefix}}) {
			t.Fatal("overlap ignored", cidr)
		}
	}
	_, other, _ := net.ParseCIDR("192.0.2.0/24")
	if tunProbeOverlap([]netlink.Route{{Dst: other}}, nil) {
		t.Fatal("unrelated subnet")
	}
}
func TestAndroidOriginalTunOwnership(t *testing.T) {
	if runtime.GOOS != "android" || os.Getenv("ZM_ANDROID_TUN_PROBE") != "1" {
		t.Skip("explicit Android TUN ownership probe only")
	}
	if os.Geteuid() != 0 {
		t.Fatal("root required")
	}
	n := kernelTunNetwork()
	if _, err := n.byName(podTunName); err == nil {
		t.Skip("TUN name occupied")
	} else if !tunMissing(err) {
		t.Fatal(err)
	}
	baselineRules := map[int][]netlink.Rule{}
	baselineRoutes := map[int][]netlink.Route{}
	for _, family := range []int{unix.AF_INET, unix.AF_INET6} {
		routes, err := netlink.RouteListFiltered(family, &netlink.Route{Table: unix.RT_TABLE_UNSPEC}, netlink.RT_FILTER_TABLE)
		if err != nil {
			t.Fatal(err)
		}
		baselineRoutes[family] = routes
		rules, err := netlink.RuleList(family)
		if err != nil {
			t.Fatal(err)
		}
		baselineRules[family] = rules
		addresses, err := netlink.AddrList(nil, family)
		if err != nil {
			t.Fatal(err)
		}
		if tunProbeOverlap(routes, addresses) {
			t.Skip("probe subnet overlaps current configuration")
		}
	}
	defer func() {
		for family, before := range baselineRules {
			after, err := netlink.RuleList(family)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Error("policy rules changed during probe", err)
			}
			routes, err := netlink.RouteListFiltered(family, &netlink.Route{Table: unix.RT_TABLE_UNSPEC}, netlink.RT_FILTER_TABLE)
			if err != nil || !reflect.DeepEqual(baselineRoutes[family], routes) {
				t.Error("route inventory changed during probe", err)
			}
		}
	}()
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if err = n.prepare(dir, owner); err != nil {
		t.Fatal(err)
	}
	box, err := engine.Build(tunProbeConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			if err := box.Close(time.Second); err != nil {
				t.Error("engine cleanup", err)
			}
		}
		if err := n.release(dir, owner, false); err != nil {
			t.Error("TUN intent cleanup", err)
		}
	}()
	if err = box.Start(); err != nil {
		t.Fatal(err)
	}
	index, err := n.confirm(dir, owner)
	if err != nil {
		t.Fatal(err)
	}
	link, err := n.byIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	if link.Attrs().Name != podTunName || link.Attrs().Alias != tunOwnerAlias(owner) {
		t.Fatal("wrong TUN identity")
	}
	if err = ownTunDescriptor(); err != nil {
		t.Fatal(err)
	}
	if err = box.Close(time.Second); err != nil {
		t.Fatal(err)
	}
	closed = true
	if _, err = n.byName(podTunName); !tunMissing(err) {
		t.Fatal("nonpersistent TUN didn't disappear")
	}
	if err = n.release(dir, owner, false); err != nil {
		t.Fatal(err)
	}
	if err = releaseJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	// Exercise the existing-interface case using only an interface held by this
	// test's own nonpersistent descriptor. No UID rules or table routes are added.
	device := "/dev/tun"
	if _, err := os.Stat(device); os.IsNotExist(err) {
		device = "/dev/net/tun"
	}
	fd, err := unix.Open(device, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	fdClosed := false
	defer func() {
		if !fdClosed {
			unix.Close(fd)
		}
	}()
	request, err := unix.NewIfreq(podTunName)
	if err != nil {
		t.Fatal(err)
	}
	request.SetUint16(unix.IFF_TUN | unix.IFF_NO_PI | unix.IFF_TUN_EXCL)
	if err = unix.IoctlIfreq(fd, unix.TUNSETIFF, request); err != nil {
		t.Fatal(err)
	}
	existing, err := n.byName(podTunName)
	if err != nil {
		t.Fatal(err)
	}
	if err = netlink.LinkSetAlias(existing, "zm-podkapot-probe-existing"); err != nil {
		t.Fatal(err)
	}
	beforeFlags, beforeMTU := existing.Attrs().Flags, existing.Attrs().MTU
	before, err := netlink.AddrList(existing, netlink.FAMILY_ALL)
	if err != nil {
		t.Fatal(err)
	}
	second, err := engine.Build(tunProbeConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	secondClosed := false
	defer func() {
		if secondClosed {
			return
		}
		if err := second.Close(time.Second); err != nil {
			t.Error("existing-interface probe cleanup", err)
		}
	}()
	if err = second.Start(); err == nil {
		t.Fatal("existing TUN accepted")
	}
	after, err := netlink.AddrList(existing, netlink.FAMILY_ALL)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("existing TUN addresses changed", err)
	}
	still, err := n.byIndex(existing.Attrs().Index)
	if err != nil || still.Attrs().Name != podTunName || still.Attrs().Alias != "zm-podkapot-probe-existing" || still.Attrs().Flags != beforeFlags || still.Attrs().MTU != beforeMTU {
		t.Fatal("existing TUN identity changed", err)
	}
	if err = second.Close(time.Second); err != nil {
		t.Fatal(err)
	}
	secondClosed = true
	if err = unix.Close(fd); err != nil {
		t.Fatal(err)
	}
	fdClosed = true
	if _, err = n.byName(podTunName); !tunMissing(err) {
		t.Fatal("probe-owned interface remains after descriptor close")
	}

}
