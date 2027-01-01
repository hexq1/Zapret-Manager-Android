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

func TestKernelRouteOwnership(t *testing.T) {
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	e := kernelRoutes(owner)
	rows := []netlink.Route{}
	calls := 0
	e.list = func(int) ([]netlink.Route, error) { return rows, nil }
	e.add = func(r *netlink.Route) error { rows = append(rows, *r); calls++; return nil }
	e.del = func(r *netlink.Route) error {
		if !reflect.DeepEqual(rows[0], *r) {
			t.Fatal("broad route deletion")
		}
		rows = nil
		calls++
		return nil
	}
	intent := routeIntent{Kind: "unreachable", Destination: netip.MustParsePrefix("0.0.0.0/0")}
	if e.change(intent, true) != nil || e.change(intent, true) != nil || calls != 1 {
		t.Fatal("add")
	}
	foreign := rows[0]
	foreign.Protocol = unix.RTPROT_STATIC
	rows = append(rows, foreign)
	if e.change(intent, false) == nil || calls != 1 {
		t.Fatal("foreign table modified")
	}
	rows = rows[:1]
	if e.change(intent, false) != nil || e.change(intent, false) != nil || calls != 2 {
		t.Fatal("delete")
	}
	e.list = func(int) ([]netlink.Route, error) { return nil, errors.New("fixture error") }
	if e.change(intent, false) == nil {
		t.Fatal("ignored inventory error")
	}
}

func TestAndroidKernelRouteJournal(t *testing.T) {
	if os.Getenv("ZM_KERNEL_ROUTE_PROBE") != "1" {
		t.Skip("explicit isolated route-table probe only")
	}
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	e := kernelRoutes(owner)
	dir := t.TempDir()
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if released {
			return
		}
		if err := clearRouteIntents(dir, owner, false, func(r routeIntent) error { return e.change(r, false) }); err != nil {
			t.Error("route cleanup", err)
		}
	}()
	for _, v6 := range []bool{false, true} {
		family := unix.AF_INET
		prefix := "127.0.0.0/8"
		def := "0.0.0.0/0"
		if v6 {
			family = unix.AF_INET6
			prefix = "::1/128"
			def = "::/0"
		}
		rules, err := netlink.RuleList(family)
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range rules {
			if rule.Table == podRouteTable {
				t.Skip("probe table referenced by a policy rule")
			}
		}
		before, err := e.list(family)
		if err != nil {
			t.Fatal(err)
		}
		if len(before) != 0 {
			t.Skip("probe route table occupied")
		}
		for _, r := range []routeIntent{{IPv6: v6, Kind: "throw", Destination: netip.MustParsePrefix(prefix)}, {IPv6: v6, Kind: "unreachable", Destination: netip.MustParsePrefix(def)}} {
			if err = recordRouteIntent(dir, owner, r); err != nil {
				t.Fatal(err)
			}
			want, err := e.want(r)
			if err != nil {
				t.Fatal(err)
			}
			// Exact fallback cleanup is limited to this tuple, checked absent above.
			defer func(want netlink.Route) {
				err := netlink.RouteDel(&want)
				if err != nil && !errors.Is(err, unix.ENOENT) && !errors.Is(err, unix.ESRCH) {
					t.Error("exact route cleanup", err)
				}
			}(want)
			if err = e.change(r, true); err != nil {
				t.Fatal(err)
			}
			if err = e.change(r, true); err != nil {
				rows, _ := e.list(family)
				for _, row := range rows {
					if row.Type != want.Type {
						continue
					}
					a, b := reflect.ValueOf(normalizedRoute(row)), reflect.ValueOf(normalizedRoute(want))
					for n := 0; n < a.NumField(); n++ {
						if !reflect.DeepEqual(a.Field(n).Interface(), b.Field(n).Interface()) {
							t.Logf("kernel field %s: wanted=%v observed=%v", a.Type().Field(n).Name, b.Field(n).Interface(), a.Field(n).Interface())
						}
					}
				}
				t.Fatal("repeat add", err)
			}
		}
		if err = clearRouteIntents(dir, owner, false, func(r routeIntent) error { return e.change(r, false) }); err != nil {
			t.Fatal(err)
		}
		after, err := e.list(family)
		if err != nil || len(after) != 0 {
			t.Fatal("route inventory not restored", err)
		}
	}
	if err = releaseJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	released = true
}
