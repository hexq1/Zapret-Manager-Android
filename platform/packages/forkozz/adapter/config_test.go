package main

import (
	"encoding/json"
	"testing"
)

func TestBuildConfig(t *testing.T) {
	source := []byte(`{
        "outbounds":[{"type":"direct","tag":"direct"}],
        "route":{
            "rules":[
                {"domain_suffix":["example.com"],"outbound":"direct"}
            ],
            "final":"direct"
        }
    }`)

	result, err := buildConfig(source, "gvisor")
	if err != nil {
		t.Fatal(err)
	}

	var cfg map[string]any
	if err := json.Unmarshal(result, &cfg); err != nil {
		t.Fatal(err)
	}

	inbound := cfg["inbounds"].([]any)[0].(map[string]any)

	if inbound["stack"] != "gvisor" ||
		inbound["auto_route"] != false {
		t.Fatal("incorrect TUN configuration")
	}

	route := cfg["route"].(map[string]any)

	if len(route["rules"].([]any)) != 3 {
		t.Fatal("routing rules lost")
	}

	if route["final"] != "direct" {
		t.Fatal("final destination changed")
	}

	if _, err := buildConfig(source, "invalid"); err == nil {
		t.Fatal("invalid stack accepted")
	}

	t.Log(string(result))
}
