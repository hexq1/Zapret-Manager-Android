// Mixomo offline route preview using MagiTrickle's actual group priorities,
// namespace, wildcard, regex and subnet matchers. No traffic is intercepted.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"magitrickle/models"
	"magitrickle/rulesets"
	"net/netip"
	"os"
	"slices"
	"strings"
)

type query struct{ Domain, IP string }
type result struct {
	Matched          bool
	Group, Interface string
}

func compile(input []byte) ([]rulesets.RuleSet, error) {
	var cfg models.Config
	if e := yaml.Unmarshal(input, &cfg); e != nil {
		return nil, e
	}
	var groups []*models.Group
	var subs []*models.Subscription
	if cfg.Groups != nil {
		groups = *cfg.Groups
	}
	if cfg.Subscriptions != nil {
		subs = *cfg.Subscriptions
	}
	for _, g := range groups {
		if g != nil && g.Priority == 0 {
			g.Priority = models.DefaultGroupPriority
		}
		if g == nil || g.Interface != "Mihomo" || models.ValidatePriority(g.Priority) != nil {
			return nil, errors.New("invalid group")
		}
		for _, r := range g.Rules {
			if r == nil || r.Compile() != nil {
				return nil, errors.New("invalid rule")
			}
		}
	}
	for _, s := range subs {
		if s != nil && s.Priority == 0 {
			s.Priority = models.DefaultSubscriptionPriority
		}
		if s == nil || s.Interface != "Mihomo" || models.ValidatePriority(s.Priority) != nil {
			return nil, errors.New("invalid subscription")
		}
		for _, r := range s.Rules {
			if r == nil {
				return nil, errors.New("empty subscription rule")
			}
		}
	}
	return rulesets.Build(subs, groups), nil
}
func lookup(sets []rulesets.RuleSet, q query) result {
	ip, e := netip.ParseAddr(q.IP)
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(q.Domain), "."))
	// rulesets.Build returns ascending priority. Last matching rule wins.
	for _, rs := range slices.Backward(sets) {
		if (host != "" && rs.Matches([]string{host})) || (e == nil && rs.ContainsAddr(ip)) {
			return result{true, rs.Name, rs.Interface}
		}
	}
	return result{}
}
func run() error {
	if len(os.Args) != 2 {
		return errors.New("need MagiTrickle YAML")
	}
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		return e
	}
	sets, e := compile(b)
	if e != nil {
		return e
	}
	var qs []query
	if e = json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&qs); e != nil {
		return e
	}
	out := make([]result, len(qs))
	for i, q := range qs {
		out[i] = lookup(sets, q)
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
func main() {
	if len(os.Args) > 1 && (os.Args[1] == "rpc" || os.Args[1] == "status" || os.Args[1] == "start" || os.Args[1] == "stop") {
		control()
		return
	}
	if run() != nil {
		fmt.Fprintln(os.Stderr, "Проверьте группы MagiTrickle и параметры запроса")
		os.Exit(1)
	}
}
