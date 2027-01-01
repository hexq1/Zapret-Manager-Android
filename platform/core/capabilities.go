package main

import (
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

type deviceFeature struct{ Title, State, Detail string }
type deviceCapabilities struct {
	SDK                       int
	ABI, RootManager, SELinux string
	Features                  map[string]deviceFeature
}

func packageABI(raw string) string {
	switch value := strings.TrimSpace(raw); value {
	case "arm64-v8a", "armeabi-v7a", "x86", "x86_64":
		return value
	}
	return "unsupported"
}
func kernelOptions() map[string]string {
	out := map[string]string{}
	f, e := os.Open("/proc/config.gz")
	if e != nil {
		return out
	}
	defer f.Close()
	z, e := gzip.NewReader(io.LimitReader(f, 2<<20))
	if e != nil {
		return out
	}
	defer z.Close()
	raw, e := io.ReadAll(io.LimitReader(z, 4<<20+1))
	if e != nil || len(raw) > 4<<20 {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && strings.HasPrefix(k, "CONFIG_") {
			out[k] = v
		}
		if strings.HasPrefix(line, "# CONFIG_") && strings.HasSuffix(line, " is not set") {
			out[strings.TrimSuffix(strings.TrimPrefix(line, "# "), " is not set")] = "n"
		}
	}
	return out
}
func listedTarget(raw, name string) bool {
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == name {
			return true
		}
	}
	return false
}
func kernelFeature(title, option string, registered bool) deviceFeature {
	if registered {
		return deviceFeature{title, "available", "Возможность зарегистрирована в работающем ядре"}
	}
	if option == "n" {
		return deviceFeature{title, "unavailable", "Отключено в конфигурации ядра"}
	}
	return deviceFeature{title, "unknown", "Нужна отдельная проверка; модули не загружались"}
}
func (m *Manager) capabilities() deviceCapabilities {
	r := deviceCapabilities{SDK: m.SDK, ABI: m.ABI, RootManager: "Не определён", SELinux: "Не определён", Features: map[string]deviceFeature{}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	query := func(binary string, args ...string) bool {
		c := exec.CommandContext(ctx, binary, args...)
		c.Stdout = io.Discard
		c.Stderr = io.Discard
		return c.Run() == nil
	}
	roots := []string{}
	for _, item := range [][2]string{{"APatch", "/data/adb/ap/bin/busybox"}, {"KernelSU", "/data/adb/ksu/bin/busybox"}, {"Magisk", "/data/adb/magisk/busybox"}} {
		if _, e := os.Stat(item[1]); e == nil {
			roots = append(roots, item[0])
		}
	}
	if len(roots) > 0 {
		r.RootManager = strings.Join(roots, ", ")
	}
	if b, e := os.ReadFile("/sys/fs/selinux/enforce"); e == nil {
		switch strings.TrimSpace(string(b)) {
		case "1":
			r.SELinux = "Enforcing"
		case "0":
			r.SELinux = "Permissive"
		}
	}
	rootState := "unavailable"
	if os.Geteuid() == 0 {
		rootState = "available"
	}
	r.Features["root"] = deviceFeature{"Root", rootState, "Права текущего backend-процесса"}
	config := kernelOptions()
	targets, _ := os.ReadFile("/proc/net/ip_tables_targets")
	targets6, _ := os.ReadFile("/proc/net/ip6_tables_targets")
	r.Features["nfqueue4"] = kernelFeature("NFQUEUE · IPv4", config["CONFIG_NETFILTER_XT_TARGET_NFQUEUE"], listedTarget(string(targets), "NFQUEUE"))
	r.Features["nfqueue6"] = kernelFeature("NFQUEUE · IPv6", config["CONFIG_NETFILTER_XT_TARGET_NFQUEUE"], listedTarget(string(targets6), "NFQUEUE"))
	r.Features["nftables"] = kernelFeature("nftables", config["CONFIG_NF_TABLES"], false)
	for _, family := range []struct{ id, title, binary string }{{"iptables-nat4", "NAT iptables · IPv4", "/system/bin/iptables"}, {"iptables-nat6", "NAT iptables · IPv6", "/system/bin/ip6tables"}} {
		state, detail := "unavailable", "Таблица NAT недоступна текущему backend"
		if query(family.binary, "-w", "1", "-t", "nat", "-S") {
			state, detail = "available", "Таблица прочитана; правила не изменялись"
		}
		if ctx.Err() != nil {
			state, detail = "unknown", "Истёк срок диагностики"
		}
		r.Features[family.id] = deviceFeature{family.title, state, detail}
	}
	tun := kernelFeature("TUN", config["CONFIG_TUN"], false)
	for _, path := range []string{"/dev/tun", "/dev/net/tun"} {
		if f, e := os.OpenFile(path, os.O_RDWR, 0); e == nil {
			f.Close()
			tun = deviceFeature{"TUN", "available", "Дескриптор доступен; интерфейс не создавался"}
			break
		}
	}
	r.Features["tun"] = tun
	inv := readTethering()
	for _, kind := range []struct{ id, title string }{{"wifi", "Wi-Fi"}, {"usb", "USB"}, {"bluetooth", "Bluetooth"}} {
		f := deviceFeature{"Раздача · " + kind.title, "unknown", "Нет активного интерфейса; отсутствие клиента не означает отсутствие поддержки"}
		for _, active := range inv.Interfaces {
			if active == kind.title {
				f.State = "available"
				f.Detail = "Android сообщает активный интерфейс раздачи"
			}
		}
		r.Features["tether-"+kind.id] = f
	}
	r.Features["tether-capture"] = deviceFeature{"Перехват раздачи", "unknown", "Аппаратное ускорение: " + inv.Hardware + "; BPF: " + inv.BPF + ". Реальная передача трафика требует отдельного теста"}
	return r
}
