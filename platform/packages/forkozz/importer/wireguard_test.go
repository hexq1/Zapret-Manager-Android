package main

import "testing"

const sampleWG = `[Interface]
PrivateKey = QGg8AFRn6qKfTB7cT3FWH1WGx3np+OKzlNuQUrqIBmI=
Address = 10.0.0.2/32, 2606:4700:110:8b71::2/128
MTU = 1280
[Peer]
PublicKey = 3nk7jdnkcL95Fc/z+GCiH7jOovEKhFkLIGPT+U/uLEQ=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = engage.cloudflareclient.com:2408
`

func TestWireGuardImport(t *testing.T) {
	cfg, err := wgParse([]byte(sampleWG))
	if err != nil {
		t.Fatal(err)
	}
	endpoints := cfg["endpoints"].([]any)
	ep := endpoints[0].(map[string]any)
	if ep["type"] != "wireguard" || ep["mtu"] != 1280 {
		t.Fatalf("unexpected endpoint: %v", ep)
	}
}

func TestWireGuardRejectsLossyAndInvalid(t *testing.T) {
	for _, suffix := range []string{
		"DNS = 1.1.1.1\n",
		"PostUp = echo unsafe\n",
		"PublicKey = duplicate\n",
		"[Other]\nKey = value\n",
	} {
		if _, err := wgParse([]byte(sampleWG + suffix)); err == nil {
			t.Errorf("accepted unsupported suffix: %s", suffix)
		}
	}
}
