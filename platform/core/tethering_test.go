package main

import (
	"os"
	"slices"
	"testing"
)

const tetherFixture = `Tether state:
 wlan0 - AvailableState - lastError = 0
 swlan0 - TetheredState - lastError = 0
 rndis0 - TetheredState - lastError = 0
 bt-pan - TetheredState - lastError = 0
 ap1 - LocalHotspotState - lastError = 0
 usb1 - TetheredState - lastError = 2
Upstream wanted: true
Offload HALs started
mIsBpfEnabled: true
Log:
 ap2 - TetheredState - lastError = 0`

const neighborsFixture = `192.0.2.2 dev swlan0 lladdr 02:00:00:00:00:02 REACHABLE
2001:db8::2 dev swlan0 lladdr 02:00:00:00:00:02 REACHABLE
fe80::2 dev swlan0 lladdr 02:00:00:00:00:02 REACHABLE
192.0.2.6 dev swlan0 lladdr 02:00:00:00:00:06 STALE
192.0.2.7 dev swlan0 lladdr 01:00:00:00:00:07 REACHABLE
192.0.2.3 dev rndis0 lladdr 02:00:00:00:00:03 DELAY
192.0.2.4 dev bt-pan lladdr 02:00:00:00:00:04 PROBE
192.0.2.5 dev wlan0 lladdr 02:00:00:00:00:05 REACHABLE
192.0.2.8 dev ap2 lladdr 02:00:00:00:00:08 REACHABLE
192.0.2.9 dev rndis0 FAILED`

func TestTetherInventory(t *testing.T) {
	i := parseTethering(tetherFixture, neighborsFixture)
	if len(i.Interfaces) != 3 || i.Interfaces["bt-pan"] != "Bluetooth" || i.Interfaces["swlan0"] != "Wi-Fi" || i.Interfaces["rndis0"] != "USB" || len(i.Clients) != 3 || i.BPF != "on" || i.Hardware != "on" {
		t.Fatal(i)
	}
	if !slices.Equal(i.Clients[2].Addresses, []string{"192.0.2.2", "2001:db8::2"}) {
		t.Fatal(i.Clients)
	}
	bad := parseTethering("unrecognised", neighborsFixture)
	if bad.Warning == "" || len(bad.Clients) != 0 || bad.BPF != "unknown" {
		t.Fatal(bad)
	}
	dup := parseTethering(tetherFixture, neighborsFixture+"\n192.0.2.2 dev swlan0 lladdr 02:00:00:00:00:09 REACHABLE")
	if len(dup.Clients) != 3 || !slices.Equal(dup.Clients[2].Addresses, []string{"2001:db8::2"}) {
		t.Fatal(dup)
	}
}

func TestTetherSelection(t *testing.T) {
	m := Manager{Root: t.TempDir()}
	query := Request{Method: "select", Values: Fields{"Interface": "swlan0", "MAC": "02:00:00:00:00:02"}}
	now := parseTethering(tetherFixture, neighborsFixture)
	call := func() tetherInventory { return m.tetherRequest(query, func() tetherInventory { return now }) }
	selected := call().Selected
	if len(selected) != 1 || !now.contains(selected[0]) {
		t.Fatal(selected)
	}
	query.Values["IP"] = "2001:db8::2"
	selected = call().Selected
	if len(selected) != 1 || selected[0].IP != "2001:db8::2" {
		t.Fatal(selected)
	}
	now = parseTethering(tetherFixture, "2001:db8::2 dev swlan0 lladdr 02:00:00:00:00:08 REACHABLE")
	if now.contains(selected[0]) {
		t.Fatal("address reassigned")
	}
	if attempt(func() { call() }) == nil {
		t.Fatal("stale client accepted")
	}
	query.Method = "inventory"
	if !slices.Equal(call().Selected, selected) {
		t.Fatal("failed selection mutated state")
	}
	now = parseTethering("Tether state:", "")
	query.Method = "remove"
	if len(call().Selected) != 0 {
		t.Fatal("offline removal failed")
	}
	if _, err := os.Stat(m.Root + "/state.json"); !os.IsNotExist(err) {
		t.Fatal("service state touched")
	}
}

func TestTetherResolveSelection(t *testing.T) {
	dump := tetherFixture + "\nTether state:\n wlan0 - TetheredState - lastError = 0\nOffload HALs not started\nmIsBpfEnabled: false"
	inv := parseTethering(dump, neighborsFixture)
	if inv.Hardware != "on" || inv.BPF != "on" || inv.Interfaces["wlan0"] != "" {
		t.Fatal("historical state accepted")
	}
	m := Manager{Root: t.TempDir()}
	request := func(method string, values Fields) tetherInventory {
		return m.tetherRequest(Request{Method: method, Values: values}, func() tetherInventory { return inv })
	}
	for _, c := range inv.Clients {
		request("select", Fields{"Interface": c.Interface, "MAC": c.MAC})
	}
	persisted := request("inventory", nil)
	if len(persisted.Resolved) != 4 || len(persisted.Selected) != 3 {
		t.Fatal(persisted)
	}
	for _, a := range persisted.Resolved {
		if a.IP == "" || !inv.contains(a) {
			t.Fatal(a)
		}
	}
	key := Fields{"Interface": "swlan0", "MAC": "02:00:00:00:00:02", "IP": "2001:db8::2"}
	if len(request("select", key).Resolved) != 3 {
		t.Fatal("address narrowing failed")
	}
	inv = parseTethering(tetherFixture, neighborsFixture+"\n2001:db8::2 dev swlan0 lladdr 02:00:00:00:00:08 REACHABLE")
	current := request("inventory", nil)
	if len(current.Resolved) != 2 || len(current.Selected) != 3 {
		t.Fatal("broadened selection")
	}
	inv = parseTethering("Tethering state:\nOffload HALs not started\nBPF offload: disabled", "")
	offline := request("inventory", nil)
	if len(offline.Resolved) != 0 || len(offline.Selected) != 3 || offline.BPF != "off" || offline.Hardware != "off" {
		t.Fatal(offline)
	}
}
