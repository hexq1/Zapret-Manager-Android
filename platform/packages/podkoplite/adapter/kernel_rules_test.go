package main

import (
	"errors"
	"net/netip"
	"os"
	"reflect"
	"testing"

	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

func TestKernelRuleBoundaries(t *testing.T) {
	e := kernelUIDRules()
	e.routes = func(int) ([]netlink.Route, error) { return nil, nil }
	e.scope = netip.MustParsePrefix("198.18.0.1/32")
	calls := 0
	rows := []netlink.Rule{}
	e.list = func(int) ([]netlink.Rule, error) { return rows, nil }
	e.add = func(r *netlink.Rule) error { calls++; rows = append(rows, *r); return nil }
	e.del = func(r *netlink.Rule) error {
		calls++
		if len(rows) != 1 || !reflect.DeepEqual(rows[0], *r) {
			t.Fatal("broad deletion")
		}
		rows = nil
		return nil
	}
	rule := uidRule{10001, false}
	if e.change(rule, true) != nil || e.change(rule, true) != nil || calls != 1 {
		t.Fatal("add not idempotent")
	}
	foreign := rows[0]
	foreign.OifName = "unrelated"
	rows = append(rows, foreign)
	if e.change(rule, false) == nil || calls != 1 {
		t.Fatal("foreign rule touched")
	}
	rows = rows[:1]
	if e.change(rule, false) != nil || e.change(rule, false) != nil || calls != 2 {
		t.Fatal("delete not idempotent")
	}
	for _, uid := range []int{0, 2000, 9999, 20000, 110001} {
		if e.change(uidRule{uid, false}, true) == nil {
			t.Fatal("unsafe UID")
		}
	}
	for _, scope := range []string{"0.0.0.0/0", "127.0.0.1/32", "198.18.0.0/24", "2001:db8::1/128"} {
		e.scope = netip.MustParsePrefix(scope)
		if e.change(rule, true) == nil {
			t.Fatal("unsafe probe scope", scope)
		}
	}
	e.scope = netip.MustParsePrefix("198.18.0.1/32")
	expected, _ := e.want(rule)
	rows = []netlink.Rule{*expected, *expected}
	if e.change(rule, false) == nil {
		t.Fatal("ambiguous ownership")
	}
	rows = nil
	e.routes = func(int) ([]netlink.Route, error) { return []netlink.Route{{Table: podRouteTable}}, nil }
	if e.change(rule, true) == nil {
		t.Fatal("occupied route table accepted")
	}
	e.routes = func(int) ([]netlink.Route, error) { return nil, errors.New("route inventory failure") }
	if e.change(rule, true) == nil {
		t.Fatal("ignored route inventory failure")
	}
	e.routes = func(int) ([]netlink.Route, error) { return nil, nil }
	e.scope = netip.Prefix{}
	if e.change(rule, true) == nil {
		t.Fatal("full UID routing enabled")
	}
	e.scope = netip.MustParsePrefix("198.18.0.1/32")
	e.list = func(int) ([]netlink.Rule, error) { return nil, errors.New("fixture failure") }
	if e.change(rule, false) == nil {
		t.Fatal("ignored read error")
	}
}
func TestAndroidKernelUIDRule(t *testing.T) {
	if os.Getenv("ZM_KERNEL_UID_PROBE") != "1" {
		t.Skip("explicit isolated kernel probe only")
	}
	for _, scope := range []string{"198.18.0.1/32", "2001:db8::1/128"} {
		e := kernelUIDRules()
		e.scope = netip.MustParsePrefix(scope)
		rule := uidRule{10001, e.scope.Addr().Is6()}
		want, err := e.want(rule)
		if err != nil {
			t.Fatal(err)
		}
		before, err := e.list(want.Family)
		if err != nil {
			t.Fatal(err)
		}
		routes, err := netlink.RouteListFiltered(want.Family, &netlink.Route{Table: podRouteTable}, netlink.RT_FILTER_TABLE)
		if err != nil {
			t.Fatal(err)
		}
		if len(routes) != 0 {
			t.Skip("probe table occupied")
		}
		for _, row := range before {
			if row.Priority == podRulePriority {
				t.Fatal("probe priority occupied")
			}
		}
		defer func() {
			if err := e.change(rule, false); err != nil {
				// Remove only the exact tuple checked absent before this probe.
				fallback := netlink.RuleDel(want)
				if fallback != nil && !errors.Is(fallback, unix.ENOENT) && !errors.Is(fallback, unix.ESRCH) {
					t.Error("exact probe cleanup", fallback)
				}
				t.Error("executor cleanup", err)
			}
		}()
		if err = e.change(rule, true); err != nil {
			t.Fatal(err)
		}
		if err = e.change(rule, true); err != nil {
			t.Fatal("duplicate add", err)
		}
		rows, err := e.list(want.Family)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, row := range rows {
			if row.Priority == podRulePriority {
				found++
			}
		}
		if found != 1 {
			t.Fatal("kernel did not retain exact UID rule")
		}
		if err = e.change(rule, false); err != nil {
			t.Fatal("remove", err)
		}
		if err = e.change(rule, false); err != nil {
			t.Fatal("repeat remove", err)
		}
		after, err := e.list(want.Family)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatal("kernel rule inventory changed", err)
		}
	}
}
