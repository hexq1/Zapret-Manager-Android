package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// Compiled against a temporary copy of platform/core. Never execute an ARM
// payload on the host. A separate disposable identity signs the host fixtures.
func TestZapretPackage(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	real := Manager{Root: t.TempDir(), ABI: "arm64-v8a", SDK: 37}
	host := Manager{Root: t.TempDir(), ABI: "arm64-v8a", SDK: 37}
	var fixtures [][]byte
	var firstPage string
	install := func(m *Manager, b []byte, publisher string) {
		h := digest(b)
		q := Request{Op: "install", Archives: []Archive{{ID: "zapret", Size: len(b), SHA256: h}}, Approve: Fields{h: publisher}}
		m.transaction(q, bytes.NewReader(b))
	}
	for i, file := range []string{"zapret-1.0.2-dev-arm64.zip", "zapret-1.0.3-test-arm64.zip"} {
		dir := os.Getenv("ARTIFACTS")
		raw := read(dir + "/" + file)
		keyID := strings.TrimSpace(string(read(dir + "/PUBLISHER")))
		real.transaction(Request{Op: "inspect", Archives: []Archive{{Size: len(raw)}}}, bytes.NewReader(raw))
		m := Manager{Root: t.TempDir(), ABI: "arm64-v8a", SDK: 37}
		install(&m, raw, keyID)
		page := m.transaction(Request{Op: "page", ID: "zapret", Hash: digest(raw)}, nil).(string)
		if i == 0 {
			firstPage = page
		} else if page == firstPage {
			t.Fatal("no UI update")
		}
		p := m.Active["zapret"].Meta
		p.Publisher = hex.EncodeToString(pub)
		var zipData bytes.Buffer
		w := zip.NewWriter(&zipData)
		add := func(path string, data []byte) { f, e := w.Create(path); check(e); _, e = f.Write(data); check(e) }
		for path := range p.Files {
			body := read(m.Root + "/objects/" + digest(raw) + "/" + path)
			if path == "bin/control" {
				body = read(os.Getenv("HOST_ADAPTER"))
				p.Files[path] = digest(body)
			}
			add(path, body)
		}
		add("manifest.json", encode(p))
		add("manifest.sig", ed25519.Sign(key, encode(p)))
		check(w.Close())
		fixtures = append(fixtures, zipData.Bytes())
	}
	call := func(op, method string, args ...string) any {
		return host.transaction(Request{Op: op, ID: "zapret", Method: method, Args: args, Hash: host.Active["zapret"].Hash}, nil)
	}
	rpc := func(method string, args ...string) map[string]any {
		var r map[string]any
		decode([]byte(call("rpc", method, args...).(string)), &r)
		if r["error"] != nil {
			t.Fatal(method, r)
		}
		return r
	}
	publisher := hex.EncodeToString(pub)
	install(&host, fixtures[0], publisher)
	if call("page", "") != firstPage {
		t.Fatal("page mismatch")
	}
	rpc("select", "main", "v2")
	rpc("select", "youtube", "Yv08")
	rpc("select", "discord_id", "Dv1")
	rpc("option", "gv:2")
	rpc("save_list", "user", "example.org")
	rpc("save_ports", "manual", "443", "8080-8088")
	verify := func() {
		if rpc("status")["strategy"] != "v2 Yv08 gVideo2 Dv1" || rpc("list", "user")["content"] != "example.org\n" || rpc("ports")["udp"] != "8080-8088" {
			t.Fatal("settings not restored")
		}
	}
	verify()
	install(&host, fixtures[1], publisher)
	if call("page", "") == firstPage {
		t.Fatal("stale page")
	}
	verify()
	call("rollback", "")
	if call("page", "") != firstPage {
		t.Fatal("rollback")
	}
	verify()
	call("remove", "")
	if len(host.Active) != 0 || len(host.Desired) != 0 {
		t.Fatal("not empty")
	}
	install(&host, fixtures[0], publisher)
	verify()
	call("remove", "")
}
