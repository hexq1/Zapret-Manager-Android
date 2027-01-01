package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestEditorLifecycle(t *testing.T) {
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	pub, key, _ := ed25519.GenerateKey(nil)
	p := Manifest{Schema: 1, API: 1, MinManager: 1, MinSDK: 30, Revision: 1, ID: "editor", Name: "Editor", Version: "1", ABI: "any", License: "MIT", Publisher: hex.EncodeToString(pub), Files: Fields{"bin/control": digest([]byte(control))}, Pages: []Page{{Title: "One", Actions: Fields{"ping": "Ping"}}}, RPC: []string{"ping"}, ExclusiveRPC: []string{"ping"}, EditorOnly: true}
	b := testZIP(p, key, "bin/control", control)
	hash := digest(b)
	m.transaction(Request{Op: "install", Archives: []Archive{{len(b), p.ID, hash, p.Revision}}, Approve: Fields{hash: p.Publisher}}, bytes.NewReader(b))
	for _, op := range []string{"start", "switch", "restart", "automation"} {
		e := attempt(func() { m.transaction(Request{Op: op, ID: p.ID, Hour: 1, Auto: true}, nil) })
		if e == nil || !strings.Contains(e.Error(), "только редактор") {
			t.Fatal(op, e)
		}
	}
	m.Settings[p.ID].Auto = true
	m.save()
	m.transaction(Request{Op: "boot"}, nil)
	if m.status(p.ID) != "stopped" || m.Errors[p.ID] != "" || !m.Settings[p.ID].Auto {
		t.Fatal("old settings not preserved or editor started")
	}
	if m.transaction(Request{Op: "rpc", ID: p.ID, Method: "ping"}, nil) != "editor:ping" {
		t.Fatal("editor RPC unavailable")
	}
	m.transaction(Request{Op: "remove", ID: p.ID}, nil)
	if len(m.Active) != 0 {
		t.Fatal("editor not removed")
	}
}

func TestSignedEditorArchive(t *testing.T) {
	path := os.Getenv("ZM_EDITOR_ZIP")
	if path == "" {
		t.Skip("Set ZM_EDITOR_ZIP for local ARM64 test package")
	}
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	m.load()
	r := m.stage(read(path), true)
	m.integrity(r)
	if !r.Meta.EditorOnly || r.Meta.Maintenance || len(r.Meta.InstallConflicts) == 0 {
		t.Fatal("editor flags or conflicts missing")
	}
	t.Log(r.Meta.Name, "signed configuration-only package", len(r.Meta.Files), "files")
}
