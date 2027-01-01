package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	syncatomic "sync/atomic"
	"testing"
)

func TestLibraryLifecycle(t *testing.T) {
	m := Manager{Root: t.TempDir()}
	v := strings.Repeat("a", 40)
	doc := libraryData{1, map[string]strategyData{
		"first":  {"zapret", []string{"--filter-tcp=443", "--hostlist=local", "--dpi-desync=fake"}},
		"second": {"zapret2", []string{"--filter-udp=443", "--lua-desync=multisplit"}},
	}, map[string][]string{"local": {"example.invalid"}}}
	calls := 0
	fetch := func(_ context.Context, addr string) []byte {
		calls++
		switch addr {
		case "https://api.github.com/repos/org/test/git/ref/heads/release/v1":
			return encode(map[string]Fields{"object": {"type": "commit", "sha": v}})
		case "https://raw.githubusercontent.com/org/test/" + v + "/mobile/strategies.json":
			return encode(doc)
		default:
			t.Fatalf("unexpected fetch %s", addr)
			return nil
		}
	}
	q := Request{Op: "library", ID: "test", Method: "add", Mode: "heads", Text: "https://github.com/org/test.git", Values: Fields{"ref": "release/v1", "folder": "mobile"}}
	call := func(method string, flag bool) any {
		q.Method = method
		q.Auto = flag
		return m.libraryTransaction(q, fetch)
	}
	call("add", false)
	if calls != 2 || m.libraries()["test"].Active.Revision != v {
		t.Fatal("not cached")
	}
	q.Mode = "zapret2"
	call("select", true)
	if strings.Join(call("selected", false).([]string), "") != "test/second" {
		t.Fatal("wrong selection")
	}
	call("enable", false)
	if len(call("selected", false).([]string)) != 0 {
		t.Fatal("disabled")
	}
	call("auto", true)
	due := func() {
		store := m.libraries()
		store["test"].Last = 1
		m.saveLibraries(store)
		m.libraryTransaction(Request{Op: "tick"}, fetch)
	}
	due()
	if calls != 2 {
		t.Fatal("disabled auto update")
	}
	call("enable", true)
	v = strings.Repeat("b", 40)
	doc.Lists["local"] = []string{"new.invalid"}
	due()
	if diff := call("changes", false).([]string); len(diff) != 1 || !strings.Contains(diff[0], "local") {
		t.Fatal(diff)
	}
	call("rollback", false)
	l := m.libraries()["test"]
	if l.Auto || l.Active.Revision != strings.Repeat("a", 40) {
		t.Fatal("rollback")
	}
	v = strings.Repeat("c", 40)
	before := string(read(m.Root + "/git-libraries.json"))
	for _, arg := range []string{"--lua-init=@outside", "--hostlist=missing", "--filter-tcp=70000", "--ipset=local", "--new", "--pidfile=other", "--lua-desync=fake"} {
		doc.Strategies["first"] = strategyData{"zapret", []string{"--filter-tcp=80", "--dpi-desync=fake", arg}}
		if attempt(func() { call("update", false) }) == nil {
			t.Fatal(arg)
		}
		if before != string(read(m.Root+"/git-libraries.json")) {
			t.Fatal("partial write")
		}
	}
	if m.transaction(Request{Op: "library", Method: "remove", ID: "test"}, strings.NewReader("")) != true || len(m.libraries()) != 0 {
		t.Fatal("remove")
	}
	if _, err := os.Stat(m.Root + "/state.json"); !os.IsNotExist(err) {
		t.Fatal("service registry touched")
	}
}
func TestLibrarySource(t *testing.T) {
	l := library{libraryInfo: libraryInfo{URL: "https://github.com/demo/list", Kind: "tags", Ref: "v1"}}
	for _, bad := range []string{"../test", "/abs", "a//b", "x?y", ".git", "a\\b", "main#x"} {
		l.Folder = bad
		if attempt(func() { l.source() }) == nil {
			t.Fatal(bad)
		}
	}
	l.Folder = ""
	for _, bad := range []string{"https://user@github.com/demo/list", "http://github.com/demo/list", "file:///tmp/x", "https://github.com.demo.org/a/b"} {
		orig := l.URL
		l.URL = bad
		if attempt(func() { l.source() }) == nil {
			t.Fatal(bad)
		}
		l.URL = orig
	}
	n := 0
	l.update(func(_ context.Context, address string) []byte {
		n++
		if n == 1 && strings.HasSuffix(address, "/git/ref/tags/v1") {
			return encode(map[string]Fields{"object": {"sha": strings.Repeat("c", 40), "type": "tag"}})
		}
		if n == 2 && strings.HasSuffix(address, "/git/tags/"+strings.Repeat("c", 40)) {
			return encode(map[string]Fields{"object": {"sha": strings.Repeat("d", 40), "type": "commit"}})
		}
		if n == 3 && strings.HasSuffix(address, "/"+strings.Repeat("d", 40)+"/strategies.json") {
			return []byte(`{"Schema":1,"Strategies":{"s":{"Engine":"zapret","Args":["--filter-udp=443","--dpi-desync=fake"]}}}`)
		}
		panic(io.ErrUnexpectedEOF)
	})
	if n != 3 {
		t.Fatal("annotated tag")
	}
}

func TestLibraryDownloadFailures(t *testing.T) {
	var followed syncatomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/other", 302)
		case "/other":
			followed.Store(true)
		case "/rate":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(403)
		case "/busy":
			w.WriteHeader(429)
		case "/missing":
			w.WriteHeader(404)
		case "/denied":
			w.WriteHeader(403)
		case "/oversize":
			io.WriteString(w, strings.Repeat("x", (512<<10)+1))
		case "/offline":
			w.WriteHeader(503)
		case "/truncated":
			w.Header().Set("Content-Length", "4096")
		}
	}))
	defer server.Close()
	for path, msg := range map[string]string{
		"redirect": "перенаправил", "rate": "лимит", "busy": "лимит", "missing": "не найдены",
		"denied": "в доступе", "oversize": "512 КиБ", "offline": "временно недоступен", "truncated": "прочитать",
	} {
		err := attempt(func() { downloadLibrary(t.Context(), server.URL+"/"+path) })
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatal(path, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := attempt(func() { downloadLibrary(ctx, server.URL) }); err == nil || !strings.Contains(err.Error(), "время") {
		t.Fatal("cancelled request", err)
	}
	if followed.Load() {
		t.Fatal("followed redirect")
	}
}

func TestLibraryFailedTick(t *testing.T) {
	m := Manager{Root: t.TempDir()}
	old, newID := strings.Repeat("a", 40), strings.Repeat("b", 40)
	data := libraryData{1, map[string]strategyData{"s": {"zapret", []string{"--filter-tcp=443", "--dpi-desync=fake"}}}, nil}
	l := library{libraryInfo: libraryInfo{URL: "https://github.com/demo/list", Kind: "heads", Ref: "main", Auto: true, Selected: true, Enabled: true}, Active: libraryVersion{old, data}}
	second := l
	m.saveLibraries(libraries{"a": &l, "b": &second})
	fail := true
	calls := 0
	tick := func() libraries {
		m.libraryTransaction(Request{Op: "tick"}, func(_ context.Context, addr string) []byte {
			calls++
			if strings.Contains(addr, "/git/") {
				return encode(map[string]Fields{"object": {"type": "commit", "sha": newID}})
			}
			if fail {
				return []byte("truncated")
			}
			return encode(data)
		})
		return m.libraries()
	}
	a := tick()["a"]
	if a.Last == 0 || a.Error == "" || a.Active.Revision != old || a.Previous.Revision != "" || !a.Selected {
		t.Fatal("lost cache after source error")
	}
	fail = false
	store := tick()
	if calls != 4 || store["b"].Active.Revision != newID || store["a"].Active.Revision != old {
		t.Fatal("starved second source")
	}
	store["a"].Last = 1
	m.saveLibraries(store)
	a = tick()["a"]
	if a.Error != "" || a.Active.Revision != newID || a.Previous.Revision != old {
		t.Fatal("retry failed")
	}
}

func TestLibraryCachePressure(t *testing.T) {
	m := Manager{Root: t.TempDir()}
	old := strings.Repeat("a", 40)
	next := strings.Repeat("b", 40)
	// 31 revisions fit. Adding the 32nd would exceed the 8 MiB data cap.
	domains := make([]string, 3990)
	for i := range domains {
		domains[i] = strings.Repeat("a", 52) + ".example.org"
	}
	data := libraryData{1, map[string]strategyData{"s": {"zapret", []string{"--filter-tcp=443", "--dpi-desync=fake"}}}, map[string][]string{"sites": domains}}
	version := libraryVersion{old, data}
	store := libraries{}
	for i := range 16 {
		store[string(rune('a'+i))] = &library{Active: version, Previous: version}
	}
	store["a"].Previous = libraryVersion{}
	store["a"].libraryInfo = libraryInfo{URL: "https://github.com/demo/list", Kind: "heads", Ref: "main", Auto: true, Enabled: true}
	m.saveLibraries(store)
	m.updateDueLibrary(func(_ context.Context, addr string) []byte {
		if strings.Contains(addr, "/git/") {
			return encode(map[string]Fields{"object": {"type": "commit", "sha": next}})
		}
		return encode(data)
	})
	got := m.libraries()["a"]
	if got.Active.Revision != old || got.Previous.Revision != "" || got.Last == 0 || !strings.Contains(got.Error, "8 МиБ") {
		t.Fatal("cache limit did not preserve the old revision", got.Error)
	}
}
