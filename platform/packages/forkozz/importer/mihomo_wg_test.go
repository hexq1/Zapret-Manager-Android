package main

import (
	"strings"
	"testing"
)

func TestMihomoWG(t *testing.T) {
	prepared, err := mihomoWG([]byte(sampleWG))
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"type: wireguard", "server: engage.cloudflareclient.com", "ip: 10.0.0.2", "ipv6: 2606:4700:110:8b71::2", "mtu: 1280", "allowed-ips:"} {
		if !strings.Contains(string(prepared), expected) {
			t.Fatalf("missing %s", expected)
		}
	}
	if _, err := mihomoPrepare(prepared, 17531); err != nil {
		t.Fatal(err)
	}
}

func TestMihomoWGRejectsUnsupportedListenPort(t *testing.T) {
	raw := strings.Replace(sampleWG, "MTU = 1280", "MTU = 1280\nListenPort = 12345", 1)
	if _, err := mihomoWG([]byte(raw)); err == nil {
		t.Fatal("lossy ListenPort conversion accepted")
	}
}
