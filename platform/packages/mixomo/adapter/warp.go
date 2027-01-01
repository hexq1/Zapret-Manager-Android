package main

import (
	"encoding/base64"
	"net/netip"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Check the original converter's result, including values that the shell
// validates only by character class. Do not return endpoint or key material.
func validWarp(data []byte) bool {
	var w struct {
		mihomoConfig `yaml:",inline"`
		Proxies      []struct {
			Type, Name, Server, IP, IPv6 string
			Port                         uint16
			Private                      string   `yaml:"private-key"`
			Public                       string   `yaml:"public-key"`
			PSK                          string   `yaml:"pre-shared-key"`
			Allowed                      []string `yaml:"allowed-ips"`
		}
	}
	if yaml.Unmarshal(data, &w) != nil || w.Port != 7890 || w.LAN || w.Controller != "" || len(w.Proxies) != 1 || len(w.Groups) != 1 || w.Groups[0].Name != "GLOBAL" || len(w.Rules) != 1 || w.Rules[0] != "MATCH,GLOBAL" {
		return false
	}
	p := w.Proxies[0]
	if p.Name != "WARP" || p.Type != "wireguard" || p.Port == 0 || p.Server == "" || p.IP == "" && p.IPv6 == "" || len(p.Allowed) == 0 {
		return false
	}
	for _, k := range []string{p.Private, p.Public, p.PSK} {
		if k == "" {
			continue
		}
		decoded, e := base64.StdEncoding.Strict().DecodeString(k)
		if e != nil || len(decoded) != 32 {
			return false
		}
	}
	if p.Private == "" || p.Public == "" {
		return false
	}
	for _, prefix := range p.Allowed {
		if _, e := netip.ParsePrefix(prefix); e != nil {
			return false
		}
	}
	if p.IP != "" {
		if a, e := netip.ParseAddr(p.IP); e != nil || !a.Is4() {
			return false
		}
	}
	if p.IPv6 != "" {
		if a, e := netip.ParseAddr(p.IPv6); e != nil || !a.Is6() {
			return false
		}
	}
	if strings.Contains(p.Server, ":") || strings.Trim(p.Server, "0123456789.") == "" {
		if _, e := netip.ParseAddr(p.Server); e != nil {
			return false
		}
	}
	return true
}
