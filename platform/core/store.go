package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Fields map[string]string
type Page struct {
	Title, Body, Icon, Module string
	Actions                   Fields
	Translations              map[string]Fields
}
type Manifest struct {
	Schema, API, MinManager, MinSDK, MaxSDK, Revision             int
	ID, Name, Description, Version, Core, ABI, License, Publisher string
	Files                                                         Fields
	Dependencies                                                  map[string]int
	InstallConflicts                                              []string `json:",omitempty"`
	Conflicts, Resources                                          []string
	Modes                                                         map[string][]string
	ModeLabels                                                    Fields `json:",omitempty"`
	DefaultMode                                                   string
	Pages                                                         []Page
	Settings, Migration                                           Fields
	Maintenance                                                   bool
	EditorOnly                                                    bool `json:",omitempty"`
	ExclusiveRPC                                                  []string
	Required, RPC                                                 []string
}
type Release struct {
	Hash string
	Meta Manifest
}
type Preferences struct {
	Values Fields
	Mode   string
	Auto   bool
	Hour   int
	Last   string
}
type Config struct {
	Schema   int
	Settings map[string]*Preferences
	Lists    string
}
type State struct {
	Pins Fields
	Config
	Active, Previous map[string]Release
	Desired          map[string]bool
	Pending          map[string]bool
	Errors           Fields
}
type Manager struct {
	State
	Root          string
	SDK           int
	ABI           string
	RecoveryError string
}

var idPattern = regexp.MustCompile("^[a-z][a-z0-9_-]{0,47}$")
var filePattern = regexp.MustCompile("^[A-Za-z0-9._/-]{1,160}$")
var resourcePattern = regexp.MustCompile("^(dpi|dns|tun|firewall|routes|nfqueue|((tcp|udp|nfqueue):[1-9][0-9]{0,4})|((routes|firewall):[a-zA-Z0-9_.-]+))$")

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func require(ok bool, format string, args ...any) {
	if !ok {
		panic(fmt.Errorf(format, args...))
	}
}
func decode(b []byte, v any) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	check(d.Decode(v))
	require(d.Decode(new(any)) == io.EOF, "trailing JSON")
}
func encode(v any) []byte     { b, e := json.Marshal(v); check(e); return b }
func read(path string) []byte { b, e := os.ReadFile(path); check(e); return b }
func mkdir(path string)       { check(os.MkdirAll(path, 0700)) }
func digest(b []byte) string  { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func syncDir(path string) {
	f, e := os.Open(path)
	check(e)
	defer f.Close()
	check(f.Sync())
}
func write(path string, b []byte, mode os.FileMode) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	check(e)
	defer f.Close()
	_, e = f.Write(b)
	check(e)
	check(f.Sync())
	check(f.Close())
}
func atomic(path string, b []byte) {
	tmp := path + ".new"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		check(err)
	}
	write(tmp, b, 0600)
	check(os.Rename(tmp, path))
	syncDir(filepath.Dir(path))
}
func (m *Manager) save() { atomic(m.Root+"/state.json", encode(m.State)) }
func (m *Manager) load() {
	mkdir(m.Root + "/objects")

	b, err := os.ReadFile(m.Root + "/state.json")
	if errors.Is(err, os.ErrNotExist) {
		m.State = State{Pins: Fields{}, Config: Config{Schema: 1, Settings: map[string]*Preferences{}}, Active: map[string]Release{}, Previous: map[string]Release{}, Desired: map[string]bool{}, Errors: Fields{}}
		m.save()
	} else {
		check(err)
		m.State = State{}
		decode(b, &m.State)
		require(m.Schema == 1, "unsupported state")
	}
	// Only committed releases and their one rollback slot survive a restart.
	keep := map[string]bool{}
	for _, set := range []map[string]Release{m.Active, m.Previous} {
		for _, r := range set {
			keep[r.Hash] = true
		}
	}
	entries, e := os.ReadDir(m.Root + "/objects")
	check(e)
	for _, entry := range entries {
		if !keep[entry.Name()] {
			check(os.RemoveAll(m.Root + "/objects/" + entry.Name()))
		}
	}
}
func (m *Manager) validate(p Manifest) {
	require(idPattern.MatchString(p.ID) && p.Schema == 1 && p.API == 1 && p.MinManager == 1 && p.MinSDK >= 30 && p.MinSDK <= m.SDK && (p.MaxSDK == 0 || p.MaxSDK >= m.SDK) && (p.ABI == "any" || p.ABI == m.ABI), "incompatible package %q (API 1, SDK %d, %s)", p.ID, m.SDK, m.ABI)
	require(!p.EditorOnly || !p.Maintenance, "editor cannot schedule service maintenance")
	require(p.Revision > 0 && p.Name != "" && p.Version != "" && p.License != "" && len(p.Pages) > 0 && p.Files["bin/control"] != "", "incomplete manifest")
	_, ok := p.Modes[p.DefaultMode]
	require(ok || len(p.Modes) == 0 && p.DefaultMode == "", "invalid default mode")
	for k := range p.Modes {
		require(idPattern.MatchString(k), "invalid mode")
	}
	for k, label := range p.ModeLabels {
		_, ok := p.Modes[k]
		require(ok && len(label) > 0 && len(label) <= 128 && !strings.ContainsAny(label, "\r\n\x00"), "invalid mode label")
	}
	for id, v := range p.Dependencies {
		require(idPattern.MatchString(id) && v >= 1, "bad dependency")
	}
	for _, list := range [][]string{p.InstallConflicts, p.Conflicts, p.RPC, p.Required} {
		for _, v := range list {
			require(idPattern.MatchString(v), "invalid identifier %q", v)
		}
	}
	for _, list := range [][]string{p.InstallConflicts, p.Conflicts} {
		seen := map[string]bool{}
		for _, id := range list {
			require(id != p.ID && !seen[id], "invalid conflict: %s", id)
			seen[id] = true
		}
	}
	for _, k := range p.Required {
		_, ok := p.Settings[k]
		require(ok, "unknown setting %s", k)
	}
	for key := range p.Settings {
		require(idPattern.MatchString(key), "invalid setting")
	}
	for _, method := range p.ExclusiveRPC {
		require(slices.Contains(p.RPC, method), "undeclared exclusive RPC")
	}
	for _, pg := range p.Pages {
		if pg.Module != "" {
			require(regexp.MustCompile(`^resources/[a-zA-Z0-9_-]+[.]js$`).MatchString(pg.Module) && p.Files[pg.Module] != "", "invalid signed page")
		}
		require(pg.Title != "", "page title missing")
		for name := range pg.Actions {
			require(slices.Contains(p.RPC, name), "undeclared RPC %s", name)
		}
	}
	for _, list := range p.Modes {
		for _, v := range list {
			validResource(v)
		}
	}
	for _, v := range p.Resources {
		validResource(v)
	}
}
func validResource(v string) {
	require(resourcePattern.MatchString(v), "invalid resource %s", v)
	var port int
	if strings.HasPrefix(v, "tcp:") || strings.HasPrefix(v, "udp:") || strings.HasPrefix(v, "nfqueue:") {
		_, e := fmt.Sscanf(strings.Split(v, ":")[1], "%d", &port)
		check(e)
		require(port <= 65535, "port/queue out of range")
	}
}
func contents(f *zip.File, max int64) []byte {
	require(f != nil && f.UncompressedSize64 <= uint64(max), "missing or oversized file")
	r, e := f.Open()
	check(e)
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, max+1))
	check(e)
	require(len(b) <= int(max), "file exceeds limit")
	return b
}
func (m *Manager) verify(p Manifest, raw, sig []byte) {
	m.validate(p)
	pub, e := hex.DecodeString(p.Publisher)
	require(m.Pins[p.ID] == p.Publisher && len(p.Publisher) == 64, "untrusted publisher: %s", p.ID)
	check(e)
	require(len(pub) == ed25519.PublicKeySize && ed25519.Verify(pub, raw, sig), "invalid signature: %s", p.ID)
}
func (m *Manager) stage(b []byte, inspect bool) Release {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	check(e)
	require(len(z.File) <= 1024, "too many entries")
	entries := map[string]*zip.File{}
	for _, f := range z.File {
		n := f.Name
		require(filepath.IsLocal(n) && filepath.Clean(n) == n && n != "." && filePattern.MatchString(n) && f.Mode().IsRegular() && entries[n] == nil && f.Flags&1 == 0, "unsafe ZIP entry %q", n)
		entries[n] = f
	}
	raw := contents(entries["manifest.json"], 128<<10)
	sig := contents(entries["manifest.sig"], 64)
	var p Manifest
	decode(raw, &p)
	if inspect && m.Pins[p.ID] == "" {
		m.Pins[p.ID] = p.Publisher
	}
	m.verify(p, raw, sig)
	require(len(entries) == len(p.Files)+2, "unexpected ZIP contents")
	hash := digest(b)
	dest := m.Root + "/objects/" + hash
	tmp := m.Root + "/objects/.staging"
	mkdir(tmp)
	write(tmp+"/manifest.json", raw, 0600)
	write(tmp+"/manifest.sig", sig, 0600)
	var total int64
	for name, want := range p.Files {
		require(name != "manifest.json" && name != "manifest.sig" && entries[name] != nil, "missing payload %s", name)
		data := contents(entries[name], min(128<<20, (256<<20)-total))
		total += int64(len(data))
		require(digest(data) == want, "SHA-256 mismatch: %s", name)
		path := tmp + "/" + name
		mkdir(filepath.Dir(path))
		mode := os.FileMode(0600)
		if strings.HasPrefix(name, "bin/") {
			mode = 0700
		}
		write(path, data, mode)
		for dir := filepath.Dir(path); dir != tmp; dir = filepath.Dir(dir) {
			syncDir(dir)
		}
	}
	syncDir(tmp)
	if _, err := os.Stat(dest); err == nil {
		check(os.RemoveAll(tmp))
		m.integrity(Release{hash, p})
	} else {
		check(os.Rename(tmp, dest))
		syncDir(m.Root + "/objects")
	}
	return Release{hash, p}
}
func (m *Manager) integrity(r Release) {
	path := m.Root + "/objects/" + r.Hash + "/"
	raw := read(path + "manifest.json")
	var p Manifest
	decode(raw, &p)
	m.verify(p, raw, read(path+"manifest.sig"))
	require(bytes.Equal(encode(p), encode(r.Meta)), "manifest changed")
	for name, want := range p.Files {
		require(digest(read(path+name)) == want, "damaged file %s", name)
	}
}
func (m *Manager) order() []string {
	var result []string
	seen := map[string]int{}
	var visit func(string)
	visit = func(id string) {
		require(seen[id] != 1, "dependency cycle: %s", id)
		if seen[id] == 2 {
			return
		}
		seen[id] = 1
		for dep, rev := range m.Active[id].Meta.Dependencies {
			require(m.Active[dep].Meta.Revision >= rev, "%s requires %s >= %d", id, dep, rev)
			visit(dep)
		}
		seen[id] = 2
		result = append(result, id)
	}
	for _, id := range sorted(m.Active) {
		visit(id)
	}
	return result
}
func (m *Manager) configure(p Manifest) {
	pref := m.Settings[p.ID]
	if pref == nil {
		pref = &Preferences{Values: Fields{}, Hour: -1}
		m.Settings[p.ID] = pref
	}
	if _, ok := p.Modes[pref.Mode]; !ok {
		pref.Mode = p.DefaultMode
	}
	for key, def := range p.Settings {
		if _, ok := pref.Values[key]; !ok {
			if val, has := pref.Values[p.Migration[key]]; has {
				def = val
			}
			pref.Values[key] = def
		}
	}
}
func (m *Manager) replace(id string, next Release, rollback bool) {
	old, exists := m.Active[id]
	if exists {
		require(m.status(id) == "stopped" && !m.Desired[id], "stop %s first", id)
		require(rollback || next.Hash == "" || next.Meta.Revision >= old.Meta.Revision, "use rollback for downgrade")
	}
	if next.Hash == "" {
		require(exists, "not installed")
		delete(m.Active, id)
		delete(m.Previous, id)
		delete(m.Desired, id)
		m.Settings[id].Auto = false
		m.Settings[id].Hour = -1
	} else {
		if exists && next.Hash != old.Hash {
			m.Previous[id] = old
		}
		m.Active[id] = next
		m.configure(next.Meta)
	}
	delete(m.Errors, id)
}
