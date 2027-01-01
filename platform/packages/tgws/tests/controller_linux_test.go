package transport

import (
	"context"
	"strings"
	"testing"
)

func TestEligibleClients(t *testing.T) {
	query := func(_ context.Context, args ...string) ([]byte, error) {
		if strings.Contains(strings.Join(args, " "), "APP_BROWSER") {
			return []byte("org.browser/.Main\n"), nil
		}
		return []byte("org.telegram/.Main\n"), nil
	}
	for _, name := range []string{"org.telegram", "org.manual"} {
		if e := eligibleClients(t.Context(), map[int]string{10001: name}, query); e != nil {
			t.Fatal(e)
		}
	}
	if e := eligibleClients(t.Context(), map[int]string{10001: "org.browser"}, query); e == nil {
		t.Fatal("browser intercepted without compatible transport")
	}
}
