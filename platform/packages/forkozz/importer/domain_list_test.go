package main

import "testing"

func TestDomainList(t *testing.T) {
	cfg, err := domainListParse([]byte("# comment\nExample.TEST\n192.0.2.1\n2001:db8::/32\nExample.TEST\n"), "proxy")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["rules"].([]any)) != 2 {
		t.Fatal("expected domain and IP rules")
	}
}

func TestDomainListRejectsUnsupportedSyntax(t *testing.T) {
	for _, list := range []string{"", "||example.com^", "*.example.com", "https://example.com", "example..com"} {
		if _, err := domainListParse([]byte(list), "proxy"); err == nil {
			t.Errorf("accepted %q", list)
		}
	}
	if _, err := domainListParse([]byte("example.com"), "unknown"); err == nil {
		t.Fatal("accepted unknown outbound")
	}
}
