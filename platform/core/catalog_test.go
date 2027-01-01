package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestSignedCatalog(t *testing.T) {
	m := Manager{Root: t.TempDir()}
	pub, key, _ := ed25519.GenerateKey(nil)
	address := "https://example.test/dev/catalog.json"
	call := func(q Request, want string) any {
		var out any
		e := attempt(func() { out = m.catalogRequest(q) })
		if want == "" && e != nil || want != "" && (e == nil || !strings.Contains(e.Error(), want)) {
			t.Fatalf("%s want %q got %v", q.Op, want, e)
		}
		return out
	}
	call(Request{Op: "catalog_cached", URL: address}, "не доверен")
	call(Request{Op: "catalog_trust", URL: address, Mode: "dev", Text: hex.EncodeToString(pub)}, "")
	item := catalogItem{ID: "tgws", Name: "Telegram", Version: "1-dev", Revision: 1, URL: "https://example.test/release.zip", SHA256: strings.Repeat("a", 64), SourceURL: "https://example.test/source.tar.gz", SourceSHA256: strings.Repeat("b", 64)}
	envelope := func(seq int64, channel string, expire time.Time) string {
		raw := encode(catalogPayload{1, channel, seq, time.Now().Add(-time.Hour).Unix(), expire.Unix(), []catalogItem{item}})
		return string(encode(catalogEnvelope{1, hex.EncodeToString(pub), base64.StdEncoding.EncodeToString(raw), base64.StdEncoding.EncodeToString(ed25519.Sign(key, raw))}))
	}
	body := envelope(2, "dev", time.Now().Add(48*time.Hour))
	call(Request{Op: "catalog_verify", URL: address, Text: body}, "")
	cached := call(Request{Op: "catalog_cached", URL: address}, "").(map[string]any)
	if cached["Cached"] != true || cached["Sequence"] != int64(2) {
		t.Fatal("cache missing")
	}
	plan := call(Request{Op: "catalog_plan", URL: address, Text: string(encode([]catalogItem{item}))}, "").([]catalogItem)
	if len(plan) != 1 || plan[0].SHA256 != item.SHA256 {
		t.Fatal("wrong plan")
	}
	item.Revision = 2
	call(Request{Op: "catalog_plan", URL: address, Text: string(encode([]catalogItem{item}))}, "Компонент изменился")
	item.Revision = 1
	call(Request{Op: "catalog_verify", URL: address, Text: envelope(1, "dev", time.Now().Add(time.Hour))}, "откат")
	call(Request{Op: "catalog_verify", URL: address, Text: envelope(3, "beta", time.Now().Add(time.Hour))}, "Канал")
	call(Request{Op: "catalog_verify", URL: address, Text: envelope(3, "dev", time.Now().Add(-time.Minute))}, "истёк")
	var env catalogEnvelope
	decode([]byte(body), &env)
	env.Signature = base64.StdEncoding.EncodeToString(make([]byte, 64))
	call(Request{Op: "catalog_verify", URL: address, Text: string(encode(env))}, "Подпись")
	call(Request{Op: "catalog_verify", URL: address, Text: body + " "}, "той же ревизией")
	call(Request{Op: "catalog_trust", URL: address, Mode: "stable", Text: hex.EncodeToString(pub)}, "замены ключа")
	last := call(Request{Op: "catalog_cached", URL: address}, "").(map[string]any)
	if last["Sequence"] != int64(2) {
		t.Fatal("failed update changed high-water mark")
	}
}
