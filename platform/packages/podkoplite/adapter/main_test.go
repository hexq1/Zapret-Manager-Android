package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/podkop-net/podkop-experimental/src/backend/render"
)

const feed = "socks5://127.0.0.1:31001#First\nsocks5://127.0.0.1:31002#Second\n"

func TestRender(t *testing.T) {
	dir := t.TempDir()
	body := "config settings 'settings'\nconfig section 'main'\n option connection_type 'proxy'\n option proxy_config_type 'url'\n option proxy_string 'socks5://127.0.0.1:31001#First'\n"
	if e := os.WriteFile(dir+"/podkop", []byte(body), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := render.Run(render.Request{Root: dir, UCIPath: dir + "/podkop", OutputPath: "/preview.json"})
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(r.ConfigPath)
	if e != nil || !json.Valid(raw) || !bytes.Contains(raw, []byte("31001")) || r.ConfigPath != dir+"/preview.json" {
		t.Fatal(e, "invalid preview")
	}
}
func TestHandlers(t *testing.T) {
	path := t.TempDir()
	open := func() *session {
		s, e := openSession(path)
		if e != nil {
			t.Fatal(e)
		}
		s.root = os.Getenv("PL_RELEASE")
		if s.root == "" {
			t.Fatal("PL_RELEASE missing")
		}
		t.Cleanup(func() { os.RemoveAll(s.dir) })
		return s
	}
	b, e := open().handler("pl_services", nil)
	var cat struct{ Lists []struct{ Name string } }
	if e != nil || json.Unmarshal(b, &cat) != nil || len(cat.Lists) != 25 {
		t.Fatal(e, string(b))
	}
	ctx := context.Background()
	for _, mode := range []string{"fastest", "manual", "failover", "balance"} {
		t.Run(mode, func(t *testing.T) {
			s := open()
			input := object{"url": "https://example.invalid/list", "mode": mode, "pin": "Second", "nodes": "First\nSecond", "svc": "1", "services": "youtube discord", "st": "1", "dns": "quad9", "quic": "1", "bt": "bypass", "v6": "bypass"}
			arg, _ := json.Marshal(input)
			if _, e := s.save(ctx, string(arg), []byte(feed)); e != nil {
				t.Fatal(e)
			}
			s = open()
			b, e := s.handler("pl_get", nil)
			var got struct {
				Mode            string
				Nodes, Services []string
				Settings        struct {
					DNS  string
					Quic bool
				}
			}
			if e != nil || json.Unmarshal(b, &got) != nil || got.Mode != mode || len(got.Nodes) != 2 || len(got.Services) != 2 || got.Settings.DNS != "quad9" || !got.Settings.Quic {
				t.Fatal(e, string(b))
			}
			if (mode == "manual") != (s.saved.Pin == "Second") {
				t.Fatal("pin mismatch")
			}
			rows, e := s.rpc(ctx, "pl_srv", nil)
			encoded, _ := json.Marshal(rows)
			if e != nil || bytes.Contains(encoded, []byte("socks5://")) || !bytes.Contains(encoded, []byte("Second")) {
				t.Fatal("wrong server list")
			}
			servers, _ := parseFeed(ctx, s.saved.Feed)
			plan, e := s.compile(servers)
			if e != nil {
				t.Fatal(e)
			}
			for _, v := range []string{"31001", "31002", "youtube", "9.9.9.9"} {
				if !strings.Contains(string(plan.Config), v) {
					t.Error("missing", v)
				}
			}
			if mode == "balance" && !strings.Contains(string(plan.Config), "balance") {
				t.Error("balance missing")
			}
			if mode == "failover" && !strings.Contains(string(plan.Config), "fallback") {
				t.Error("fallback missing")
			}
		})
	}
	b, e = os.ReadFile(path + "/state.json")
	if e != nil {
		t.Fatal(e)
	}
	s := open()
	if _, e = s.save(ctx, `{"url":"https://example.invalid/changed","mode":"manual"}`, []byte("bad")); e == nil {
		t.Fatal("bad update accepted")
	}
	next, _ := os.ReadFile(path + "/state.json")
	if !bytes.Equal(b, next) {
		t.Fatal("state changed after invalid feed")
	}
}

func TestFirstSubscription(t *testing.T) {
	s, e := openSession(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(s.dir)
	s.root = os.Getenv("PL_RELEASE")
	_, e = s.save(t.Context(), `{"url":"https://example.invalid/list","mode":"fastest","preset":"podkop","svc":"1","enabled":"1","services":"","nodes":"","st":"1","quic":"0","bt":"off","v6":"bypass","interval":"auto"}`, []byte(feed))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.rpc(t.Context(), "pl_srv", nil); e != nil {
		t.Fatal(e)
	}
}
