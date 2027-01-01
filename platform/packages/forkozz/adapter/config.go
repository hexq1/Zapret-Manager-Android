package main

import (
	"encoding/json"
	"fmt"
)

func buildConfig(composition []byte, stack string) ([]byte, error) {
	switch stack {
	case "gvisor", "system", "mixed":
	default:
		return nil, fmt.Errorf("unsupported TUN stack")
	}

	var cfg map[string]any

	if err := json.Unmarshal(composition, &cfg); err != nil {
		return nil, err
	}

	if cfg == nil {
		return nil, fmt.Errorf("empty composition")
	}

	route, ok := cfg["route"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("missing route")
	}

	rules, _ := route["rules"].([]any)

	route["rules"] = append([]any{
		map[string]any{"action": "sniff"},
		map[string]any{
			"protocol": "dns",
			"action":   "hijack-dns",
		},
	}, rules...)

	route["auto_detect_interface"] = true
	route["default_domain_resolver"] = "primary"

	cfg["inbounds"] = []any{
		map[string]any{
			"type":           "tun",
			"tag":            "tun-in",
			"interface_name": "zm-forkozz",
			"address":        []string{"172.29.231.1/30", "fd31:2316:2::1/126"},
			"mtu":            1400,
			"auto_route":     false,
			"stack":          stack,
		},
	}

	if _, exists := cfg["dns"]; !exists {
		cfg["dns"] = map[string]any{
			"servers": []any{
				map[string]any{
					"type":   "udp",
					"tag":    "primary",
					"server": "1.1.1.1",
				},
			},
			"final": "primary",
		}
	}

	cfg["log"] = map[string]any{
		"level":     "error",
		"timestamp": true,
	}

	return json.MarshalIndent(cfg, "", "  ")
}
