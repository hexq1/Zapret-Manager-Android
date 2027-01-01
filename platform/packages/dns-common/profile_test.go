package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const profileTemplate = `listen_addresses = []
netprobe_timeout = 0
ipv4_servers = true
ipv6_servers = true
dnscrypt_servers = true
doh_servers = true
odoh_servers = true
require_dnssec = false
require_nolog = false
require_nofilter = false
[sources.public]
urls = []
cache_file = 'catalog/public-resolvers.md'
`

func TestResolverProfile(t *testing.T) {
	records := []resolverRecord{{Name: "dns", Proto: "DNSCrypt"}, {Name: "https", Proto: "DoH"}, {Name: "oblivious", Proto: "oDoH target"}, {Name: "relay", Proto: "oDoH relay"}}
	p := resolverProfile{Servers: []string{"oblivious"}, Relays: []string{"relay"}, Protocol: "oDoH target", Strategy: "p2", NoLog: true}
	raw, e := profileTOML(p, records, profileTemplate, "/signed/resources")
	if e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{`server_names = ["oblivious"]`, `via = ["relay"]`, "dnscrypt_servers = false", "odoh_servers = true", "require_nolog = true", "cache_file = '/signed/resources/catalog/"} {
		if !strings.Contains(string(raw), want) {
			t.Fatal("missing", want)
		}
	}
	back, ok := profileMetadata(raw)
	if !ok || back.Servers[0] != "oblivious" {
		t.Fatal("metadata lost")
	}
	p.Relays = nil
	if _, e = profileTOML(p, records, profileTemplate, "/signed/resources"); e == nil {
		t.Fatal("ODoH without relay")
	}
	p.Servers = []string{"missing"}
	if _, e = profileTOML(p, records, profileTemplate, "/signed/resources"); e == nil {
		t.Fatal("unknown server")
	}
	p.Servers = nil
	p.Protocol = "all"
	raw, e = profileTOML(p, records, profileTemplate, "/signed/resources")
	if e != nil || !strings.Contains(string(raw), `server_names = ["dns","https"]`) || !strings.Contains(string(raw), "odoh_servers = false") {
		t.Fatal("native automatic selection", e)
	}
	if _, e = decodeProfile([]byte(`{"protocol":"all","unexpected":true}`)); e == nil {
		t.Fatal("unknown fields accepted")
	}
}
func TestResolverProfileTransaction(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "config.toml")
	old := []byte("old private stamp fixture\n")
	if e := os.WriteFile(conf, old, 0600); e != nil {
		t.Fatal(e)
	}
	fail := func(string) error { return errors.New("native config rejected") }
	if e := saveResolverConfig(dir, []byte("bad"), fail); e == nil {
		t.Fatal("accepted invalid config")
	}
	got, _ := os.ReadFile(conf)
	if string(got) != string(old) {
		t.Fatal("modified on native validation failure")
	}
	validate := func(path string) error {
		b, e := os.ReadFile(path)
		if e != nil || string(b) != "new profile" {
			t.Fatal("wrong native check input")
		}
		return nil
	}
	if e := saveResolverConfig(dir, []byte("new profile"), validate); e != nil {
		t.Fatal(e)
	}
	got, _ = os.ReadFile(conf + ".previous")
	if string(got) != string(old) {
		t.Fatal("old config lost")
	}
	got, _ = os.ReadFile(conf)
	if string(got) != "new profile" {
		t.Fatal("new config absent")
	}
	if e := os.Remove(conf + ".previous"); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(conf, conf+".previous"); e != nil {
		t.Fatal(e)
	}
	if e := saveResolverConfig(dir, []byte("new profile"), validate); e == nil {
		t.Fatal("followed symlink backup")
	}
}

func TestResolverProfileRecovery(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "config.toml")
	if e := os.WriteFile(conf, []byte("approved"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"config.next", "previous.next"} {
		if e := os.WriteFile(filepath.Join(dir, name), []byte("uncommitted"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	rejected := func(string) error { return errors.New("native rejection") }
	if e := saveResolverConfig(dir, []byte("bad"), rejected); e == nil {
		t.Fatal("accepted invalid recovered write")
	}
	if b, _ := os.ReadFile(conf); string(b) != "approved" {
		t.Fatal("promoted stale data")
	}
	if e := saveResolverConfig(dir, []byte("new"), func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(conf + ".previous"); string(b) != "approved" {
		t.Fatal("backup lost")
	}
	lock, e := os.OpenFile(filepath.Join(dir, ".profile.lock"), os.O_RDWR, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		t.Fatal(e)
	}
	if e = saveResolverConfig(dir, []byte("racing"), func(string) error { return nil }); e == nil {
		t.Fatal("concurrent write allowed")
	}
	if b, _ := os.ReadFile(conf); string(b) != "new" {
		t.Fatal("modified while locked")
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(conf, filepath.Join(dir, "config.next")); e != nil {
		t.Fatal(e)
	}
	if e = saveResolverConfig(dir, []byte("symlink"), func(string) error { return nil }); e == nil {
		t.Fatal("followed temporary symlink")
	}
}
