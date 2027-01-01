package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/podkop-net/podkop-experimental/src/backend/plan"
	"github.com/podkop-net/podkop-experimental/src/backend/render"
)

// Pass only the counts to the page. The config contains subscription secrets.
// The external Android policy must be checked again before any future start.
type transportPlan struct {
	Config    []byte
	UIDRanges []string
	IPv6      bool
}

var incompatible = errors.New("unsupported Podkop router configuration")

func tunRule(r object) (bool, error) {
	raw, ok := r["inbound"]
	if !ok {
		return true, nil
	}
	if r["invert"] == true {
		return false, incompatible
	}
	tags, ok := raw.([]any)
	if !ok {
		tags = []any{raw}
	}
	match := false
	for _, tag := range tags {
		switch tag {
		case plan.TProxyInboundTag, "tproxy-in6":
			match = true
		case "dns-in", "tproxy-others", "bt-in", "bt-lan", "bt-check", "bt-suspect":
			// These router-only paths have no listener in the Android plan.
		default:
			return false, incompatible
		}
	}
	if match {
		r["inbound"] = "tun-in"
	}
	return match, nil
}

func androidPlan(p *plan.Result, catalog, selection []appID) (*transportPlan, error) {
	ids, e := selectedUIDs(catalog, selection)
	if e != nil {
		return nil, e
	}
	var cfg object
	dec := json.NewDecoder(bytes.NewReader(p.Config))
	dec.UseNumber()
	if dec.Decode(&cfg) != nil {
		return nil, incompatible
	}
	route, ok := cfg["route"].(object)
	if !ok {
		return nil, incompatible
	}
	rules, ok := route["rules"].([]any)
	if !ok {
		return nil, incompatible
	}
	kept := make([]object, 0, len(rules))
	sniff, dns := false, false
	for _, raw := range rules {
		r, ok := raw.(object)
		if !ok {
			return nil, incompatible
		}
		keep, err := tunRule(r)
		if err != nil {
			return nil, err
		}
		if !keep {
			continue
		}
		sniff = sniff || r["action"] == "sniff"
		dns = dns || r["action"] == "hijack-dns"
		kept = append(kept, r)
	}
	if !sniff || !dns {
		return nil, incompatible
	}
	route["rules"] = kept
	delete(route, "default_mark")
	if exp, ok := cfg["experimental"].(object); ok {
		delete(exp, "clash_api")
		delete(exp, "cache_file")
	}
	// The OpenWrt peer-learning service requires nftables and the
	// original forwarding chains. Keep the protocol rule after sniffing.
	services, ok := cfg["services"].([]any)
	if !ok {
		return nil, incompatible
	}
	for _, raw := range services {
		service, ok := raw.(object)
		if !ok || service["type"] != "podkop-bittorrent" {
			return nil, incompatible
		}
	}
	delete(cfg, "services")
	addresses := []string{"172.29.232.1/30"}
	if p.Dataplane.IPv6 {
		addresses = append(addresses, "fd31:2316:3::1/126")
	}
	cfg["inbounds"] = []object{{
		"type": "tun", "tag": "tun-in", "interface_name": "zm-podkapot", "address": addresses,
		"stack": "gvisor", "mtu": 1400, "auto_route": false, "auto_redirect": false,
	}}
	out := &transportPlan{IPv6: p.Dataplane.IPv6}
	for _, id := range ids {
		uid := strconv.Itoa(id)
		out.UIDRanges = append(out.UIDRanges, uid+"-"+uid)
	}
	out.Config, e = json.Marshal(cfg)
	if e != nil {
		return nil, e
	}
	if _, e = render.Check(out.Config, p.Links); e != nil {
		return nil, e
	}
	return out, nil
}
