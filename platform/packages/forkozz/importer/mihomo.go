package main

import (
	"errors"

	"go.yaml.in/yaml/v3"
)

// Keep proxy definitions, groups, provider URLs and user supplied headers.
// All local listeners and OS routing are owned by the Android service.
func mihomoPrepare(data []byte, port int) ([]byte, error) {
	if port < 1024 || port > 65535 {
		return nil, errors.New("invalid port")
	}
	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil || len(config) == 0 {
		return nil, errors.New("invalid Mihomo YAML")
	}
	if config["proxies"] == nil && config["proxy-providers"] == nil {
		return nil, errors.New("no proxies or proxy providers")
	}
	for _, key := range []string{
		"port", "socks-port", "redir-port", "tproxy-port", "external-controller",
		"external-controller-unix", "external-controller-pipe", "external-ui",
		"external-ui-url", "external-controller-cors", "secret", "authentication",
		"interface-name", "routing-mark", "listeners",
	} {
		delete(config, key)
	}
	config["mixed-port"] = port
	config["allow-lan"] = false
	config["bind-address"] = "127.0.0.1"
	config["log-level"] = "error"
	if config["mode"] == nil {
		config["mode"] = "rule"
	}
	if tun, ok := config["tun"].(map[string]any); ok {
		tun["enable"] = false
	} else if config["tun"] != nil {
		return nil, errors.New("invalid tun configuration")
	}
	if dns, ok := config["dns"].(map[string]any); ok {
		delete(dns, "listen")
	} else if config["dns"] != nil {
		return nil, errors.New("invalid DNS configuration")
	}
	encoded, err := yaml.Marshal(config)
	if err != nil || len(encoded) > 2*maxInput {
		return nil, errors.New("Mihomo configuration too large")
	}
	return encoded, nil
}
