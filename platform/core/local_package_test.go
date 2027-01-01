package main

import (
	"os"
	"testing"
)

// Exercise the actual archive reader and conflict matrix in a fresh registry.
// No entry point from the package is executed.
func TestLocalPackage(t *testing.T) {
	path := os.Getenv("ZM_LOCAL_TEST_ZIP")
	if path == "" {
		t.Skip("Set ZM_LOCAL_TEST_ZIP for the package under test")
	}
	m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
	m.load()
	r := m.stage(read(path), true)
	m.integrity(r)
	if len(r.Meta.Pages) == 0 || r.Meta.Pages[0].Module == "" {
		t.Fatal("no embedded page")
	}
	m.Active[r.Meta.ID] = r
	m.checkInstallConflicts()
	for _, other := range r.Meta.InstallConflicts {
		m.Active[other] = Release{Meta: Manifest{ID: other, Name: other}}
		if attempt(m.checkInstallConflicts) == nil {
			t.Fatal("missed conflict", other)
		}
		delete(m.Active, other)
	}
	t.Log(r.Meta.Name, r.Meta.Version, len(r.Meta.Files), "signed files checked")
}
