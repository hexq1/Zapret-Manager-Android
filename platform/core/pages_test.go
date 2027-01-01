package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestSignedModuleAndJob(t *testing.T) {
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	pub, key, _ := ed25519.GenerateKey(nil)
	script := "export default function(){}"
	adapter := `#!/bin/sh
case "$1" in
 status) test ! -f "$ZM_DATA/job" || exit 4; exit 3 ;;
 rpc) cat; touch "$ZM_DATA/job" ;;
esac
`
	path := "resources/view.js"
	p := Manifest{Schema: 1, API: 1, MinManager: 1, MinSDK: 30, Revision: 1, ID: "tool", Name: "tool", Version: "1", ABI: "any", License: "MIT", Publisher: hex.EncodeToString(pub), Files: Fields{path: digest([]byte(script)), "bin/control": digest([]byte(adapter))}, Pages: []Page{{Title: "Tool", Module: path}}, Resources: []string{"dpi"}, RPC: []string{"test"}, ExclusiveRPC: []string{"test"}}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range map[string][]byte{path: []byte(script), "bin/control": []byte(adapter), "manifest.json": encode(p), "manifest.sig": ed25519.Sign(key, encode(p))} {
		f, e := w.Create(name)
		check(e)
		_, e = f.Write(body)
		check(e)
	}
	check(w.Close())
	h := digest(b.Bytes())
	m.transaction(Request{Op: "install", Archives: []Archive{{b.Len(), p.ID, h, 1}}, Approve: Fields{h: p.Publisher}}, &b)
	call := func(op string) any {
		return m.transaction(Request{Op: op, ID: p.ID, Hash: h, Method: "test", Args: []string{"one two"}}, nil)
	}
	if call("page") != script || !strings.Contains(call("rpc").(string), "one two") {
		t.Fatal("module or args missing")
	}
	if m.status(p.ID) != "busy" {
		t.Fatal("lost job")
	}
	for _, op := range []string{"stop", "restart", "remove", "rpc"} {
		if attempt(func() { call(op) }) == nil {
			t.Fatal("allowed during test", op)
		}
	}
	check(os.WriteFile(m.Root+"/objects/"+h+"/"+path, []byte("altered"), 0600))
	if attempt(func() { call("page") }) == nil {
		t.Fatal("tampered module")
	}
}
