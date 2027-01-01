package main

import (
	"encoding/base64"
	"testing"
)

func TestConvert(t *testing.T) {
	vmess := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"sample","add":"vm.example","port":"443","id":"11111111-1111-4111-8111-111111111111","aid":"0","net":"ws","host":"cdn.example","path":"/ws","tls":"tls","sni":"vm.example"}`))
	fullSS := base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:secret@ss.example:8388"))
	cases := []struct{ link, kind string }{
		{"vless://11111111-1111-4111-8111-111111111111@v.example:443?security=reality&sni=v.example&pbk=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&sid=0123&fp=chrome", "vless"},
		{"trojan://secret@t.example:443?type=ws&host=cdn.example&path=%2Fws", "trojan"},
		{"ss://aes-256-gcm:secret@ss.example:8388", "shadowsocks"},
		{"ss://" + fullSS, "shadowsocks"},
		{"socks5://s.example:1080", "socks"},
		{"http://user:pass@h.example:3128", "http"},
		{"vmess://" + vmess, "vmess"},
		{"hysteria2://secret@hy.example:443?sni=hy.example&obfs=salamander&obfs-password=obfssecret", "hysteria2"},
		{"tuic://11111111-1111-4111-8111-111111111111:secret@tuic.example:443?sni=tuic.example&congestion_control=bbr", "tuic"},
	}
	for _, tc := range cases {
		o, err := convert(tc.link)
		if err != nil {
			t.Errorf("%s: %v", tc.kind, err)
			continue
		}
		if o["type"] != tc.kind || o["tag"] != "proxy" {
			t.Errorf("unexpected outbound: %v", o)
		}
	}
}

func TestRejectLossyOrMalformed(t *testing.T) {
	cases := []string{
		"vless://id@v.example:443?security=reality",
		"vless://id@v.example:443?security=tls&packetEncoding=xudp",
		"trojan://secret@t.example:443?type=quic",
		"ss://aes-256-gcm:secret@ss.example:8388?plugin=obfs-local",
		"http://user:pass@h.example:70000",
		"hysteria2://secret@h.example:443?obfs=unsupported",
	}
	for _, link := range cases {
		if _, err := convert(link); err == nil {
			t.Errorf("accepted unsupported link: %s", link)
		}
	}
}
