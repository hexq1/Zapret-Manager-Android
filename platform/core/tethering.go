package main

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"syscall"
	"time"
	"zm/tethering"
)

type clientKey = tethering.ClientKey
type tetherClient = tethering.Client
type tetherInventory = tethering.Inventory

func tetherKind(s string) string                            { return tethering.Kind(s) }
func clientAddress(s string) string                         { return tethering.Address(s) }
func clientMAC(s string) string                             { return tethering.MAC(s) }
func parseTethering(dump, neighbors string) tetherInventory { return tethering.Parse(dump, neighbors) }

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
		inv.Resolved = inv.ResolveSelection()
		return inv
	}
	key := clientKey{q.Values["Interface"], q.Values["MAC"], q.Values["IP"]}
	require(tetherKind(key.Interface) != "" && key.MAC != "" && clientMAC(key.MAC) == key.MAC && (key.IP == "" || clientAddress(key.IP) == key.IP), "Проверьте адрес и интерфейс клиента")
	switch q.Method {
	case "select":
		require(inv.Contains(key), "Клиент или адрес изменился. Обновите список")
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
	inv.Resolved = inv.ResolveSelection()
	atomic(path, encode(inv.Selected))
	return inv
}
