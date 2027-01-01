package main

import (
	"context"
	"errors"
	"testing"
)

func TestUIDPolicy(t *testing.T) {
	apps := []appID{{"one", 10001}, {"two", 10002}}
	ctx := t.Context()
	inv := func(context.Context) ([]appID, error) { return apps, nil }
	if err := previewPolicy(ctx, apps, true, inv); err != nil {
		t.Fatal(err)
	}
	for _, v6 := range []bool{true, false} {
		n := 2
		if v6 {
			n = 4
		}
		for fail := 0; fail <= n; fail++ {
			applied := []uidRule{}
			p := uidPolicy{change: func(r uidRule, add bool) error {
				i := len(applied)
				if add {
					if i == fail {
						return incompatible
					}
					if r.uid != apps[i%2].UID || r.ipv6 != (i >= 2) {
						t.Fatal(r)
					}
					applied = append(applied, r)
				} else {
					if i == 0 || applied[i-1] != r {
						t.Fatal("cleanup order")
					}
					applied = applied[:i-1]
				}
				return nil
			}}
			err := p.install(ctx, apps, v6, inv)
			if (err == nil) != (fail == n) || (err == nil && len(applied) != n) || (err != nil && len(applied) != 0) {
				t.Fatal("partial transaction", fail)
			}
			if p.clear() != nil || p.clear() != nil || len(applied) != 0 {
				t.Fatal("cleanup")
			}
		}
	}
	calls := 0
	changed := func(context.Context) ([]appID, error) {
		calls++
		if calls == 1 {
			return apps, nil
		}
		return []appID{{"other", 10001}, apps[1]}, nil
	}
	blocked := true
	p := uidPolicy{change: func(r uidRule, add bool) error {
		if !add && r.uid == 10001 && blocked {
			return incompatible
		}
		return nil
	}}
	err := p.install(ctx, apps, false, changed)
	if !errors.Is(err, changedApps) || !errors.Is(err, incompatible) || len(p.owned) != 1 || p.owned[0].uid != 10001 {
		t.Fatal("replacement and failed rollback")
	}
	if p.install(ctx, apps, false, inv) == nil {
		t.Fatal("overwriting leaked rule")
	}
	blocked = false
	if p.clear() != nil || len(p.owned) != 0 {
		t.Fatal("retry cleanup")
	}
	if p.install(ctx, apps, false, changed) != changedApps || len(p.owned) != 0 {
		t.Fatal("stale owner")
	}
}
