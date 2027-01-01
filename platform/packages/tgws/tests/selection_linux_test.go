package transport

import (
	"context"
	"os"
	"testing"

	"zm/androidapps"
)

func TestSavedWorkerSelection(t *testing.T) {
	_, proxy, _ := workerFixture(t)
	data := t.TempDir()
	root, e := os.OpenRoot(data)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	catalog := []androidapps.ID{{Package: "org.one", UID: 10001}, {Package: "org.two", UID: 10002}}
	save := func(apps []androidapps.ID) {
		t.Helper()
		if e := androidapps.WriteSelection(root, androidapps.StoredSelection{Schema: 1, Apps: apps}); e != nil {
			t.Fatal(e)
		}
	}
	list := func(context.Context) ([]androidapps.ID, error) { return catalog, nil }
	save(catalog)
	p, watch, e := selectionPolicy(t.Context(), data, proxy, list)
	if e != nil || p.selected[10001] != "org.one" || len(p.networks) != 14 {
		t.Fatal("saved selection not used", e)
	}
	if _, e = watch(t.Context()); e != nil {
		t.Fatal(e)
	}
	save([]androidapps.ID{catalog[1], catalog[0]})
	if _, e = watch(t.Context()); e != nil {
		t.Fatal("order changed policy")
	}
	save(catalog[:1])
	if _, e = watch(t.Context()); e == nil {
		t.Fatal("new selection silently changed active worker")
	}
	save(catalog)
	catalog[0] = androidapps.ID{Package: "org.replaced", UID: 10001}
	if _, e = watch(t.Context()); e == nil {
		t.Fatal("reused UID accepted")
	}
	catalog[0] = androidapps.ID{Package: "org.one", UID: 10001}
	save(nil)
	if _, e = watch(t.Context()); e == nil {
		t.Fatal("cleared selection left worker eligible")
	}
	if _, _, e = selectionPolicy(t.Context(), data, proxy, list); e == nil {
		t.Fatal("empty selection started worker")
	}
	save(catalog)
	if e := root.WriteFile("apps.json", []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = watch(t.Context()); e == nil {
		t.Fatal("corruption ignored")
	}
}
