package main

import "testing"

func TestWARPProfilesAreDistinct(t *testing.T) {
	wg, err := warpParse([]byte(`{}`), "warp-wg", "/tmp/private/warp.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := wg["endpoints"]; !ok {
		t.Fatal("WireGuard endpoint missing")
	}
	masque, err := warpParse([]byte(`{"use_ipv6":true,"address":"162.159.193.1","port":443}`), "warp-masque", "/tmp/private/masque.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := masque["endpoints"]; ok {
		t.Fatal("MASQUE must be an outbound")
	}
	if masque["experimental"].(map[string]any)["cache_file"].(map[string]any)["store_masque_config"] != true {
		t.Fatal("MASQUE cache missing")
	}
}

func TestWARPRejectsIncompleteCredentialsAndOptions(t *testing.T) {
	cases := []struct{ mode, payload string }{
		{"warp-wg", `{"id":"device"}`},
		{"warp-wg", `{"id":"device","auth_token":"token"}`},
		{"warp-wg", `{"mtu":1280}`},
		{"warp-masque", `{"private_key":"secret"}`},
		{"warp-masque", `{"address":"example.com"}`},
		{"warp-masque", `{"unknown":"secret"}`},
		{"warp-masque", `{} trailing`},
	}
	for _, tc := range cases {
		if _, err := warpParse([]byte(tc.payload), tc.mode, "/tmp/private/cache.db"); err == nil {
			t.Errorf("accepted %s %s", tc.mode, tc.payload)
		}
	}
}
