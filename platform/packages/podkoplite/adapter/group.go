package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/podkop-net/podkop-experimental/src/backend/engine"
	"github.com/podkop-net/podkop-experimental/src/backend/plan"
	"github.com/podkop-net/podkop-experimental/src/backend/subscription"
)

// Keep the compiler's selectors, fallback tiers, member filters and URL-test
// policy. A one-shot check must never activate the router's inbounds, DNS,
// cache, controller or TPROXY routes.
type probeGroup struct {
	started time.Time
	box     *engine.Instance
	rule    plan.RuleTags
	display map[string]string
}

func startProbeGroup(p *plan.Result, servers []subscription.Server, pin, target string) (*probeGroup, error) {
	rule := p.Tags.Rules["main"]
	invalid := errors.New("Нет подходящей группы PodKapot")
	if rule.Selector == "" || rule.Test == "" {
		return nil, invalid
	}
	var cfg struct{ Outbounds []object }
	if json.Unmarshal(p.Config, &cfg) != nil {
		return nil, invalid
	}
	tags := map[string]string{}
	for i, n := range servers {
		if !n.Usable() {
			continue
		}
		if _, ok := tags[n.Name]; ok {
			return nil, invalid
		}
		tags[n.Name] = nodeTag(i)
	}
	g := &probeGroup{rule: rule, display: map[string]string{}}
	choice := ""
	for _, out := range cfg.Outbounds {
		tag, _ := out["tag"].(string)
		owner := p.Tags.Outbounds[tag]
		switch out["type"] {
		case "selector":
			if tag != rule.Selector {
				return nil, invalid
			}
		case "urltest":
			if owner.Rule != "main" {
				return nil, invalid
			}
			// One fixed URL, identical to the single-server probe. No background
			// DNS checks or file downloads from other URLs during an explicit check.
			delete(out, "udp_test")
			delete(out, "url")
			out["urls"] = []string{target}
			if _, ok := out["loss_url"]; ok {
				out["loss_url"] = target
			}
		case "block", "direct":
			if owner.Source != "" {
				return nil, invalid
			}
		default:
			if owner.Source != "src1" || owner.Via != "" || tags[owner.Server] == "" {
				return nil, invalid
			}
			g.display[tag] = tags[owner.Server]
			if pin != "" && owner.Server == pin {
				choice = tag
			}
		}
	}
	if len(g.display) == 0 || pin != "" && choice == "" {
		return nil, invalid
	}
	b, e := json.Marshal(object{"log": object{"disabled": true}, "outbounds": cfg.Outbounds})
	if e != nil {
		return nil, e
	}
	g.box, e = engine.Build(b)
	if e != nil {
		return nil, e
	}
	g.started = time.Now()
	if e = g.box.Start(); e == nil && choice != "" {
		e = g.box.Choose(rule.Selector, choice)
	}
	if e != nil {
		g.box.Close(time.Second)
		return nil, e
	}
	return g, nil
}

func (g *probeGroup) measure(ctx context.Context) (object, error) {
	// The original URLTestGroup starts its first round in PostStart.
	// Calling TestGroup while that round is active returns an empty result
	// and schedules a redundant recheck. Read only results of this instance.
	tags := make([]string, 0, len(g.display))
	for tag := range g.display {
		tags = append(tags, tag)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	for {
		states, e := g.box.OutboundStates(tags)
		if e != nil {
			return nil, e
		}
		safe := map[string]uint16{}
		completed := 0
		for _, tag := range tags {
			st := states[tag]
			if !st.Passed.Before(g.started) && st.Delay != 0 {
				safe[g.display[tag]] = st.Delay
				completed++
			} else if !st.Failed.Before(g.started) {
				completed++
			}
		}
		if completed == len(tags) {
			return object{"res": safe}, nil
		}
		select {
		case <-ctx.Done():
			return object{"res": safe}, nil
		case <-tick.C:
		}
	}
}

func (s *session) groupPing(ctx context.Context, nodes []subscription.Server, selector, target string) (object, error) {
	p, e := s.compile(nodes)
	if e != nil {
		return nil, e
	}
	if selector == "" || selector != p.Tags.Rules["main"].Selector {
		return nil, errors.New("Группа изменилась")
	}
	g, e := startProbeGroup(p, nodes, s.saved.Pin, target)
	if e != nil {
		return nil, e
	}
	defer g.box.Close(time.Second)
	return g.measure(ctx)
}
