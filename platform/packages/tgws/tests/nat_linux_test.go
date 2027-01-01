package transport

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
)

func TestNATOwnership(t *testing.T) {
	p := policy{proxyUID: 0, selected: map[int]string{10436: "client"}}
	n, e := prepareNAT(p, workerReady{PID: 123, Address: netip.MustParseAddrPort("127.0.0.1:21080")})
	if e != nil {
		t.Fatal(e)
	}
	script := n.script(false)
	if !strings.Contains(script, "--uid-owner 10436") || !strings.Contains(script, "-d 149.") || !strings.Contains(script, "--dports 80,443,5222") || strings.Contains(script, "user 10") {
		t.Fatal("wrong scope")
	}
	for _, rule := range n.Rules {
		if rule[len(rule)-1] == "RETURN" {
			continue
		}
		if !strings.Contains(strings.Join(rule, " "), "--uid-owner 10436") {
			t.Fatal("unscoped rule")
		}
	}
	root, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	installed := false
	restores := 0
	run := func(_ context.Context, b string, args []string, input string) (string, error) {
		if strings.HasSuffix(b, "-restore") {
			if !strings.Contains(strings.Join(args, " "), "--noflush") {
				t.Fatal("global flush")
			}
			restores++
			if strings.Contains(input, "-D OUTPUT") {
				installed = false
			} else {
				installed = true
			}
			return "", nil
		}
		if strings.Contains(strings.Join(args, " "), " -S ") {
			if !installed {
				return "No chain/target/match by that name", errors.New("absent")
			}
			return strings.Repeat("rule\n", len(n.Rules)+1), nil
		}
		return "", nil
	}
	if e := n.install(t.Context(), root, run); e != nil || !installed {
		t.Fatal("install", e)
	}
	if _, e := readNAT(root); e != nil {
		t.Fatal("invalid own ledger", e)
	}
	if e := n.remove(t.Context(), run); e != nil || installed || restores != 2 {
		t.Fatal("cleanup", e)
	}
	n.Rules[0] = []string{"-j", "ACCEPT"}
	if e := saveNAT(root, n); e != nil {
		t.Fatal(e)
	}
	if _, e := readNAT(root); e == nil {
		t.Fatal("tampered commands accepted")
	}
}
