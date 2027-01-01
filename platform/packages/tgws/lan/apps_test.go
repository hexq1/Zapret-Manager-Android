package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"zm/androidapps"
)

func TestApplicationStorage(t *testing.T) {
	dir := t.TempDir()
	catalog := []androidapps.ID{{Package: "org.one", UID: 10001}, {Package: "org.two", UID: 10002}}
	var failure error
	list := func(context.Context) ([]androidapps.ID, error) { return catalog, failure }
	call := func(method string, args ...string) appResult { return appRequest(t.Context(), dir, method, args, list) }
	path := filepath.Join(dir, "apps.json")
	if got := call("apps"); got["error"] != nil || got["stale"] != false || len(got["selected"].([]androidapps.ID)) != 0 {
		t.Fatal(got)
	}
	raw, _ := json.Marshal(catalog)
	if got := call("apps_save", string(raw)); got["ok"] != true {
		t.Fatal(got)
	}
	original, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	state := call("apps")
	if !reflect.DeepEqual(state["selected"], catalog) {
		t.Fatal("selection lost")
	}
	for _, bad := range []string{`[]`, `null`, `[{"package":"org.one","uid":10002}]`, `[{"package":"org.one","uid":10001,"pid":5}]`, `[{"package":"org.one","uid":10001},{"package":"org.one","uid":10001}]`, `[{"package":"org.one","uid":110001}]`, `[] {}`} {
		if got := call("apps_save", bad); got["error"] == nil {
			t.Fatal("invalid selection accepted")
		}
		after, _ := os.ReadFile(path)
		if string(after) != string(original) {
			t.Fatal("failed save changed settings")
		}
	}
	catalog = []androidapps.ID{{Package: "org.replaced", UID: 10001}}
	if got := call("apps"); got["stale"] != true {
		t.Fatal("UID reuse not reported")
	}
	failure = errors.New("private/path/password")
	if got := call("apps"); got["error"] == nil || strings.Contains(got["error"].(string), "password") {
		t.Fatal("inventory error boundary")
	}
	if got := call("apps_clear"); got["ok"] != true {
		t.Fatal("explicit clear needs no inventory")
	}
	if e := os.WriteFile(path, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if got := call("apps"); got["error"] == nil {
		t.Fatal("corruption hidden")
	}
	if got := call("apps_clear"); got["ok"] != true {
		t.Fatal("explicit recovery failed")
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	for _, entry := range entries {
		if entry.Name() != "apps.json" && entry.Name() != ".apps.lock" {
			t.Fatal("temporary file leaked")
		}
	}
}

func TestApplicationLockAndSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "keep")
	os.WriteFile(outside, []byte("preserve"), 0600)
	os.Symlink(outside, filepath.Join(dir, "apps.json"))
	if got := appRequest(t.Context(), dir, "apps", nil, nil); got["error"] == nil {
		t.Fatal("symlink read accepted")
	}
	if got := appRequest(t.Context(), dir, "apps_clear", nil, nil); got["ok"] != true {
		t.Fatal(got)
	}
	raw, _ := os.ReadFile(outside)
	if string(raw) != "preserve" {
		t.Fatal("foreign file changed")
	}
	lock, e := os.OpenFile(filepath.Join(dir, ".apps.lock"), os.O_RDWR, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if e := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		t.Fatal(e)
	}
	if got := appRequest(t.Context(), dir, "apps_clear", nil, nil); got["error"] != "Выбор приложений занят. Повторите запрос" {
		t.Fatal("busy lock ignored")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := appRequest(ctx, dir, "apps_clear", nil, nil); got["error"] == nil {
		t.Fatal("cancelled clear accepted")
	}
}

func TestApplicationRequestBounds(t *testing.T) {
	for _, raw := range []string{`{"Args":[]} {}`, strings.Repeat(" ", 1<<20) + `{"Args":[]}`, `{"Args":[1]}`} {
		if _, e := parseAppsRequest(strings.NewReader(raw)); e == nil {
			t.Fatal("invalid request accepted")
		}
	}
	if args, e := parseAppsRequest(strings.NewReader(`{"Args":[],"settings":{},"auto":false}`)); e != nil || len(args) != 0 {
		t.Fatal("platform envelope rejected")
	}
}
