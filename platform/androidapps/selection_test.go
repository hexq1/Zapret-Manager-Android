package androidapps

import (
	"reflect"
	"testing"
)

func TestSelection(t *testing.T) {
	catalog := []ID{{"org.one", 10001}, {"org.two", 10002}}
	ids, e := Selection(catalog, []ID{catalog[1], catalog[0]})
	if e != nil || !reflect.DeepEqual(ids, []int{10001, 10002}) {
		t.Fatal(ids, e)
	}
	for _, selection := range [][]ID{nil, {catalog[0], catalog[0]}, {{"org.replaced", 10001}}, {{"org.one", 110001}}, make([]ID, 1025)} {
		if _, e := Selection(catalog, selection); e == nil {
			t.Fatal("invalid selection accepted")
		}
	}
	if _, e := Selection(append(catalog, ID{"org.shared", 10001}), catalog[:1]); e == nil {
		t.Fatal("shared owner accepted")
	}
}
