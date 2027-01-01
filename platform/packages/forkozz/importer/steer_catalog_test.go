package main

import (
	"strings"
	"testing"
)

const sampleSteerCatalog = `{"version":"test","categories":[{"id":"itdoginfo:discord","name_ru":"Discord","file":"itdoginfo/discord.srs.lst","format":"srs","url":"https://github.com/itdoginfo/allow-domains/releases/download/test/discord.srs"}]}`

func TestSteerCatalogRoute(t *testing.T) {
	entries, err := steerCatalogParse([]byte(sampleSteerCatalog))
	if err != nil {
		t.Fatal(err)
	}
	list, err := steerCatalogList(entries)
	if err != nil || !strings.Contains(string(list), "itdoginfo:discord") {
		t.Fatalf("bad list: %s %v", list, err)
	}
	route, err := steerCatalogRoute(entries["itdoginfo:discord"], "/tmp/discord.srs", "proxy")
	if err != nil || !strings.Contains(string(route), `"rule_set"`) {
		t.Fatalf("bad route: %s %v", route, err)
	}
}

func TestSteerCatalogRejectsUntrustedSource(t *testing.T) {
	for _, url := range []string{"http://github.com/a.srs", "https://evil.test/a.srs", "https://token@github.com/a.srs", "https://github.com/a.srs?token=x"} {
		raw := strings.Replace(sampleSteerCatalog, "https://github.com/itdoginfo/allow-domains/releases/download/test/discord.srs", url, 1)
		if _, err := steerCatalogParse([]byte(raw)); err == nil {
			t.Fatalf("accepted %s", url)
		}
	}
}
