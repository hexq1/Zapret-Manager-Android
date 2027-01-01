package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"
)

type document struct {
	BeforeWarp                              []byte `json:",omitempty"`
	Config, HEV, Groups, Warp, Original     []byte
	Exclude, Hidden, FilterBase, FilterLine string
}
type message map[string]any
type mihomoConfig struct {
	Port       int    `yaml:"mixed-port"`
	LAN        bool   `yaml:"allow-lan"`
	Controller string `yaml:"external-controller"`
	Providers  map[string]struct {
		URL    string
		Filter string `yaml:"exclude-filter"`
	} `yaml:"proxy-providers"`
	Groups []struct{ Name string } `yaml:"proxy-groups"`
	Rules  []string
}

var invalid = errors.New("invalid input")

func (doc *document) view() (message, error) {
	var cfg mihomoConfig
	var hev struct {
		Socks struct {
			Address string
			Port    int
		} `yaml:"socks5"`
	}
	if yaml.Unmarshal(doc.Config, &cfg) != nil || yaml.Unmarshal(doc.HEV, &hev) != nil || cfg.LAN || cfg.Controller != "" || cfg.Port != 7890 || hev.Socks.Port != cfg.Port || hev.Socks.Address != "127.0.0.1" {
		return nil, invalid
	}
	if _, err := compile(doc.Groups); err != nil {
		return nil, invalid
	}
	active := len(doc.BeforeWarp) > 0
	primary := cfg
	if active {
		if !validWarp(doc.Config) || !bytes.Equal(doc.Config, doc.Warp) || yaml.Unmarshal(doc.BeforeWarp, &primary) != nil || primary.Port != cfg.Port || primary.LAN || primary.Controller != "" {
			return nil, invalid
		}
	}
	names := []string{}
	for _, g := range cfg.Groups {
		names = append(names, g.Name)
	}
	provider := primary.Providers["Подписка"]
	if (doc.Original != nil) != (provider.URL != "") {
		return nil, invalid
	}
	return message{"using_warp": active, "subscription": provider.URL != "", "groups": names, "rules": cfg.Rules, "port": cfg.Port,
		"exclude": doc.Exclude, "hidden": doc.Hidden, "filter": provider.Filter, "magitrickle": string(doc.Groups), "warp": len(doc.Warp) > 0}, nil
}

func edit(home, method string, args []string) (any, error) {
	if !filepath.IsAbs(home) || home == "/" {
		return nil, invalid
	}
	script, err := filepath.Abs("resources/generate.sh")
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp(home, ".txn-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	generate := func(action, input string) (string, error) {
		c := exec.CommandContext(ctx, "sh", script, action)
		c.Dir = work
		c.Env = []string{"PATH=/system/bin:/usr/bin:/bin", "TMPDIR=" + work}
		c.Stdin = strings.NewReader(input + "\n")
		out, e := c.Output()
		return string(out), e
	}
	load := func(name string) []byte { b, _ := os.ReadFile(filepath.Join(work, name)); return b }
	state := filepath.Join(home, "mixomo.json")
	data, err := os.ReadFile(state)
	var doc document
	if os.IsNotExist(err) {
		if _, err = generate("new", ""); err != nil {
			return nil, err
		}
		doc = document{Config: load("config.yaml"), HEV: load("main.yml"), Groups: []byte("groups: []\n")}
	} else if err != nil || json.Unmarshal(data, &doc) != nil {
		return nil, invalid
	}
	if _, e := doc.view(); e != nil {
		return nil, e
	}
	if method == "preview" && len(args) == 1 {
		q := query{Domain: strings.TrimSpace(args[0])}
		if ip, e := netip.ParseAddr(q.Domain); e == nil {
			q = query{IP: ip.String()}
		}
		if len(q.Domain) > 253 || q.Domain == "" && q.IP == "" {
			return nil, invalid
		}
		sets, e := compile(doc.Groups)
		if e != nil {
			return nil, e
		}
		return lookup(sets, q), nil
	}
	if len(doc.BeforeWarp) > 0 {
		switch method {
		case "subscription", "filter", "clear", "warp", "warp_use":
			return nil, invalid
		}
	}
	if method == "filter" && len(args) == 2 && doc.Original != nil {
		if len(args[0]) > 2048 || len(args[1]) > 16384 || strings.ContainsAny(args[0], "\r\n\x00") || strings.ContainsAny(args[1], "\r\x00") {
			return nil, invalid
		}
		doc.Exclude, doc.Hidden = args[0], args[1]
	}
	for name, body := range map[string][]byte{"config.yaml": doc.Config, "magitrickle.yaml": doc.Groups,
		"exclude": []byte(doc.Exclude), "hidden": []byte(doc.Hidden), ".zm_filter_user": []byte(doc.FilterBase), ".zm_filter_line": []byte(doc.FilterLine)} {
		if err = os.WriteFile(filepath.Join(work, name), body, 0600); err != nil {
			return nil, err
		}
	}
	mode := ""
	warning := false
	switch method {
	case "config":
	case "subscription":
		if len(args) != 1 || len(args[0]) > 4096 || strings.ContainsAny(args[0], "\t\r\n\x00") {
			return nil, invalid
		}
		u, e := url.Parse(args[0])
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return nil, invalid
		}
		if doc.Original == nil {
			doc.Original = doc.Config
		}
		response, e := generate("subscription", args[0])
		var saved struct {
			OK   bool
			Mode string
		}
		if e != nil || json.Unmarshal([]byte(response), &saved) != nil || !saved.OK {
			return nil, invalid
		}
		doc.Config = load("config.yaml")
		var cfg mihomoConfig
		if yaml.Unmarshal(doc.Config, &cfg) != nil || cfg.Providers["Подписка"].URL != args[0] {
			return nil, invalid
		}
		mode = saved.Mode
		doc.FilterLine = string(load(".zm_filter_line"))
	case "clear":
		if doc.Original == nil {
			return nil, invalid
		}
		doc.Config, doc.Original = doc.Original, nil
		doc.Exclude, doc.Hidden, doc.FilterBase, doc.FilterLine = "", "", "", ""
		mode = "restored"
	case "filter":
		if len(args) != 2 || doc.Original == nil {
			return nil, invalid
		}
		if _, err = generate("filter", ""); err != nil {
			return nil, err
		}
		doc.Config = load("config.yaml")
		doc.FilterBase = string(load(".zm_filter_user"))
		doc.FilterLine = string(load(".zm_filter_line"))
	case "rules":
		if len(args) != 1 || len(args[0]) > 65536 {
			return nil, invalid
		}
		raw := strings.TrimRight(strings.ReplaceAll(args[0], "\r\n", "\n"), "\n") + "\n"
		var groups struct {
			Groups []struct {
				ID, Name, Color, Interface string
				Enable                     bool
				Priority                   int
				Rules                      []struct {
					ID, Name, Type, Rule string
					Enable               bool
				}
			}
		}
		decoder := yaml.NewDecoder(strings.NewReader(raw))
		decoder.KnownFields(true)
		if decoder.Decode(&groups) != nil || decoder.Decode(new(any)) != io.EOF || groups.Groups == nil || len(groups.Groups) > 128 {
			return nil, invalid
		}
		// The upstream toggle edits block lists starting at column one.
		if len(groups.Groups) == 0 {
			raw = "groups: []\n"
		} else if !strings.HasPrefix(raw, "groups:\n- id: ") || strings.Count(raw, "\n- id: ") != len(groups.Groups) {
			return nil, invalid
		}
		// Normalize the hex IDs just as MagiTrickle does. Keep the two
		// identifiers used by the upstream IPv4 switch for its own block.
		ids := map[string]bool{}
		for _, g := range groups.Groups {
			g.ID = strings.ToLower(g.ID)
			if g.ID == "" || ids[g.ID] || strings.TrimSpace(g.Name) == "" {
				return nil, invalid
			}
			ids[g.ID] = true
			for _, r := range g.Rules {
				r.ID = strings.ToLower(r.ID)
				if r.ID == "" || ids[r.ID] || strings.TrimSpace(r.Rule) == "" {
					return nil, invalid
				}
				ids[r.ID] = true
				switch r.Type {
				case "domain", "namespace":
				case "subnet", "subnet6":
					prefix, e := netip.ParsePrefix(r.Rule)
					if e != nil || prefix.Addr().Is6() != (r.Type == "subnet6") {
						return nil, invalid
					}
				default:
					return nil, invalid
				}
			}
		}
		if ids["2a11c0de"] || ids["2a11c0d1"] {
			// The upstream shell removes the entire group by ID. Only
			// allow the block it generates, byte-for-byte, before editing.
			path := filepath.Join(work, "magitrickle.yaml")
			if os.WriteFile(path, []byte(raw), 0600) != nil {
				return nil, invalid
			}
			if _, err = generate("all_on", ""); err != nil || string(load("magitrickle.yaml")) != raw {
				return nil, invalid
			}
		}
		doc.Groups = []byte(raw)
	case "all_on", "all_off":
		if _, err = generate(method, ""); err != nil {
			return nil, err
		}
		doc.Groups = load("magitrickle.yaml")
	case "warp":
		if len(args) != 1 || len(args[0]) > 65536 {
			return nil, invalid
		}
		note, e := generate("warp", args[0])
		if e != nil {
			return nil, e
		}
		warning = note != ""
		doc.Warp = load("warp.yaml")
		if !validWarp(doc.Warp) {
			return nil, invalid
		}
	case "warp_use":
		if len(args) != 0 || !validWarp(doc.Warp) {
			return nil, invalid
		}
		doc.BeforeWarp, doc.Config = doc.Config, doc.Warp
	case "warp_restore":
		if len(args) != 0 || len(doc.BeforeWarp) == 0 {
			return nil, invalid
		}
		doc.Config, doc.BeforeWarp = doc.BeforeWarp, nil
	default:
		return nil, invalid
	}
	res, err := doc.view()
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(filepath.Join(work, "magitrickle.yaml"), doc.Groups, 0600); err != nil {
		return nil, err
	}
	flag, err := generate("all_status", "")
	if err != nil {
		return nil, err
	}
	res["mt_all"] = strings.TrimSpace(flag) == "on"
	if (method == "all_on" || method == "all_off") && res["mt_all"] != (method == "all_on") {
		return nil, invalid
	}
	res["ok"] = true
	res["mode"] = mode
	res["skipped"] = warning
	if method != "config" {
		raw, e := json.Marshal(doc)
		if e != nil {
			return nil, e
		}
		pending := filepath.Join(work, "pending")
		if e = os.WriteFile(pending, raw, 0600); e != nil {
			return nil, e
		}
		if e = os.Rename(pending, state); e != nil {
			return nil, e
		}
	}
	return res, nil
}

func control() {
	syscall.Umask(0077)
	switch os.Args[1] {
	case "status":
		os.Exit(3)
	case "stop":
		return
	case "start":
		fmt.Fprintln(os.Stderr, "Доступен только редактор Mixomo")
		os.Exit(1)
	}
	var in struct{ Args []string }
	if len(os.Args) != 3 || os.Args[1] != "rpc" || json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&in) != nil {
		os.Exit(2)
	}
	r, e := edit(os.Getenv("ZM_DATA"), os.Args[2], in.Args)
	if e != nil {
		r = message{"error": "Проверьте параметры Mixomo. Изменения не сохранены."}
	}
	json.NewEncoder(os.Stdout).Encode(r)
}
