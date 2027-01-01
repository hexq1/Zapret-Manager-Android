package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"path/filepath"
	"strings"
)

type routeRule struct {
	Domain       []string `json:"domain,omitempty"`
	DomainSuffix []string `json:"domain_suffix,omitempty"`
	IPCIDR       []string `json:"ip_cidr,omitempty"`
	Port         []int    `json:"port,omitempty"`
	Network      []string `json:"network,omitempty"`
	RuleSet      []string `json:"rule_set,omitempty"`
	Outbound     string   `json:"outbound"`
}

type routeRuleSet struct {
	Type   string `json:"type"`
	Tag    string `json:"tag"`
	Format string `json:"format"`
	Path   string `json:"path"`
}

type routeInput struct {
    Final string `json:"final,omitempty"`

	Rules   []json.RawMessage `json:"rules"`
	RuleSet []routeRuleSet    `json:"rule_set,omitempty"`
}

func routeParse(data []byte) (map[string]any, error) {
	return parseRouteFor(data, standaloneDestination)
}

func standaloneDestination(tag string) bool { return tag == "direct" || tag == "proxy" }

func parseRouteFor(data []byte, valid func(string) bool) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var input routeInput
	if err := decoder.Decode(&input); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("trailing route JSON")
	}
	if len(input.Rules) == 0 || len(input.Rules) > 256 {
		return nil, errors.New("invalid rule count")
	}
	sets := make(map[string]bool)
	if len(input.RuleSet) > 16 {
		return nil, errors.New("too many rule sets")
	}
	for _, set := range input.RuleSet {
		if set.Type != "local" || set.Format != "binary" || !safeRuleTag(set.Tag) || sets[set.Tag] ||
			!filepath.IsAbs(set.Path) || filepath.Ext(set.Path) != ".srs" ||
			strings.Contains(set.Path, "/../") || strings.Contains(set.Path, "/./") || strings.ContainsAny(set.Path, "\n\r\x00") {
			return nil, errors.New("invalid local rule set")
		}
		sets[set.Tag] = true
	}
	rules := make([]routeRule, 0, len(input.Rules))
	for _, raw := range input.Rules {
		item := json.NewDecoder(bytes.NewReader(raw))
		item.DisallowUnknownFields()
		var rule routeRule
		if err := item.Decode(&rule); err != nil {
			return nil, err
		}
		if !valid(rule.Outbound) {
			return nil, errors.New("invalid outbound")
		}
		if len(rule.Domain)+len(rule.DomainSuffix)+len(rule.IPCIDR)+len(rule.Port)+len(rule.Network)+len(rule.RuleSet) == 0 {
			return nil, errors.New("match criteria required")
		}
		for _, tag := range rule.RuleSet {
			if !sets[tag] {
				return nil, errors.New("unknown rule set")
			}
		}
		for _, domain := range append(rule.Domain, rule.DomainSuffix...) {
			if domain == "" || len(domain) > 253 || strings.ContainsAny(domain, " /\\@#*:") || strings.HasPrefix(domain, ".") {
				return nil, errors.New("invalid domain")
			}
		}
		for _, prefix := range rule.IPCIDR {
			if _, err := netip.ParsePrefix(prefix); err != nil {
				return nil, err
			}
		}
		for _, port := range rule.Port {
			if port < 1 || port > 65535 {
				return nil, errors.New("invalid port")
			}
		}
		for _, network := range rule.Network {
			if network != "tcp" && network != "udp" {
				return nil, errors.New("invalid network")
			}
		}
		rules = append(rules, rule)
	}
	route := map[string]any{
        "rules": rules,
        "rule_set": input.RuleSet,
    }

    if input.Final != "" {
        if !valid(input.Final) {
            return nil, errors.New("invalid final outbound")
        }
        route["final"] = input.Final
    }

    return map[string]any{"route": route}, nil
}

func safeRuleTag(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func routeDestinationValid(tag string) bool {
    return safeRuleTag(tag) &&
        !strings.HasPrefix(tag, "zm-")
}
