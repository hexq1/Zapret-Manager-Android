package main

import (
	"errors"
	"net/netip"
	"reflect"

	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

const podRouteTable = 23164
const podRulePriority = 8989

type uidRuleExecutor struct {
	routes func(int) ([]netlink.Route, error)
	// A nonempty scope is only for the limited kernel probe, never user routing.
	scope    netip.Prefix
	list     func(int) ([]netlink.Rule, error)
	add, del func(*netlink.Rule) error
}

func kernelUIDRules() uidRuleExecutor {
	return uidRuleExecutor{list: netlink.RuleList, add: netlink.RuleAdd, del: netlink.RuleDel,
		routes: func(family int) ([]netlink.Route, error) {
			return netlink.RouteListFiltered(family, &netlink.Route{Table: podRouteTable}, netlink.RT_FILTER_TABLE)
		}}
}
func (e uidRuleExecutor) want(r uidRule) (*netlink.Rule, error) {
	if !e.scope.IsValid() {
		return nil, errors.New("full UID routing requires an owned route plan")
	}
	if r.uid < 10000 || r.uid > 19999 {
		return nil, errors.New("invalid application UID")
	}
	family := unix.AF_INET
	if r.ipv6 {
		family = unix.AF_INET6
	}
	if e.scope.IsValid() {
		test4 := netip.MustParsePrefix("198.18.0.0/15")
		test6 := netip.MustParsePrefix("2001:db8::/32")
		addr := e.scope.Addr()
		if addr.Is4In6() || e.scope != e.scope.Masked() || addr.Is6() != r.ipv6 ||
			e.scope.Bits() != addr.BitLen() || (!test4.Contains(addr) && !test6.Contains(addr)) {
			return nil, errors.New("invalid kernel probe scope")
		}
	}
	rule := netlink.NewRule()
	rule.Family = family
	rule.Priority = podRulePriority
	rule.Table = podRouteTable
	rule.UIDRange = netlink.NewRuleUIDRange(uint32(r.uid), uint32(r.uid))
	rule.Dst = e.scope
	return rule, nil
}
func (e uidRuleExecutor) change(r uidRule, add bool) error {
	want, err := e.want(r)
	if err != nil {
		return err
	}
	if e.list == nil || e.add == nil || e.del == nil {
		return errors.New("missing netlink executor")
	}
	if add {
		if e.routes == nil {
			return errors.New("missing route inventory")
		}
		routes, err := e.routes(want.Family)
		if err != nil {
			return err
		}
		if len(routes) != 0 {
			return errors.New("kernel probe table occupied")
		}
	}
	rows, err := e.list(want.Family)
	if err != nil {
		return err
	}
	count := 0
	for _, row := range rows {
		if row.Priority != podRulePriority {
			continue
		}
		// Preserve all selectors. Sharing a numeric table is not evidence of ownership.
		if row.UIDRange == nil || row.UIDRange.Start != row.UIDRange.End {
			return errors.New("PodKapot rule priority occupied")
		}
		expected, err := e.want(uidRule{int(row.UIDRange.Start), r.ipv6})
		if err != nil || !reflect.DeepEqual(row, *expected) {
			return errors.New("PodKapot rule priority occupied")
		}
		if row.UIDRange.Start == uint32(r.uid) {
			count++
		}
	}
	if count > 1 {
		return errors.New("ambiguous PodKapot UID rule")
	}
	if add {
		if count == 1 {
			return nil
		}
		return e.add(want)
	}
	if count == 0 {
		return nil
	}
	return e.del(want)
}
