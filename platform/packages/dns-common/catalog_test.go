package main

import (
	"strings"
	"testing"
)

func TestCatalogPage(t *testing.T) {
	rows := []resolverRecord{}
	for i := 0; i < 90; i++ {
		rows = append(rows, resolverRecord{Name: "public", Proto: "DoH", Description: strings.Repeat("я", 900)})
	}
	rows = append(rows, resolverRecord{Name: "relay", Proto: "oDoH relay"})
	p := catalogPage(rows, "PUBLIC", "DoH", 1)
	entries := p["servers"].([]resolverRecord)
	if p["total"] != 90 || len(entries) != 40 || len([]rune(entries[0].Description)) != 513 {
		t.Fatal("wrong page")
	}
	if len(catalogPage(rows, "", "oDoH relay", 0)["servers"].([]resolverRecord)) != 1 {
		t.Fatal("protocol lost")
	}
	if len(catalogPage(rows, "missing", "", 0)["servers"].([]resolverRecord)) != 0 {
		t.Fatal("search ignored")
	}
}

func TestExcludedPresets(t *testing.T) {
	rows := []resolverRecord{{Name: "yandex", Proto: "DoH"}, {Name: "YANDEX-safe-ipv6", Proto: "DoH"},
		{Name: "family", Proto: "DoH", Description: "Safe search in Google and Yandex."}, {Name: "quad9", Proto: "DNSCrypt"}}
	page := catalogPage(rows, "", "", 0)
	allowed := page["servers"].([]resolverRecord)
	if page["total"] != 2 || len(allowed) != 2 || strings.Contains(strings.ToLower(allowed[0].Description), "yandex") {
		t.Fatal("excluded preset or mention leaked")
	}
	if rows[2].Description != "Safe search in Google and Yandex." {
		t.Fatal("source records modified")
	}
	p := resolverProfile{Protocol: "all", Strategy: "p2"}
	raw, err := profileTOML(p, rows, profileTemplate, "/signed/resources")
	if err != nil || strings.Contains(strings.ToLower(string(raw)), "yandex") || !strings.Contains(string(raw), `server_names = ["family","quad9"]`) {
		t.Fatal("automatic selection escaped filtered pool", err)
	}
	p.Servers = []string{"yandex"}
	if _, err := profileTOML(p, rows, profileTemplate, "/signed/resources"); err == nil {
		t.Fatal("excluded built-in selected")
	}
}
