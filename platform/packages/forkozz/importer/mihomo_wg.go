package main

import (
	"errors"
	"net/netip"
	"strings"

	"go.yaml.in/yaml/v3"
)

func mihomoWG(data []byte) ([]byte, error) {
	parsed, err := wgParse(data)
	if err != nil {
		return nil, err
	}
	endpoint := parsed["endpoints"].([]any)[0].(map[string]any)
	if endpoint["listen_port"] != nil {
		return nil, errors.New("Mihomo proxy cannot preserve ListenPort")
	}
	proxy := map[string]any{
		"name": "WARP", "type": "wireguard", "private-key": endpoint["private_key"], "udp": true,
	}
	var ipv4, ipv6 string
	for _, value := range endpoint["address"].([]string) {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, err
		}
		if prefix.Addr().Is4() {
			if ipv4 != "" {
				return nil, errors.New("Mihomo supports one local IPv4 address")
			}
			ipv4 = prefix.Addr().String()
		} else {
			if ipv6 != "" {
				return nil, errors.New("Mihomo supports one local IPv6 address")
			}
			ipv6 = prefix.Addr().String()
		}
	}
	if ipv4 != "" {
		proxy["ip"] = ipv4
	}
	if ipv6 != "" {
		proxy["ipv6"] = ipv6
	}
	if endpoint["mtu"] != nil {
		proxy["mtu"] = endpoint["mtu"]
	}
	if endpoint["amnezia"] != nil {
		proxy["amnezia-wg-option"] = endpoint["amnezia"]
	}
	peers := make([]map[string]any, 0)
	keepalive := -1
	for _, item := range endpoint["peers"].([]any) {
		peer := item.(map[string]any)
		converted := map[string]any{
			"server": peer["address"], "port": peer["port"],
			"public-key": peer["public_key"], "allowed-ips": peer["allowed_ips"],
		}
		if peer["pre_shared_key"] != nil {
			converted["pre-shared-key"] = peer["pre_shared_key"]
		}
		value := 0
		if peer["persistent_keepalive_interval"] != nil {
			value = peer["persistent_keepalive_interval"].(int)
		}
		if keepalive >= 0 && value != keepalive {
			return nil, errors.New("Mihomo cannot preserve per-peer keepalive")
		}
		keepalive = value
		peers = append(peers, converted)
	}
	proxy["peers"] = peers
	if keepalive > 0 {
		proxy["persistent-keepalive"] = keepalive
	}
	config := map[string]any{
		"mode": "rule", "proxies": []any{proxy},
		"proxy-groups": []any{map[string]any{"name": "GLOBAL", "type": "select", "proxies": []string{"WARP", "DIRECT"}}},
		"rules": []string{"MATCH,GLOBAL"},
	}
	encoded, err := yaml.Marshal(config)
	if err != nil || len(encoded) > 2*maxInput || strings.Contains(string(encoded), "<nil>") {
		return nil, errors.New("invalid Mihomo WireGuard configuration")
	}
	return encoded, nil
}
