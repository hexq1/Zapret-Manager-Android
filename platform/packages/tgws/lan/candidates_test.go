package main

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"zm/androidapps"
)

func TestTelegramCandidates(t *testing.T) {
	data := t.TempDir()
	all := []androidapps.ID{{"com.telegram", 10001}, {"com.browser", 10002}, {"com.other", 10003}, {"com.manual", 10004}}
	query := func(_ context.Context, args ...string) ([]byte, error) {
		if strings.Contains(strings.Join(args, " "), "APP_BROWSER") {
			return []byte("com.browser/.Main\n"), nil
		}
		return []byte("com.telegram/.Main\n"), nil
	}
	got, e := telegramCatalog(t.Context(), data, all, all[2:3], query)
	if e != nil || !reflect.DeepEqual(got, all[:3]) {
		t.Fatal("wrong candidates", got, e)
	}
	list := func(context.Context) ([]androidapps.ID, error) { return all, nil }
	if addTelegramApp(t.Context(), data, []string{"com.manual"}, list)["ok"] != true {
		t.Fatal("manual client not added")
	}
	got, e = telegramCatalog(t.Context(), data, all, nil, query)
	if e != nil || !reflect.DeepEqual(got, []androidapps.ID{all[0], all[1], all[3]}) {
		t.Fatal("manual candidate missing")
	}
	if addTelegramApp(t.Context(), data, []string{"com.unknown"}, list)["error"] == nil {
		t.Fatal("unknown package accepted")
	}
	if _, e := activityPackages([]byte("Error: unknown command")); e == nil {
		t.Fatal("query failure hidden")
	}
	if out, e := activityPackages([]byte("No activities found\n")); e != nil || len(out) != 0 {
		t.Fatal("empty query not supported")
	}
}
