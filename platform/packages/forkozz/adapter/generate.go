package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type matchList struct{ Domains, Subnets []string }
type section struct {
	G                      struct{ Kill bool }
	Sec, Mode, Main, Iface string
	SubInterval            string `json:"sub_interval"`
	Sections               []struct {
		Name    string
		Enabled bool
	}
	Bypass                        matchList
	Domains, Subnets, Lists, Subs []string
	Refs                          struct{ S, R, N []string }
	Own                           bool   `json:"own_on"`
	Quic                          bool   `json:"quic_off"`
	Interval                      string `json:"list_interval"`
	ListProxy                     bool   `json:"lists_via"`
	DNS                           struct {
		Type, Bootstrap, Pool string
		Servers               []string
		Detour                bool
	}
	X struct {
		UserAgent string `json:"sub_ua"`
		Priority  bool   `json:"sub_priority"`
		Ping      bool   `json:"ping_auto"`
		Interval  string `json:"ut_iv"`
		URL       string `json:"ut_url"`
		Tolerance string `json:"ut_tol"`
		Fallback  bool   `json:"direct_fallback"`
		UOT       bool   `json:"uot"`
	}
}

func readSection(dir, sec string) (section, error) {
	var s section
	b, e := upstream(dir, nil, "get", sec)
	if e == nil {
		e = json.Unmarshal(b, &s)
	}
	return s, e
}

func dnsArgs(s section) ([]string, error) {
	d := s.DNS
	if d.Pool == "" && len(d.Servers) > 1 {
		d.Pool = "fallback"
	}
	detour := ""
	if d.Detour {
		detour = s.Main + "-out"
	}
	args := []string{"dns", d.Bootstrap, d.Pool, detour}
	if len(d.Servers) == 0 {
		return nil, errors.New("Выберите DNS-сервер")
	}
	for _, addr := range d.Servers {
		port := map[string]string{"udp": "53", "dot": "853", "doh": "443"}[d.Type]
		if !strings.Contains(addr, "://") {
			addr = d.Type + "://" + addr
		}
		u, e := url.Parse(addr)
		if e != nil || u.Hostname() == "" || u.User != nil || port == "" {
			return nil, errors.New("Неверный DNS-сервер")
		}
		if u.Port() != "" {
			port = u.Port()
		}
		resolver := "bootstrap"
		if net.ParseIP(u.Hostname()) != nil {
			resolver = ""
		}
		args = append(args, d.Type, u.Hostname(), port, u.RequestURI(), resolver)
	}
	return args, nil
}

func appendMatches(rules []object, target string, domains, subnets []string, quic bool) []object {
	for _, pair := range []struct {
		k      string
		values []string
	}{{"domain_suffix", domains}, {"ip_cidr", subnets}} {
		if len(pair.values) == 0 {
			continue
		}
		if quic {
			rules = append(rules, object{pair.k: pair.values, "network": "udp", "port": 443, "action": "reject"})
		}
		rules = append(rules, object{pair.k: pair.values, "outbound": target})
	}
	return rules
}

func slowLink(dir, link string) (object, error) {
	tmp, e := os.MkdirTemp(dir, ".link-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(tmp)
	if e = writePrivateBytes(tmp+"/link", []byte(link)); e != nil {
		return nil, e
	}
	if exec.Command("./bin/zm-import", "-input", tmp+"/link", "-index", "1", "-output", tmp+"/converted").Run() != nil {
		return nil, errors.New("Формат ссылки не поддерживается")
	}
	b, e := os.ReadFile(tmp + "/converted")
	var cfg struct{ Outbounds []object }
	if e != nil || json.Unmarshal(b, &cfg) != nil || len(cfg.Outbounds) == 0 {
		return nil, errors.New("Не удалось импортировать сервер")
	}
	return cfg.Outbounds[0], nil
}

func addNodes(dir string, s section, links []string) ([]object, error) {
	if len(links) == 0 || len(links) > 1000 {
		return nil, errors.New("В секции должно быть от 1 до 1000 серверов")
	}
	opt := object{"base": 1, "quic": true, "utls": true, "extended": true, "udp_over_tcp": ""}
	if s.X.UOT {
		opt["udp_over_tcp"] = "1"
	}
	raw, _ := json.Marshal(opt)
	cmd := exec.Command("./bin/jq", "-Rnc", "--argjson", "opt", string(raw), "-f", "resources/linkfast.jq")
	cmd.Stdin = strings.NewReader(strings.Join(links, "\n") + "\n")
	b, e := cmd.Output()
	if e != nil {
		return nil, errors.New("Ошибка конвертации ссылок NetShift")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	var nodes []object
	var tags []string
	for i, l := range links {
		var item struct {
			S  string
			Ob object
		}
		if dec.Decode(&item) != nil {
			return nil, errors.New("Некорректный результат linkfast")
		}
		if strings.HasPrefix(l, "profile://") {
			if s.Mode != "links" {
				return nil, errors.New("Локальные профили нельзя добавлять из подписки")
			}
			id, _, _ := strings.Cut(strings.TrimPrefix(l, "profile://"), "#")
			var endpoint bool
			item.Ob, endpoint, e = profileNode(id, "proxy", object{})
			if e != nil || endpoint || item.Ob["type"] == "masque" {
				return nil, fmt.Errorf("Выберите профиль прокси для сервера %d", i+1)
			}
		} else if item.S != "ok" || item.Ob == nil {
			item.Ob, e = slowLink(dir, l)
			if e != nil {
				return nil, fmt.Errorf("Сервер %d: %w", i+1, e)
			}
		}
		tag := fmt.Sprintf("%s-%d-out", s.Sec, i+1)
		item.Ob["tag"] = tag
		tags = append(tags, tag)
		nodes = append(nodes, item.Ob)
	}
	raw, _ = json.Marshal(tags)
	groups, e := native(dir, "generator", raw, "group", s.Sec, s.X.URL, s.X.Interval, s.X.Tolerance)
	if e != nil {
		return nil, e
	}
	var g struct{ Outbounds []object }
	if e = json.Unmarshal(groups, &g); e != nil {
		return nil, e
	}
	return append(nodes, g.Outbounds...), nil
}

// Keep the upstream selector, URL-test and fallback machinery. Only the TUN
// and per-UID policy replace OpenWrt's tproxy and fw4 interception.
func compileUCI(dir string, refresh bool) ([]byte, error) {
	return compileWithFeeds(dir, cachedFeeds(refresh))
}
func compileWithFeeds(dir string, feeds *feeds) ([]byte, error) {
	main, e := readSection(dir, "")
	if e != nil {
		return nil, e
	}
	args, e := dnsArgs(main)
	if e != nil {
		return nil, e
	}
	dns, e := native(dir, "generator", nil, args...)
	if e != nil {
		return nil, e
	}
	var cfg object
	if e = json.Unmarshal(dns, &cfg); e != nil {
		return nil, e
	}
	rules := appendMatches(nil, "direct-out", main.Bypass.Domains, main.Bypass.Subnets, false)
	nodes := []object{{"type": "direct", "tag": "direct-out"}}
	var sets, endpoints []object
	experimental := object{}
	priority := map[string][]object{}
	for _, entry := range main.Sections {
		if !entry.Enabled {
			continue
		}
		s := main
		if entry.Name != main.Sec {
			s, e = readSection(dir, entry.Name)
			if e != nil {
				return nil, e
			}
		}
		var info struct{ Links, URLs []string }
		b, e := upstream(dir, nil, "android", s.Sec)
		if e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &info); e != nil {
			return nil, e
		}
		if main.G.Kill && s.X.Fallback {
			return nil, errors.New("Отключите выход напрямую при отказе сервера перед включением Kill Switch")
		}
		if s.Mode == "sub" {
			info.Links, priority[s.Sec], e = feeds.subscriptionLinks(dir, s)
			if e != nil {
				return nil, e
			}
		}
		if s.Mode == "iface" {
			node, endpoint, err := profileNode(s.Iface, s.Sec+"-out", experimental)
			if err != nil {
				return nil, err
			}
			if endpoint {
				endpoints = append(endpoints, node)
			} else {
				nodes = append(nodes, node)
			}
		} else {
			group, e := addNodes(dir, s, info.Links)
			if e != nil {
				return nil, e
			}
			nodes = append(nodes, group...)
		}
		target := s.Sec + "-out"
		if s.Mode != "iface" && s.X.Fallback {
			target = s.Sec + "-zm-fallback-out"
		}
		if s.Own {
			rules = appendMatches(rules, target, s.Domains, s.Subnets, main.Quic)
		}
		urls := append(info.URLs, s.Refs.S...)
		urls = append(urls, s.Refs.R...)
		urls = append(urls, s.Refs.N...)
		for _, u := range urls {
			if !strings.HasPrefix(u, "https://") {
				return nil, errors.New("Наборы правил требуют HTTPS")
			}
			tag := "rules-" + strconv.Itoa(len(sets))
			format := "binary"
			if strings.HasSuffix(u, ".json") {
				format = "source"
			}
			set := object{"type": "remote", "url": u, "tag": tag, "format": format, "update_interval": main.Interval}
			if main.ListProxy {
				set["download_detour"] = main.Main + "-out"
			}
			sets = append(sets, set)
			if main.Quic {
				rules = append(rules, object{"rule_set": tag, "network": "udp", "port": 443, "action": "reject"})
			}
			rules = append(rules, object{"rule_set": tag, "outbound": target})
		}
		if s.Own {
			for _, u := range s.Lists {
				list, e := feeds.plainList(u, main.Interval)
				if e != nil {
					return nil, e
				}
				rules = appendMatches(rules, target, list.Domains, list.Subnets, main.Quic)
			}
		}
	}
	if len(nodes)+len(endpoints) == 1 || len(rules) == 0 {
		return nil, errors.New("Настройте подключение и сервисы")
	}
	cfg["route"] = object{"rules": rules, "rule_set": sets, "final": "direct-out"}
	cfg["outbounds"] = nodes
	cfg["_zm_priority_feeds"] = priority
	secret := make([]byte, 32)
	if _, e = rand.Read(secret); e != nil {
		return nil, e
	}
	experimental["clash_api"] = object{"external_controller": "127.0.0.1:23163", "secret": hex.EncodeToString(secret)}
	cfg["experimental"] = experimental
	if len(endpoints) > 0 {
		cfg["endpoints"] = endpoints
	}
	raw, e := json.Marshal(cfg)
	if e != nil {
		return nil, e
	}
	raw, e = upstream(dir, raw, "fallback_config")
	if e != nil {
		return nil, e
	}
	raw, e = buildConfig(raw, "gvisor")
	if e != nil {
		return nil, e
	}
	f, e := os.CreateTemp(dir, ".check-*")
	if e != nil {
		return nil, e
	}
	f.Close()
	defer os.Remove(f.Name())
	if e = os.WriteFile(f.Name(), raw, 0600); e != nil {
		return nil, e
	}
	if exec.Command(engine(), "check", "-c", f.Name()).Run() != nil {
		return nil, errors.New("Sing-box отклонил конфигурацию секций")
	}
	if e = feeds.commit(); e != nil {
		return nil, e
	}
	return raw, nil
}

func generateActive() error {
	if err := initUCI(); err != nil {
		return err
	}
	cfg, err := compileUCI(data, false)
	if err != nil {
		return err
	}
	return writePrivateBytes(filepath.Join(data, "config.json"), cfg)
}
