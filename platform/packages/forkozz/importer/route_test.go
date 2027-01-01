package main

import "testing"

func TestRouteRules(t *testing.T) {
	cfg, err := routeParse([]byte(`{"rules":[{"domain_suffix":["example.test"],"network":["tcp"],"port":[443],"outbound":"direct"},{"ip_cidr":["2001:db8::/32","192.0.2.0/24"],"outbound":"proxy"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["route"].(map[string]any)["rules"].([]routeRule)) != 2 {
		t.Fatal("missing rules")
	}
}

func TestRouteRejectsLossyAndCatchAll(t *testing.T) {
	for _, input := range []string{
		`{"rules":[]}`,
		`{"rules":[{"outbound":"direct"}]}`,
		`{"rules":[{"domain":["example.test"],"outbound":"unknown"}]}`,
		`{"rules":[{"ip_cidr":["invalid"],"outbound":"direct"}]}`,
		`{"rules":[{"port":[70000],"outbound":"proxy"}]}`,
		`{"rules":[{"network":["icmp"],"outbound":"direct"}]}`,
		`{"rules":[{"domain":["example.test"],"outbound":"direct","process_name":["app"]}]}`,
	} {
		if _, err := routeParse([]byte(input)); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
}

func TestRouteLocalRuleSet(t *testing.T) {
	valid := `{"rules":[{"rule_set":["st_discord"],"outbound":"proxy"}],"rule_set":[{"type":"local","tag":"st_discord","format":"binary","path":"/tmp/discord.srs"}]}`
	if _, err := routeParse([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		`{"rules":[{"rule_set":["unknown"],"outbound":"proxy"}]}`,
		`{"rules":[{"rule_set":["st_discord"],"outbound":"proxy"}],"rule_set":[{"type":"remote","tag":"st_discord","format":"binary","path":"/tmp/discord.srs"}]}`,
		`{"rules":[{"rule_set":["st_discord"],"outbound":"proxy"}],"rule_set":[{"type":"local","tag":"st_discord","format":"binary","path":"../discord.srs"}]}`,
	} {
		if _, err := routeParse([]byte(input)); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
}
