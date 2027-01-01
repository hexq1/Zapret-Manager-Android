package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"testing"
)

func TestPendingRecoveryOnRead(t *testing.T) {
	for _, op := range []string{"snapshot", "backup"} {
		t.Run(op, func(t *testing.T) {
			m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
			pub, key, err := ed25519.GenerateKey(nil)
			check(err)
			p := Manifest{Schema: 1, API: 1, MinManager: 1, MinSDK: 30, Revision: 1,
				ID: "probe", Name: "probe", Version: "1", ABI: "any", License: "MIT",
				Publisher: hex.EncodeToString(pub), Files: Fields{"bin/control": digest([]byte(control))},
				Pages: []Page{{Title: "Probe"}}, Settings: Fields{"note": "saved"}}
			b := testZIP(p, key, "bin/control", control)
			h := digest(b)
			m.transaction(Request{Op: "install", Archives: []Archive{{len(b), p.ID, h, p.Revision}}, Approve: Fields{h: p.Publisher}}, bytes.NewReader(b))
			m.Pending = map[string]bool{p.ID: true}
			m.save()

			// Use a fresh manager, as after backend process death. The read must
			// restore the committed service set and persist clearing the journal.
			next := Manager{Root: m.Root, SDK: m.SDK, ABI: m.ABI}
			next.transaction(Request{Op: op}, nil)
			if next.status(p.ID) != "running" || next.Pending != nil {
				t.Fatal("pending recovery was skipped")
			}
			reloaded := Manager{Root: m.Root}
			reloaded.load()
			if reloaded.Pending != nil || reloaded.Settings[p.ID].Values["note"] != "saved" {
				t.Fatal("recovery was not committed or settings changed")
			}
			// A second read must not restart an already recovered service.
			if err := os.Remove(m.Root + "/data/probe/on"); err != nil {
				t.Fatal(err)
			}
			next.transaction(Request{Op: op}, nil)
			if next.status(p.ID) != "stopped" {
				t.Fatal("completed recovery was replayed")
			}
		})
	}
}

func TestRecoveryFailureDoesNotBlockPlatform(t *testing.T) {
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	pub, key, err := ed25519.GenerateKey(nil)
	check(err)
	p := Manifest{Schema: 1, API: 1, MinManager: 1, MinSDK: 30, Revision: 1,
		ID: "probe", Name: "probe", Version: "1", ABI: "any", License: "MIT",
		Publisher: hex.EncodeToString(pub), Files: Fields{"bin/control": digest([]byte(control))},
		Pages: []Page{{Title: "Probe"}}, Modes: map[string][]string{"broken": {}, "safe": {}}, DefaultMode: "broken"}
	install := func(p Manifest) {
		b := testZIP(p, key, "bin/control", control)
		h := digest(b)
		m.transaction(Request{Op: "install", Archives: []Archive{{len(b), p.ID, h, p.Revision}}, Approve: Fields{h: p.Publisher}}, bytes.NewReader(b))
	}
	install(p)
	healthy := p
	healthy.ID, healthy.DefaultMode = "healthy", "safe"
	install(healthy)
	m.transaction(Request{Op: "start", ID: healthy.ID}, nil)
	m.Pending = map[string]bool{p.ID: true, healthy.ID: true}
	m.Desired[p.ID] = true
	m.save()
	for _, op := range []string{"snapshot", "backup"} {
		result := m.transaction(Request{Op: op}, nil)
		if m.Pending == nil || m.RecoveryError == "" || m.status(healthy.ID) != "running" {
			t.Fatal("failed recovery was lost or healthy service changed")
		}
		if op == "snapshot" && result.(map[string]any)["recovery"] == "" {
			t.Fatal("recovery error hidden from UI")
		}
	}
	if err := attempt(func() { m.transaction(Request{Op: "start", ID: p.ID}, nil) }); err == nil {
		t.Fatal("mutation bypassed failed recovery")
	}
	m.transaction(Request{Op: "stop", ID: p.ID}, nil)
	m.load()
	if m.Pending != nil || m.Desired[p.ID] || m.status(healthy.ID) != "running" {
		t.Fatal("explicit stop did not cancel recovery safely")
	}
	m.transaction(Request{Op: "configure", ID: p.ID, Mode: "safe"}, nil)
	m.transaction(Request{Op: "start", ID: p.ID}, nil)
	if m.status(p.ID) != "running" {
		t.Fatal("platform unusable after cancelling recovery")
	}
}
