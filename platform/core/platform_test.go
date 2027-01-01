package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

const control = `#!/bin/sh
case "$1" in
 status) test -f "$ZM_DATA/on" || exit 3 ;;
 start) test "$ZM_MODE" != broken || exit 8; touch "$ZM_DATA/on" ;;
 stop) rm -f "$ZM_DATA/on" ;;
 rpc) echo "$ZM_ID:$2" ;;
esac
`

func testZIP(p Manifest, key ed25519.PrivateKey, path string, body string) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	raw := encode(p)
	for name, data := range map[string][]byte{"manifest.json": raw, "manifest.sig": ed25519.Sign(key, raw), path: []byte(body)} {
		f, e := w.Create(name)
		check(e)
		_, e = f.Write(data)
		check(e)
	}
	check(w.Close())
	return b.Bytes()
}
func TestPlatform(t *testing.T) {
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	pub, key, _ := ed25519.GenerateKey(nil)
	p := Manifest{Schema: 1, API: 1, MinManager: 1, MinSDK: 30, Revision: 1, ID: "base", Name: "base", Version: "1", ABI: "any", License: "MIT", Publisher: hex.EncodeToString(pub), Files: Fields{"bin/control": digest([]byte(control))}, Pages: []Page{{Title: "One", Actions: Fields{"ping": "Ping"}}}, RPC: []string{"ping"}, Settings: Fields{"note": ""}, Modes: map[string][]string{"safe": {"dns"}, "broken": {"dns"}}, DefaultMode: "safe"}
	call := func(q Request, b []byte, want string) any {
		var result any
		e := attempt(func() { result = m.transaction(q, bytes.NewReader(b)) })
		if want != "" && (e == nil || !strings.Contains(e.Error(), want)) || want == "" && e != nil {
			t.Fatalf("%s %s expected %s got %v", q.Op, q.ID, want, e)
		}
		return result
	}
	install := func(p Manifest, b []byte, want string) {
		h := digest(b)
		call(Request{Op: "install", Archives: []Archive{{len(b), p.ID, h, p.Revision}}, Approve: Fields{h: p.Publisher}}, b, want)
	}
	op := func(verb, id, want string) { call(Request{Op: verb, ID: id}, nil, want) }
	snapshot := func() { op("snapshot", "", "") }
	snapshot()
	if len(m.Active) > 0 {
		t.Fatal("empty")
	}
	b := testZIP(p, key, "bin/control", control)
	call(Request{Op: "inspect", Archives: []Archive{{Size: len(b)}}}, b, "")
	call(Request{Op: "install", Archives: []Archive{{Size: len(b)}}}, b, "untrusted")
	install(p, b[:len(b)-16], "zip")
	install(p, testZIP(p, key, "../escape", control), "unsafe")
	install(p, testZIP(p, key, "bin/control", "bad"), "SHA-256")
	bad := p
	bad.API = 2
	install(bad, testZIP(bad, key, "bin/control", control), "incompatible")
	labeled := p
	labeled.ModeLabels = Fields{"safe": "Приложения Telegram"}
	call(Request{Op: "inspect", Archives: []Archive{{Size: len(testZIP(labeled, key, "bin/control", control))}}}, testZIP(labeled, key, "bin/control", control), "")
	labeled.ModeLabels = Fields{"missing": "Unknown"}
	install(labeled, testZIP(labeled, key, "bin/control", control), "invalid mode label")
	_, foreign, _ := ed25519.GenerateKey(nil)
	install(p, testZIP(p, foreign, "bin/control", control), "signature")
	child := p
	child.ID = "child"
	child.Modes = nil
	child.DefaultMode = ""
	child.Dependencies = map[string]int{"base": 1}
	cb := testZIP(child, key, "bin/control", control)
	install(child, cb, "requires")
	install(p, b, "")
	install(p, b, "")
	install(child, cb, "")
	op("remove", "base", "requires")
	op("start", "child", "")
	op("stop", "base", "requires")
	op("stop", "child", "")
	op("restart", "base", "")
	if call(Request{Op: "rpc", ID: "base", Method: "ping"}, nil, "") != "base:ping" {
		t.Fatal("rpc")
	}
	call(Request{Op: "rpc", ID: "base", Method: "stop"}, nil, "denied")
	q := p
	q.ID = "other"
	q.DefaultMode = "broken"
	install(q, testZIP(q, key, "bin/control", control), "")
	op("start", "other", "Конфликт запуска")
	op("switch", "other", "exit status")
	snapshot()
	if m.status("base") != "running" {
		t.Fatal("restore")
	}
	call(Request{Op: "configure", ID: "other", Mode: "safe"}, nil, "")
	op("switch", "other", "")
	op("stop", "other", "")
	call(Request{Op: "configure", ID: "base", Mode: "safe", Values: Fields{"note": "saved"}}, nil, "")
	p.Version = "2"
	p.Revision = 2
	p.Pages[0].Title = "Two"
	install(p, testZIP(p, key, "bin/control", control), "")
	if m.Active["base"].Meta.Pages[0].Title != "Two" {
		t.Fatal("UI")
	}
	op("rollback", "base", "")
	if m.Active["base"].Meta.Version != "1" || m.Settings["base"].Values["note"] != "saved" {
		t.Fatal("rollback")
	}
	// Simulate process death before registry publication and during a switch.
	mkdir(m.Root + "/objects/.staging")
	write(m.Root+"/state.json.new", []byte("{"), 0600)
	m.Pending = map[string]bool{"base": true}
	m.save()
	snapshot()
	if m.status("base") != "running" {
		t.Fatal("pending")
	}
	if _, err := os.Stat(m.Root + "/objects/.staging"); !os.IsNotExist(err) {
		t.Fatal("staging")
	}
	op("stop", "base", "")
	call(Request{Op: "automation", ID: "base", Auto: true, Hour: -1}, nil, "")
	op("boot", "", "")
	if m.status("base") != "running" {
		t.Fatal("auto")
	}
	op("stop", "base", "")
	op("remove", "child", "")
	op("remove", "other", "")
	op("remove", "base", "")
	snapshot()
	if len(m.Active) > 0 || m.Settings["base"].Values["note"] != "saved" {
		t.Fatal(fmt.Sprint(m.State))
	}
}

func TestResources(t *testing.T) {
	m := Manager{State: State{Active: map[string]Release{}, Config: Config{Settings: map[string]*Preferences{}}}}
	for _, id := range []string{"zapret", "zapret2", "first", "second"} {
		m.Settings[id] = &Preferences{}
	}
	if m.conflict("zapret", "zapret2") == "" {
		t.Fatal("exclusive engine")
	}
	for _, pair := range [][2]string{{"dns", "dns"}, {"tun", "tun"}, {"tcp:443", "tcp:443"}, {"udp:53", "udp:53"}, {"firewall", "firewall:chain"}, {"routes:100", "routes"}, {"nfqueue:2", "nfqueue"}} {
		for i, id := range []string{"first", "second"} {
			validResource(pair[i])
			m.Active[id] = Release{Meta: Manifest{Resources: []string{pair[i]}}}
		}
		if m.conflict("first", "second") == "" {
			t.Fatal(pair)
		}
	}
	if attempt(func() { validResource("tcp:65536") }) == nil {
		t.Fatal("invalid port")
	}
}
func TestLockAndRecovery(t *testing.T) {
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	m.load()
	lock, e := os.Create(m.Root + "/lock")
	check(e)
	check(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	m.phase("x", "updating")
	if m.transaction(Request{Op: "activity"}, nil).(Fields)["state"] != "updating" {
		t.Fatal("transient state")
	}
	done := make(chan bool, 1)
	go func() { other := Manager{Root: m.Root}; other.transaction(Request{Op: "snapshot"}, nil); done <- true }()
	select {
	case <-done:
		t.Fatal("ran while locked")
	case <-time.After(30 * time.Millisecond):
	}
	lock.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("lock not released")
	}
	if m.transaction(Request{Op: "activity"}, nil).(Fields)["state"] != "idle" {
		t.Fatal("still busy")
	}
}
