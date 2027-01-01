package tethering

import (
	"encoding/json"
	"testing"
)

func TestCurrentContract(t *testing.T) {
	inv := Inventory{Interfaces: map[string]string{"swlan0": "Wi-Fi"}, Clients: []Client{{"swlan0", "02:00:00:00:00:01", []string{"192.0.2.2"}}}, Selected: []ClientKey{{"swlan0", "02:00:00:00:00:01", "192.0.2.2"}}, Hardware: "off", BPF: "off"}
	inv.Resolved = inv.ResolveSelection()
	encode := func(i Inventory) []byte { b, _ := json.Marshal(map[string]any{"result": i}); return b }
	if _, e := decodeCurrent(encode(inv)); e != nil {
		t.Fatal(e)
	}
	inv.Resolved = []ClientKey{{"swlan0", "02:00:00:00:00:02", "192.0.2.2"}}
	if _, e := decodeCurrent(encode(inv)); e == nil {
		t.Fatal("forged resolution accepted")
	}
	if _, e := decodeCurrent([]byte(`{"error":"unavailable"}`)); e == nil {
		t.Fatal("RPC error accepted")
	}
}
