package main

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestMihomoPreparePreservesProviderAuthAndClosesListeners(t *testing.T) {
	raw := []byte(`mixed-port: 7890
allow-lan: true
external-controller: 0.0.0.0:9090
tun:
  enable: true
dns:
  listen: 0.0.0.0:53
proxy-providers:
  paid:
    type: http
    url: https://example.test/paid
    header:
      Authorization:
        - Bearer user-token
proxy-groups:
  - name: GLOBAL
    type: select
    use: [paid]
rules:
  - MATCH,GLOBAL
`)
	prepared, err := mihomoPrepare(raw, 17531)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := yaml.Unmarshal(prepared, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["mixed-port"] != 17531 || cfg["bind-address"] != "127.0.0.1" || cfg["allow-lan"] != false {
		t.Fatalf("unsafe local listener: %v", cfg)
	}
	if cfg["external-controller"] != nil || cfg["tun"].(map[string]any)["enable"] != false || cfg["dns"].(map[string]any)["listen"] != nil {
		t.Fatalf("unexpected local service: %v", cfg)
	}
	if !strings.Contains(string(prepared), "Bearer user-token") || !strings.Contains(string(prepared), "https://example.test/paid") {
		t.Fatal("legitimate provider credentials were lost")
	}
}

func TestMihomoPrepareRejectsInvalid(t *testing.T) {
	for _, raw := range []string{"", "proxies: [", "proxies: []\nproxies: []", "mode: direct", "proxies: []\ntun: enabled"} {
		if _, err := mihomoPrepare([]byte(raw), 17531); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
