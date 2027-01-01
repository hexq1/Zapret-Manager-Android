package androidapps

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
)

func TestOwnerApps(t *testing.T) {
	raw := []byte("package:org.foo.z uid:19999\npackage:org.foo.a uid:10000\npackage:org.foo.shared uid:10003\npackage:org.other uid:110000\npackage:org.system uid:2000\npackage:org.zapret.platform uid:10001\npackage:org.sandbox uid:20000\n")
	all := append(slices.Clone(raw), []byte("package:org.system.shared uid:10003\npackage:org.system.solo uid:11000\n")...)
	apps, e := Eligible(all, raw)
	if e != nil || !slices.Equal(apps, []ID{{"org.foo.a", 10000}, {"org.foo.z", 19999}, {"org.system.solo", 11000}}) {
		t.Fatal(apps, e)
	}
	for _, bad := range [][]byte{nil, []byte("error"), raw[:25], append(slices.Clone(raw), raw...)} {
		if _, e := Eligible(bad, raw); e == nil {
			t.Fatal("bad inventory accepted")
		}
	}
	if _, e := Eligible(all, []byte("package:org.foo.a uid:10002")); e == nil {
		t.Fatal("inconsistent snapshots")
	}
}

func TestListUnavailable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux missing-command boundary")
	}
	if _, err := List(context.Background()); !errors.Is(err, ErrCatalog) {
		t.Fatal("unavailable PackageManager accepted", err)
	}
}

func TestInventorySnapshot(t *testing.T) {
	const first = "package:org.app uid:10001\npackage:org.system.solo uid:11000\n"
	const third = "package:org.app uid:10001\n"
	for _, tc := range []struct {
		name, after string
		fail        int
		cancel      bool
		good        bool
	}{
		{name: "stable", after: first, good: true},
		{name: "reordered", after: "package:org.system.solo uid:11000\npackage:org.app uid:10001\n", good: true},
		{name: "system UID replaced", after: "package:org.app uid:10001\npackage:org.system.replaced uid:11000\n"},
		{name: "app removed", after: "package:org.system.solo uid:11000\n"},
		{name: "malformed final", after: "error"},
		{name: "first read failure", after: first, fail: 1},
		{name: "third read failure", after: first, fail: 2},
		{name: "last read failure", after: first, fail: 3},
		{name: "cancelled last read", after: first, cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			apps, err := readInventory(ctx, func(got context.Context, flags ...string) ([]byte, error) {
				calls++
				if got != ctx || (calls == 2 && !slices.Equal(flags, []string{"-3"})) || (calls != 2 && len(flags) != 0) {
					t.Fatal("unexpected query")
				}
				if calls == tc.fail {
					return nil, errors.New("unavailable")
				}
				if calls == 1 {
					return []byte(first), nil
				}
				if calls == 2 {
					return []byte(third), nil
				}
				if tc.cancel {
					cancel()
				}
				return []byte(tc.after), nil
			})
			if tc.good {
				if err != nil || calls != 3 || len(apps) != 2 {
					t.Fatal("stable snapshot rejected", err)
				}
			} else if !errors.Is(err, ErrCatalog) || apps != nil {
				t.Fatal("unstable snapshot accepted")
			}
		})
	}
}
