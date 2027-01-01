package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestInstallConflicts(t *testing.T) {
	m := &Manager{}
	m.Active = map[string]Release{
		"steer": {
			Meta: Manifest{
				ID: "steer",
				InstallConflicts: []string{
					"forkozz", "netshift", "podkoplite",
				},
			},
		},
	}

	m.Active["zapret"] = Release{
		Meta: Manifest{ID: "zapret"},
	}

	if err := attempt(m.checkInstallConflicts); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{
		"forkozz", "netshift", "podkoplite",
	} {
		m.Active[id] = Release{
			Meta: Manifest{ID: id},
		}

		if err := attempt(m.checkInstallConflicts); err == nil {
			t.Fatalf("conflict not detected: %s", id)
		}

		delete(m.Active, id)
	}
}

func TestStressOzzMatrix(t *testing.T) {
	for _, r := range blockers {
		for _, x := range r.first {
			for _, y := range r.second {
				a, b := Manifest{ID: x}, Manifest{ID: y}
				if x == y || installReason(a, b) != r.reason || installReason(b, a) != r.reason {
					t.Fatalf("%s / %s", x, y)
				}
			}
		}
	}
	for _, pair := range [][2]string{{"zapret", "forkozz"}, {"steer", "bytetube"}, {"steer", "doh"}, {"forkozz", "bytetube"}, {"mixomo", "podkoplite"}} {
		if installReason(Manifest{ID: pair[0]}, Manifest{ID: pair[1]}) != "" {
			t.Fatal(pair)
		}
	}
	a, b := Manifest{ID: "first", Conflicts: []string{"second"}}, Manifest{ID: "second"}
	if installReason(a, b) != "" {
		t.Fatal("runtime restriction used at install")
	}
	m := Manager{State: State{Active: map[string]Release{"first": {Meta: a}, "second": {Meta: b}, "steer": {}, "forkozz": {}}, Config: Config{Settings: map[string]*Preferences{}}}}
	if m.conflict("first", "second") == "" || m.conflict("second", "first") == "" {
		t.Fatal("asymmetric runtime conflict")
	}
	if len(m.warnings(Fields{"steer": "stopped", "doh": "running", "bytetube": "running"})) != 3 {
		t.Fatal("warning missing")
	}
}

func TestSignedBatchConflicts(t *testing.T) {
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	m.load()
	pub, key, err := ed25519.GenerateKey(nil)
	check(err)
	a := Manifest{Schema: 1, API: 1, MinManager: 1, MinSDK: 30, Revision: 1, ID: "one", Name: "Один", Version: "1", ABI: "any", License: "MIT", Publisher: hex.EncodeToString(pub), Files: Fields{"bin/control": digest([]byte(control))}, Pages: []Page{{Title: "Test"}}, Settings: Fields{"test": "initial"}}
	b := a
	b.ID, b.Name = "two", "Два"
	if bytes.Contains(encode(b), []byte("InstallConflicts")) {
		t.Fatal("old schema changed")
	}
	a.InstallConflicts = []string{"two"}
	run := func(op, id, want string, items ...Manifest) {
		t.Helper()
		before := read(m.Root + "/state.json")
		objects := func() string {
			files, e := os.ReadDir(m.Root + "/objects")
			check(e)
			var names []string
			for _, f := range files {
				names = append(names, f.Name())
			}
			return strings.Join(names, ",")
		}
		was := objects()
		q := Request{Op: op, ID: id, Approve: Fields{}}
		var input bytes.Buffer
		for _, p := range items {
			zip := testZIP(p, key, "bin/control", control)
			h := digest(zip)
			q.Archives = append(q.Archives, Archive{len(zip), p.ID, h, p.Revision})
			q.Approve[h] = p.Publisher
			input.Write(zip)
		}
		e := attempt(func() { m.transaction(q, &input) })
		if want == "" && e != nil || want != "" && (e == nil || !strings.Contains(e.Error(), want)) {
			t.Fatalf("%s expected %q, got %v", op, want, e)
		}
		if want != "" || op == "inspect" {
			if was != objects() || !bytes.Equal(before, read(m.Root+"/state.json")) || !bytes.Equal(before, encode(m.State)) {
				t.Fatalf("%s leaked transaction", op)
			}
		}
	}
	run("inspect", "", "Два", a, b)
	run("install", "", "Один", b, a)
	run("install", "", "", a)
	run("install", "", "Два", b)
	a.Revision = 2
	a.InstallConflicts = nil
	run("inspect", "", "", b, a)
	run("install", "", "", b, a)
	run("rollback", "one", "Два")
	a.Revision = 3
	a.InstallConflicts = []string{"two"}
	run("install", "", "Один", a)
	run("remove", "two", "")
	run("rollback", "one", "")
	if m.Active["one"].Meta.Revision != 1 || m.Pins["two"] != b.Publisher || m.Settings["two"].Values["test"] != "initial" {
		t.Fatal("rollback or removal")
	}
	run("install", "", "Два", b)
	run("remove", "one", "")
	run("install", "", "", b)
	run("install", "", "Два", a)
	a.InstallConflicts = []string{"one"}
	run("install", "", "invalid conflict", a)

	// Exercise dependent packages against committed state, including rejected
	// remove/rollback and a reverse-order batch upgrade.
	a.InstallConflicts = nil
	a.Revision = 1
	run("install", "", "", a)
	a.Revision = 2
	run("install", "", "", a)
	c := b
	c.ID, c.Name = "child", "Дочерний"
	c.Dependencies = map[string]int{"one": 2}
	run("install", "", "", c)
	m.Settings["one"].Values["test"] = "user value"
	m.save()
	run("remove", "one", "child requires one")
	run("rollback", "one", "child requires one")
	c.Revision = 2
	c.Dependencies = map[string]int{"one": 3}
	run("install", "", "child requires one", c)
	a.Revision = 3
	run("inspect", "", "", c, a)
	run("install", "", "", c, a)
	run("rollback", "one", "child requires one")
	run("remove", "child", "")
	run("rollback", "one", "")
	if m.Active["one"].Meta.Revision != 2 || m.Settings["one"].Values["test"] != "user value" {
		t.Fatal("dependent transaction lost revision or user settings")
	}
}
