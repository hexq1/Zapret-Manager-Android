package main

import (
	"errors"
	"net"
	"reflect"

	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

const podRouteProtocol = 242

type routeExecutor struct {
	owner    processOwner
	list     func(int) ([]netlink.Route, error)
	add, del func(*netlink.Route) error
}

func kernelRoutes(owner processOwner) routeExecutor {
	return routeExecutor{owner: owner, add: netlink.RouteAdd, del: netlink.RouteDel,
		list: func(family int) ([]netlink.Route, error) {
			return netlink.RouteListFiltered(family, &netlink.Route{Table: podRouteTable}, netlink.RT_FILTER_TABLE)
		}}
}
func (e routeExecutor) want(r routeIntent) (netlink.Route, error) {
	var out netlink.Route
	if !e.owner.valid() || !r.valid(e.owner) {
		return out, errors.New("invalid owned route")
	}
	family := unix.AF_INET
	if r.IPv6 {
		family = unix.AF_INET6
	}
	out = netlink.Route{Family: family, Table: podRouteTable, Protocol: podRouteProtocol, Type: unix.RTN_THROW, Priority: 100}
	out.Dst = &net.IPNet{IP: net.IP(r.Destination.Addr().AsSlice()), Mask: net.CIDRMask(r.Destination.Bits(), r.Destination.Addr().BitLen())}
	switch r.Kind {
	case "unreachable":
		out.Type = unix.RTN_UNREACHABLE
		out.Priority = 32000
	case "tun":
		out.Type = unix.RTN_UNICAST
		out.LinkIndex = r.LinkIndex
		out.Scope = unix.RT_SCOPE_LINK
	}
	return out, nil
}
func normalizedRoute(r netlink.Route) netlink.Route {
	// Reject routes can report an implicit loopback device. Their route type
	// never forwards traffic to it and deletion doesn't specify that device.
	if r.Type == unix.RTN_THROW || r.Type == unix.RTN_UNREACHABLE {
		r.LinkIndex = 0
	}
	if r.Dst != nil {
		bits, _ := r.Dst.Mask.Size()
		if bits == 0 {
			r.Dst = nil
		}
	}
	return r
}
func (e routeExecutor) change(r routeIntent, add bool) error {
	if e.list == nil || e.add == nil || e.del == nil {
		return errors.New("missing route executor")
	}
	want, err := e.want(r)
	// When TUN has vanished, Linux removes its interface routes. Do not look up
	// a possibly reused link index just to clean an absent route.
	if err != nil {
		return err
	}
	rows, err := e.list(want.Family)
	if err != nil {
		return err
	}
	count := 0
	for _, row := range rows {
		if row.Protocol != podRouteProtocol {
			return errors.New("PodKapot route table occupied")
		}
		if reflect.DeepEqual(normalizedRoute(row), normalizedRoute(want)) {
			count++
		}
		// A route of another protocol is never ours. Other intents of this
		// protocol are cleaned independently through the journal, without flush.
	}
	if count > 1 {
		return errors.New("ambiguous owned route")
	}
	if (add || count > 0) && r.Kind == "tun" {
		link, err := netlink.LinkByIndex(r.LinkIndex)
		if err != nil {
			return err
		}
		if link.Attrs().Name != "zm-podkapot" || link.Attrs().Alias != r.Alias || link.Attrs().Flags&net.FlagUp == 0 {
			return errors.New("TUN ownership mismatch")
		}
	}
	if add {
		if count == 1 {
			return nil
		}
		return e.add(&want)
	}
	if count == 0 {
		return nil
	}
	err = e.del(&want)
	if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ESRCH) {
		return nil
	}
	return err
}
