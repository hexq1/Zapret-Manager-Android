package main

import (
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/podkop-net/podkop-experimental/src/backend/plan"
)

// Share only the transport facts with the platform model. Neither the
// subscription nor the generated config belongs in the fixture.
func TestTransitProfile(t *testing.T) {
	raw, e := os.ReadFile("testdata/transit.json")
	var profiles map[string]object
	if e != nil || json.Unmarshal(raw, &profiles) != nil || len(profiles) != 2 {
		t.Fatal("missing transit fixture", e)
	}
	for _, mode := range []string{"bypass", "podkop"} {
		t.Run(mode, func(t *testing.T) {
			s, e := openSession(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer os.RemoveAll(s.dir)
			s.root = os.Getenv("PL_RELEASE")
			ctx := t.Context()
			arg := `{"url":"https://example.invalid/list","mode":"fastest","nodes":"First\nSecond","svc":"1","services":"discord","st":"1","dns":"quad9","bt":"bypass","v6":"` + mode + `"}`
			if _, e = s.save(ctx, arg, []byte(feed)); e != nil {
				t.Fatal(e)
			}
			nodes, e := parseFeed(ctx, s.saved.Feed)
			if e != nil {
				t.Fatal(e)
			}
			original, e := s.compileFor(nodes, plan.Facts{IPv6: true})
			if e != nil {
				t.Fatal(e)
			}
			apps := []appID{{"org.example.client", 10001}}
			p, e := androidPlan(original, apps, apps)
			if e != nil {
				t.Fatal(e)
			}
			var cfg struct {
				Inbounds []struct {
					Type, Stack, Tag string
					Address          []netip.Prefix
					AutoRoute        *bool `json:"auto_route"`
					AutoRedirect     *bool `json:"auto_redirect"`
				}
				Route struct{ Rules []struct{ Action string } }
			}
			if json.Unmarshal(p.Config, &cfg) != nil || len(cfg.Inbounds) != 1 {
				t.Fatal("unexpected listener")
			}
			in := cfg.Inbounds[0]
			if in.Type != "tun" || in.Tag != "tun-in" || in.AutoRoute == nil || *in.AutoRoute || in.AutoRedirect == nil || *in.AutoRedirect {
				t.Fatal("unexpected routing")
			}
			facts := object{"stack": in.Stack, "ipv4": false, "ipv6": false}
			for _, prefix := range in.Address {
				if prefix.Addr().Is4() {
					facts["ipv4"] = true
				} else if prefix.Addr().Is6() {
					facts["ipv6"] = true
				}
			}
			for _, rule := range cfg.Route.Rules {
				if rule.Action == "hijack-dns" {
					facts["dns"] = "tun-hijack"
				}
			}
			policy := uidPolicy{change: func(uidRule, bool) error { return nil }}
			if e = policy.install(ctx, apps, p.IPv6, func(_ context.Context) ([]appID, error) { return apps, nil }); e != nil {
				t.Fatal(e)
			}
			expected := []uidRule{{10001, false}}
			if facts["ipv6"] == true {
				expected = append(expected, uidRule{10001, true})
			}
			if slices.Equal(policy.owned, expected) && slices.Equal(p.UIDRanges, []string{"10001-10001"}) {
				facts["source"] = "uid"
			}
			if !reflect.DeepEqual(facts, profiles[mode]) {
				t.Fatal("transport changed", facts)
			}
		})
	}
}
