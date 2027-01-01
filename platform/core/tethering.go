package main

import (
	"context"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Read-only interface discovery and private client selection. No UID rules,
// DNS redirects, offload controls or policy routes are installed here.
type clientKey struct{ Interface, MAC, IP string }
type tetherClient struct {
	Interface, MAC string
	Addresses      []string
}
type tetherInventory struct {
	Interfaces    Fields
	Clients       []tetherClient
	Selected      []clientKey
	Resolved      []clientKey
	Hardware, BPF string
	Warning       string
}

var downstream = regexp.MustCompile(`^([a-zA-Z0-9_.-]{1,15})\s+-\s+(TetheredState|LocalHotspotState|AvailableState|UnavailableState)\s+-\s+lastError\s*=\s*([0-9]+)$`)
var tetherName = regexp.MustCompile(`^(swlan|wlan|ap_br_|ap|softap|br_ap|rndis|usb|ncm|bt-pan|bnep)[0-9]*$`)

func tetherKind(name string) string {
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

func clientAddress(raw string) string {
	ip, err := netip.ParseAddr(raw)
	if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.Is4In6() {
		return ""
	}
	return ip.String()
}
func clientMAC(raw string) string {
	mac, err := net.ParseMAC(raw)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return ""
	}
	return mac.String()
}

func parseTethering(dump, neighbors string) tetherInventory {
	inv := tetherInventory{Interfaces: Fields{}, Clients: []tetherClient{}, Hardware: "unknown", BPF: "unknown"}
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
			if kind := tetherKind(m[1]); kind != "" {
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
		ip, mac := clientAddress(fields[0]), clientMAC(fields[4])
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
	for _, k := range sorted(byClient) {
		iface, mac, _ := strings.Cut(k, " ")
		slices.Sort(byClient[k])
		inv.Clients = append(inv.Clients, tetherClient{iface, mac, byClient[k]})
	}
	return inv
}

func readTethering() tetherInventory {
	require(runtime.GOOS == "android", "Обнаружение доступно только на Android")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	collect := func(path string, args ...string) (string, bool) {
		cmd := exec.CommandContext(ctx, path, args...)
		out := &output{limit: 1 << 20}
		cmd.Stdout = out
		if cmd.Run() != nil || out.overflow {
			return "", false
		}
		return out.buf.String(), true
	}
	dump, ok := collect("/system/bin/dumpsys", "tethering")
	if !ok {
		return parseTethering("", "")
	}
	neighbors, ok := collect("/system/bin/ip", "neigh", "show")
	inv := parseTethering(dump, neighbors)
	if !ok {
		inv.Warning = "Таблица соседей недоступна"
	}
	return inv
}

func (inv tetherInventory) contains(key clientKey) bool {
	for _, c := range inv.Clients {
		if c.Interface == key.Interface && c.MAC == key.MAC && (key.IP == "" || slices.Contains(c.Addresses, key.IP)) {
			return true
		}
	}
	return false
}

// Only ephemeral, exact interface/MAC/IP tuples may be passed to a future
// forwarding policy. Never broaden a missing single address to the whole MAC.
func (inv tetherInventory) resolveSelection() []clientKey {
	out := []clientKey{}
	for _, c := range inv.Clients {
		for _, s := range inv.Selected {
			if c.Interface != s.Interface || c.MAC != s.MAC {
				continue
			}
			for _, ip := range c.Addresses {
				if s.IP == "" || s.IP == ip {
					out = append(out, clientKey{c.Interface, c.MAC, ip})
				}
			}
			break
		}
	}
	return out
}

func (m *Manager) tetherRequest(q Request, discover func() tetherInventory) tetherInventory {
	// Discovery can take several seconds. Never wait for it under the service lock.
	inv := discover()
	lock, e := os.OpenFile(m.Root+"/tether-clients.lock", os.O_CREATE|os.O_RDWR, 0600)
	check(e)
	defer lock.Close()
	check(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	path := m.Root + "/tether-clients.json"
	raw, e := os.ReadFile(path)
	inv.Selected = []clientKey{}
	if !os.IsNotExist(e) {
		check(e)
		decode(raw, &inv.Selected)
	}
	if q.Method == "inventory" {
		inv.Resolved = inv.resolveSelection()
		return inv
	}
	key := clientKey{q.Values["Interface"], q.Values["MAC"], q.Values["IP"]}
	require(tetherKind(key.Interface) != "" && key.MAC != "" && clientMAC(key.MAC) == key.MAC && (key.IP == "" || clientAddress(key.IP) == key.IP), "Проверьте адрес и интерфейс клиента")
	switch q.Method {
	case "select":
		require(inv.contains(key), "Клиент или адрес изменился. Обновите список")
		// Only one policy per interface/MAC. An empty IP explicitly selects all
		// currently verified addresses of that client, never the entire interface.
		inv.Selected = slices.DeleteFunc(inv.Selected, func(old clientKey) bool { return old.Interface == key.Interface && old.MAC == key.MAC })
		require(len(inv.Selected) < 128, "Выбрано 128 клиентов")
		inv.Selected = append(inv.Selected, key)
	case "remove":
		inv.Selected = slices.DeleteFunc(inv.Selected, func(old clientKey) bool { return old == key })
	default:
		panic("Неизвестная операция раздачи")
	}
	inv.Resolved = inv.resolveSelection()
	atomic(path, encode(inv.Selected))
	return inv
}
