package main

import (
	"strings"
	"testing"
	"time"
)

func TestInterceptScope(t *testing.T) {
	for _, uid := range []int{2000, 10500} {
		rules, guards := 0, 0
		for _, op := range routeOperations(RoutePolicy{UIDs: []int{uid}, Kill: true}) {
			a := strings.Join(op.Add, " ")
			if strings.Replace(a, " add ", " del ", 1) != strings.Join(op.Del, " ") {
				t.Fatal(a)
			}
			if strings.Contains(a, "unreachable default") {
				guards++
			}
			if op.Add[1] == "rule" {
				rules++
				if !strings.Contains(a, "uidrange "+uidRange(uid)) || uid == 2000 && (!strings.Contains(a, "to 192.0.2.77/32") || op.Add[0] != "-4") {
					t.Fatal(a)
				}
			}
		}
		if guards != rules || uid == 2000 && rules != 1 || uid != 2000 && rules != 2 {
			t.Fatal(rules, guards)
		}
	}
}
func TestFilterPlacement(t *testing.T) {
	base := "-P OUTPUT ACCEPT\n-A OUTPUT -j oem\n"
	zap := "-A OUTPUT -m comment --comment \"zm-owner:test\" -j ZM_PKG_Z1\n"
	if i, e := beforeZapret(base + zap); e != nil || i != 2 {
		t.Fatal(i, e)
	}
	if i, e := beforeZapret(base); e != nil || i != 0 {
		t.Fatal(i, e)
	}
	if _, e := beforeZapret(base + zap + "-A OUTPUT -j other"); e == nil {
		t.Fatal("skipped later rule")
	}
}
func TestProfileReferences(t *testing.T) {
	for _, id := range []string{"../tmp", "/tmp", "x/y", "", strings.Repeat("a", 16)} {
		if _, _, e := profileNode(id, "proxy", object{}); e == nil {
			t.Fatal(id)
		}
	}
}
func TestRefreshTimes(t *testing.T) {
	now := time.Unix(100000, 0)
	if expired(99999, "3h", now) || !expired(1, "3h", now) {
		t.Fatal("wrong refresh interval")
	}
}
func TestResolverDetour(t *testing.T) {
	s := section{Main: "main"}
	s.DNS.Type = "doh"
	s.DNS.Detour = true
	s.DNS.Servers = []string{"https://8.8.8.8/dns-query", "https://dns.google/dns-query"}
	args, e := dnsArgs(s)
	if e != nil || args[3] != "main-out" || args[8] != "" || args[13] != "bootstrap" {
		t.Fatal(e, args)
	}
	s.DNS.Servers = []string{"https://user@example.com/"}
	if _, e = dnsArgs(s); e == nil {
		t.Fatal("userinfo accepted")
	}
}
