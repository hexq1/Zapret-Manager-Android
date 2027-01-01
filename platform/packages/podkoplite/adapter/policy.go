package main

import (
	"context"
	"errors"
)

// A dry-run models single-UID rules only. There is deliberately no command
// runner, interface creation or global route in the editor.
type uidRule struct {
	uid  int
	ipv6 bool
}
type uidPolicy struct {
	owned  []uidRule
	change func(rule uidRule, add bool) error
}

func (p *uidPolicy) clear() error {
	var failure error
	for i := len(p.owned) - 1; i >= 0; i-- {
		if err := p.change(p.owned[i], false); err != nil {
			failure = errors.Join(failure, err)
			continue
		}
		p.owned = append(p.owned[:i], p.owned[i+1:]...)
	}
	return failure
}
func (p *uidPolicy) install(ctx context.Context, selection []appID, ipv6 bool, inventory func(context.Context) ([]appID, error)) error {
	if len(p.owned) != 0 {
		return errors.New("Остались правила предыдущего запуска")
	}
	// Resolve again after compilation, even when the numeric IDs are unchanged.
	verify := func() ([]int, error) {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		catalog, e := inventory(ctx)
		if e != nil {
			return nil, e
		}
		return selectedUIDs(catalog, selection)
	}
	ids, e := verify()
	if e != nil {
		return e
	}
	for _, v6 := range []bool{false, true} {
		if v6 && !ipv6 {
			break
		}
		for _, uid := range ids {
			if e = ctx.Err(); e != nil {
				return errors.Join(e, p.clear())
			}
			r := uidRule{uid, v6}
			if e = p.change(r, true); e != nil {
				return errors.Join(e, p.clear())
			}
			p.owned = append(p.owned, r)
		}
	}
	if _, e = verify(); e != nil {
		return errors.Join(e, p.clear())
	}
	return nil
}

func previewPolicy(ctx context.Context, selection []appID, ipv6 bool, inventory func(context.Context) ([]appID, error)) error {
	rules := make(map[uidRule]bool)
	p := uidPolicy{change: func(rule uidRule, add bool) error {
		if rules[rule] == add {
			return incompatible
		}
		if add {
			rules[rule] = true
		} else {
			delete(rules, rule)
		}
		return nil
	}}
	if e := p.install(ctx, selection, ipv6, inventory); e != nil {
		return e
	}
	return p.clear()
}
