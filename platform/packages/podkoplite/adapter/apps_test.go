package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestOwnerApps(t *testing.T) {
	raw := []byte("package:org.foo.z uid:19999\npackage:org.foo.a uid:10000\npackage:org.foo.shared uid:10003\npackage:org.other uid:110000\npackage:org.system uid:2000\npackage:org.zapret.platform uid:10001\npackage:org.sandbox uid:20000\n")
	all := append(slices.Clone(raw), []byte("package:org.system.shared uid:10003\npackage:org.system.solo uid:11000\n")...)
	apps, e := eligibleApps(all, raw)
	if e != nil || !slices.Equal(apps, []appID{{"org.foo.a", 10000}, {"org.foo.z", 19999}, {"org.system.solo", 11000}}) {
		t.Fatal(apps, e)
	}
	for _, bad := range [][]byte{nil, []byte("error"), raw[:25], append(slices.Clone(raw), raw...)} {
		if _, e := eligibleApps(bad, raw); e == nil {
			t.Fatal("bad inventory accepted")
		}
	}
	if _, e := eligibleApps(all, []byte("package:org.foo.a uid:10002")); e == nil {
		t.Fatal("inconsistent snapshots")
	}
}

func TestApplicationPlan(t *testing.T) {
	home := t.TempDir()
	open := func() *session {
		s, err := openSession(home)
		if err != nil {
			t.Fatal(err)
		}
		s.root = os.Getenv("PL_RELEASE")
		t.Cleanup(func() { os.RemoveAll(s.dir) })
		return s
	}
	s := open()
	ctx := t.Context()
	arg := `{"url":"https://example.invalid/list","mode":"failover","nodes":"First\nSecond","svc":"1","services":"youtube discord","st":"1","dns":"quad9","quic":"1","bt":"bypass","v6":"bypass"}`
	if _, e := s.save(ctx, arg, []byte(feed)); e != nil {
		t.Fatal(e)
	}
	nodes, e := parseFeed(ctx, s.saved.Feed)
	if e != nil {
		t.Fatal(e)
	}
	original, e := s.compile(nodes)
	if e != nil {
		t.Fatal(e)
	}
	before := bytes.Clone(original.Config)
	catalog := []appID{{"org.foo", 10001}, {"org.bar", 10000}}
	save := func(apps []appID) object {
		body, _ := json.Marshal(apps)
		return s.appRPC(ctx, "pl_apps_save", []string{string(body)}, catalog)
	}
	if save(catalog)["ok"] != true {
		t.Fatal("save")
	}
	s = open()
	if !slices.Equal(s.saved.Apps, catalog) || !bytes.Equal(s.saved.Feed, []byte(feed)) {
		t.Fatal("state not preserved")
	}
	saved, e := os.ReadFile(home + "/state.json")
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]appID{nil, {}, {catalog[0], catalog[0]}, {{"org.foo", 10000}}, {{"org.foo", 110001}}, {{"org.old", 10001}}, {{"org.shell", 2000}}, {{"org.zapret.platform", 10002}}} {
		if save(bad)["error"] == nil {
			t.Fatal("bad selection")
		}
		if plan, e := androidPlan(original, catalog, bad); e == nil || plan != nil {
			t.Fatal("unsafe plan")
		}
	}
	changed := []appID{{"org.reused", 10001}, catalog[1]}
	if s.appRPC(ctx, "pl_apps", nil, changed)["stale"] != true || s.appRPC(ctx, "pl_apps_check", nil, changed)["error"] == nil {
		t.Fatal("reused UID accepted")
	}
	p, e := androidPlan(original, catalog, s.saved.Apps)
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(p.UIDRanges, []string{"10000-10000", "10001-10001"}) || !bytes.Equal(original.Config, before) {
		t.Fatal("uid policy or upstream plan changed")
	}
	for _, key := range []string{"youtube-community", "discord-community", "PodKapot-out", "hijack-dns", "quic", "bittorrent", "fallback", "9.9.9.9", "gvisor", `"auto_route":false`, `"auto_redirect":false`} {
		if !bytes.Contains(p.Config, []byte(key)) {
			t.Errorf("missing %s", key)
		}
	}
	for _, key := range []string{"tproxy", "bt-check", "dns-in", "default_mark", "clash_api", "cache.db", "listen_port", "bt_learned", "fd31:"} {
		if bytes.Contains(p.Config, []byte(key)) {
			t.Errorf("leftover %s", key)
		}
	}
	check := s.appRPC(ctx, "pl_apps_check", nil, catalog)
	if len(check) != 3 || check["ipv6"] != false || check["applications"] != 2 || check["ok"] != true {
		t.Fatal("unexpected preview")
	}
	if next, e := os.ReadFile(home + "/state.json"); e != nil || !bytes.Equal(next, saved) {
		t.Fatal("failed requests altered state")
	}
	if s.appRPC(ctx, "pl_apps_clear", nil, nil)["ok"] != true || len(open().saved.Apps) != 0 {
		t.Fatal("failed clearing")
	}
	if s.appRPC(ctx, "pl_apps_check", nil, catalog)["error"] == nil {
		t.Fatal("empty selection")
	}
}

func TestAppIPv6(t *testing.T) {
	for _, mode := range []string{"block", "section", "off"} {
		t.Run(mode, func(t *testing.T) {
			s, e := openSession(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			s.root = os.Getenv("PL_RELEASE")
			arg := `{"url":"https://example.invalid/list","mode":"fastest","nodes":"First\nSecond","svc":"1","services":"discord","st":"1","dns":"quad9","bt":"` + mode + `","v6":"podkop"}`
			if _, e = s.save(t.Context(), arg, []byte(feed)); e != nil {
				t.Fatal(e)
			}
			apps := []appID{{"org.foo", 10001}}
			s.saved.Apps = apps
			result := s.appRPC(t.Context(), "pl_apps_check", nil, apps)
			if result["ipv6"] != true {
				t.Fatal(result)
			}
		})
	}
}
