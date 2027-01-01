package main

import "testing"

func TestPriorityAndNetworks(t *testing.T) {
	cfg := []byte(`groups:
- id: aa000001
  name: Apps
  enable: true
  interface: Mihomo
  rules:
  - {id: ba000001, type: namespace, rule: example.org, enable: true}
  - {id: ba000002, type: subnet, rule: 192.0.2.0/24, enable: true}
  - {id: ba000003, type: domain, rule: disabled.test, enable: false}
  - {id: ba000004, type: subnet6, rule: "2001:db8::/32", enable: true}
subscriptions:
- id: aa000002
  name: Feed
  priority: 600
  enable: true
  interface: Mihomo
  rules:
  - {id: ba000005, type: domain, rule: video.example.org, enable: true}
`)
	sets, e := compile(cfg)
	if e != nil {
		t.Fatal(e)
	}
	for q, want := range map[query]string{
		{Domain: "sub.example.org"}: "Apps", {Domain: "VIDEO.EXAMPLE.ORG."}: "Feed",
		{Domain: "disabled.test"}: "", {Domain: "example.org.evil"}: "",
		{IP: "192.0.2.17"}: "Apps", {IP: "2001:db8::1"}: "Apps", {IP: "10.1.1.1"}: "",
	} {
		got := lookup(sets, q)
		if got.Group != want || got.Matched != (want != "") {
			t.Errorf("%v got %v want %v", q, got, want)
		}
	}
}
