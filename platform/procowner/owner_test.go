package procowner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListenerProofRecords(t *testing.T) {
	root := t.TempDir()
	process := filepath.Join(root, "42")
	for _, dir := range []string{process + "/fd", root + "/net"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	stamp := func(start, uid string) {
		// State is field 3, starttime is field 22. comm contains spaces and ')'.
		write(process+"/stat", "42 (proxy ) name) S "+strings.Repeat("0 ", 18)+start+" 0\n")
		write(process+"/status", "Name:\tproxy\nUid:\t"+uid+"\n")
	}
	const row = " 0: 0100007F:05A3 00000000:0000 0A 00000000:00000000 00:00000000 00000000 12345 0 98765\n"
	stamp("123", "12345 12345 12345 12345")
	write(root+"/net/tcp", "header\n"+row)
	if err := os.Symlink("socket:[98765]", process+"/fd/9"); err != nil {
		t.Fatal(err)
	}
	proof, ok := inspectListener(root, 42, 1443)
	if !ok || proof != (Proof{98765, Stamp{123, 12345}}) {
		t.Fatal("valid record", proof, ok)
	}
	for name, text := range map[string]string{
		"duplicate":       row + row,
		"uid":             strings.Replace(row, "12345", "54321", 1),
		"invalid uid":     strings.Replace(row, "12345", "-1", 1),
		"missing inode":   strings.Replace(row, "98765", "0", 1),
		"invalid inode":   strings.Replace(row, "98765", "bad", 1),
		"unowned inode":   strings.Replace(row, "98765", "98766", 1),
		"wildcard":        strings.Replace(row, "0100007F", "00000000", 1),
		"connected":       strings.Replace(row, " 0A ", " 01 ", 1),
		"short":           "0: 0100007F:05A3\n",
		"scanner failure": row + strings.Repeat("x", 70000),
	} {
		t.Run(name, func(t *testing.T) {
			write(root+"/net/tcp", "header\n"+text)
			if _, ok := inspectListener(root, 42, 1443); ok {
				t.Fatal("ambiguous or invalid proof accepted")
			}
		})
	}
	write(root+"/net/tcp", row)
	for _, uid := range []string{"12345 0 12345 12345", "12345 12345", "invalid 0 0 0"} {
		stamp("123", uid)
		if _, ok := inspectListener(root, 42, 1443); ok {
			t.Fatal("credential ambiguity accepted")
		}
	}
	stamp("124", "12345 12345 12345 12345")
	changed, ok := inspectListener(root, 42, 1443)
	if !ok || changed == proof {
		t.Fatal("process reuse not reflected in proof")
	}
	stamp("0", "12345 12345 12345 12345")
	if _, ok := inspectListener(root, 42, 1443); ok {
		t.Fatal("invalid starttime accepted")
	}
	for _, port := range []int{0, -1, 65536} {
		if _, ok := inspectListener(root, 42, port); ok {
			t.Fatal("invalid port", port)
		}
	}
}
