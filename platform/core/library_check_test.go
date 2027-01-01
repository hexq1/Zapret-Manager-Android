package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Optional signed Linux fixtures are built from the same package layout as
// the Android objects. Never execute an Android payload on the host.
func TestSignedLibraryCheck(t *testing.T) {
	dir := os.Getenv("ZM_LOCAL_ENGINES")
	if dir == "" {
		t.Skip("Set ZM_LOCAL_ENGINES to signed, locally built Linux fixtures")
	}
	for _, engine := range []string{"zapret", "zapret2"} {
		t.Run(engine, func(t *testing.T) {
			m := Manager{Root: t.TempDir(), SDK: 37, ABI: "arm64-v8a"}
			m.load()
			r := m.stage(read(filepath.Join(dir, engine+".zip")), true)
			m.Active[engine] = r
			m.save()
			before := string(read(m.Root + "/state.json"))
			args := []string{"--filter-tcp=443", "--hostlist=local", "--ipset-exclude=excluded", "--dpi-desync=fake", "--hostlist-domains=public.invalid,second.invalid"}
			binary := "nfqws"
			if engine == "zapret2" {
				args[3] = "--lua-desync=multisplit"
				binary = "nfqws2"
			}
			data := libraryData{1, map[string]strategyData{"sample": {engine, args}}, map[string][]string{"local": {"example.org"}, "excluded": {"192.0.2.0/24", "2001:db8::/32"}}}
			rev := strings.Repeat("a", 40)
			l := &library{libraryInfo: libraryInfo{Enabled: true, Selected: true}, Active: libraryVersion{rev, data}}
			store := libraries{"local": l}
			m.saveLibraries(store)
			run := func(hash string) {
				m.transaction(Request{Op: "library", ID: "local", Method: "check", Hash: hash, Text: "sample"}, nil)
			}
			run(rev)
			if attempt(func() { run("") }) == nil {
				t.Fatal("stale revision accepted")
			}
			l.Selected = false
			m.saveLibraries(store)
			if attempt(func() { run(rev) }) == nil {
				t.Fatal("unchecked source accepted")
			}
			l.Selected = true
			args[3] = "--lua-init=outside"
			m.saveLibraries(store)
			if attempt(func() { run(rev) }) == nil {
				t.Fatal("foreign script accepted")
			}
			if engine == "zapret" {
				args[3] = "--dpi-desync=unsupported"
			} else {
				args[3] = "--lua-desync=fake"
			}
			m.saveLibraries(store)
			if engine == "zapret" && attempt(func() { run(rev) }) == nil {
				t.Fatal("invalid strategy accepted")
			}
			path := filepath.Join(m.Root, "objects", r.Hash, "bin", binary)
			if err := os.WriteFile(path, []byte("altered fixture"), 0700); err != nil {
				t.Fatal(err)
			}
			if e := attempt(func() { run(rev) }); e == nil || !strings.Contains(e.Error(), "damaged file") {
				t.Fatal("integrity check failed", e)
			}
			if string(read(m.Root+"/state.json")) != before {
				t.Fatal("registry changed")
			}
			files, _ := filepath.Glob(m.Root + "/.check-*")
			if len(files) > 0 {
				t.Fatal("staged lists left behind")
			}
		})
	}
}

func TestStrategyResources(t *testing.T) {
	dir := t.TempDir()
	stage, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer stage.Close()
	data := strategyData{"zapret", []string{"--hostlist=local", "--hostlist-exclude=local", "--hostlist-domains=public.invalid,second.invalid"}}
	lists := map[string][]string{"local": {"example.invalid"}, "unused": {"hidden.invalid"}}
	_, args := strategyArgs(data, lists, nil, stage, os.Getgid())
	if strings.Contains(strings.Join(args, " "), ".invalid") || strings.Contains(strings.Join(args, " "), "local.txt") {
		t.Fatal("names exposed")
	}
	assertMode := func(path string, mode os.FileMode) {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal("permissions", path, err)
		}
	}
	assertMode(dir, 0710)
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatal("copied unrelated or duplicate lists")
	}
	for i, text := range []string{"example.invalid\n", "public.invalid\nsecond.invalid\n"} {
		path := filepath.Join(dir, files[i].Name())
		assertMode(path, 0440)
		if string(read(path)) != text {
			t.Fatal("bad staged data")
		}
	}
}
