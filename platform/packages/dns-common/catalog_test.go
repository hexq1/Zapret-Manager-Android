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
