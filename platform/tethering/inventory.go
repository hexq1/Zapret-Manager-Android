// Package tethering is the platform's shared read-only client inventory.
// Adapters must use this implementation rather than discovering peers independently.
package tethering

import (
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// Read-only interface discovery and private client selection. No UID rules,
// DNS redirects, offload controls or policy routes are installed here.
type ClientKey struct{ Interface, MAC, IP string }
type Client struct {
	Interface, MAC string
	Addresses      []string
}
type Inventory struct {
	Interfaces    map[string]string
	Clients       []Client
	Selected      []ClientKey
	Resolved      []ClientKey
	Hardware, BPF string
	Warning       string
}

var downstream = regexp.MustCompile(`^([a-zA-Z0-9_.-]{1,15})\s+-\s+(TetheredState|LocalHotspotState|AvailableState|UnavailableState)\s+-\s+lastError\s*=\s*([0-9]+)$`)
var tetherName = regexp.MustCompile(`^(swlan|wlan|ap_br_|ap|softap|br_ap|rndis|usb|ncm|bt-pan|bnep)[0-9]*$`)

func Kind(name string) string {
	m := tetherName.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	switch m[1] {
	case "rndis", "usb", "ncm":
		return "USB"
	case "bt-pan", "bnep":
		return "Bluetooth"
	default:
		return "Wi-Fi"
	}
}

func Address(raw string) string {
	ip, err := netip.ParseAddr(raw)
	if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.Is4In6() {
		return ""
	}
	return ip.String()
}
func MAC(raw string) string {
	mac, err := net.ParseMAC(raw)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return ""
	}
	return mac.String()
}

func Parse(dump, neighbors string) Inventory {
	inv := Inventory{Interfaces: map[string]string{}, Clients: []Client{}, Hardware: "unknown", BPF: "unknown"}
	inState, found := false, false
	for line := range strings.SplitSeq(dump, "\n") {
		text := strings.TrimSpace(line)
		// Historical records must never authorize a disconnected client.
		if text == "Log:" || text == "Tethering log:" {
			break
		}
		switch text {
		case "Tether state:", "Tethering state:":
			inState, found = true, true
			continue
		case "Offload HALs started":
			inv.Hardware = "on"
		case "Offload HALs not started":
			inv.Hardware = "off"
		case "mIsBpfEnabled: true", "mIsBpfEnabled=true", "BPF offload: enabled":
			inv.BPF = "on"
		case "mIsBpfEnabled: false", "mIsBpfEnabled=false", "BPF offload: disabled":
			inv.BPF = "off"
		}
		if !inState || text == "" {
			continue
		}
		m := downstream.FindStringSubmatch(text)
		if m == nil {
			inState = false
			continue
		}
		if m[2] == "TetheredState" && m[3] == "0" {
			if kind := Kind(m[1]); kind != "" {
				inv.Interfaces[m[1]] = kind
			} else {
				inv.Warning = "У части интерфейсов не удалось определить тип раздачи"
			}
		}
	}
	if !found {
		inv.Warning = "Не удалось распознать состояние раздачи Android"
	}
	// A stale neighbor can help explain an address but must not authorize it.
	// Only current, resolved associations can be explicitly selected.
	owners := map[string]string{}
	for line := range strings.SplitSeq(neighbors, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 || fields[1] != "dev" || fields[3] != "lladdr" || inv.Interfaces[fields[2]] == "" {
			continue
		}
		switch fields[len(fields)-1] {
		case "REACHABLE", "DELAY", "PROBE", "PERMANENT":
		default:
			continue
		}
		ip, mac := Address(fields[0]), MAC(fields[4])
		if ip == "" || mac == "" {
			continue
		}
		key := fields[2] + " " + ip
		if old, ok := owners[key]; ok && old != mac {
			owners[key] = ""
			continue
		}
		owners[key] = mac
	}
	byClient := map[string][]string{}
	for key, mac := range owners {
		if mac == "" {
			continue
		}
		iface, ip, _ := strings.Cut(key, " ")
		k := iface + " " + mac
		byClient[k] = append(byClient[k], ip)
	}
	keys := make([]string, 0, len(byClient))
	for k := range byClient {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		iface, mac, _ := strings.Cut(k, " ")
		slices.Sort(byClient[k])
		inv.Clients = append(inv.Clients, Client{iface, mac, byClient[k]})
	}
	return inv
}

func (inv Inventory) Contains(key ClientKey) bool {
	for _, c := range inv.Clients {
		if c.Interface == key.Interface && c.MAC == key.MAC && (key.IP == "" || slices.Contains(c.Addresses, key.IP)) {
			return true
		}
	}
	return false
}

// Only ephemeral, exact interface/MAC/IP tuples may be passed to a future
// forwarding policy. Never broaden a missing single address to the whole MAC.
func (inv Inventory) ResolveSelection() []ClientKey {
	out := []ClientKey{}
	for _, c := range inv.Clients {
		for _, s := range inv.Selected {
			if c.Interface != s.Interface || c.MAC != s.MAC {
				continue
			}
			for _, ip := range c.Addresses {
				if s.IP == "" || s.IP == ip {
					out = append(out, ClientKey{c.Interface, c.MAC, ip})
				}
			}
			break
		}
	}
	return out
}
