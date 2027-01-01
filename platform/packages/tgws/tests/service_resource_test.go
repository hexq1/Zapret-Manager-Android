package transport

import (
	"context"
	"crypto/sha256"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Only a freshly prepared host payload with its own disposable data directory.
// This does not read settings from a real installation or connect proxy clients.
func TestOriginalServiceResource(t *testing.T) {
	root := os.Getenv("ZM_TG_RESOURCE_FIXTURE")
	if root == "" {
		t.Skip("requires an isolated prepared Linux payload")
	}
	for _, port := range []string{"127.0.0.1:1080", "127.0.0.1:1443"} {
		l, e := net.Listen("tcp4", port)
		if e != nil {
			t.Skip("test port already occupied")
		}
		l.Close()
	}
	data := t.TempDir()
	control := func(verb string) error {
		ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(root, "bin/control"), verb)
		cmd.Dir = root
		cmd.Env = []string{"PATH=/usr/bin:/bin", "ZM_DATA=" + data}
		// Never print proxy-generated links/configuration, even on failure.
		return cmd.Run()
	}
	defer func() {
		if e := control("stop"); e != nil {
			t.Error("original service failed to stop")
		}
	}()
	if e := control("start"); e != nil {
		t.Fatal("original service failed to start")
	}
	if e := control("status"); e != nil {
		t.Fatal("original service status failed")
	}
	metadata, e := os.ReadFile(filepath.Join(data, "run/tgws.pid"))
	if e != nil {
		t.Fatal("no process metadata")
	}
	fields := strings.Fields(string(metadata))
	if len(fields) != 2 {
		t.Fatal("invalid process metadata")
	}
	pid, e := strconv.Atoi(fields[0])
	if e != nil {
		t.Fatal("invalid PID")
	}
	started, e := strconv.ParseUint(fields[1], 10, 64)
	if e != nil {
		t.Fatal("invalid starttime")
	}
	exe := filepath.Join(root, "bin/tg-ws-proxy")
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal("missing fixture executable")
	}
	hash := sha256.Sum256(raw)
	address := netip.MustParseAddrPort("127.0.0.1:1080")
	r, e := captureResource(t.Context(), pid, started, exe, hash, address)
	if e != nil || !r.valid(t.Context()) {
		t.Fatal("original process/listener proof failed")
	}
	if _, e := captureResource(t.Context(), pid, started+1, exe, hash, address); e == nil {
		t.Fatal("wrong original starttime accepted")
	}
	if e := control("stop"); e != nil {
		t.Fatal("original stop failed")
	}
	if r.valid(t.Context()) {
		t.Fatal("stopped original service retained proof")
	}
	if e := control("start"); e != nil {
		t.Fatal("original restart failed")
	}
	if r.valid(t.Context()) {
		t.Fatal("old proof accepted after restart")
	}
	metadata, e = os.ReadFile(filepath.Join(data, "run/tgws.pid"))
	if e != nil {
		t.Fatal("restart metadata missing")
	}
	fields = strings.Fields(string(metadata))
	if len(fields) != 2 {
		t.Fatal("restart metadata invalid")
	}
	pid, e = strconv.Atoi(fields[0])
	if e != nil {
		t.Fatal("restart PID invalid")
	}
	started, e = strconv.ParseUint(fields[1], 10, 64)
	if e != nil {
		t.Fatal("restart stamp invalid")
	}
	fresh, e := captureResource(t.Context(), pid, started, exe, hash, address)
	if e != nil || !fresh.valid(t.Context()) {
		t.Fatal("restarted resource unavailable")
	}
	process, e := os.FindProcess(pid)
	if e != nil {
		t.Fatal("own fixture process missing")
	}
	defer process.Release()
	if !fresh.valid(t.Context()) {
		t.Fatal("own fixture proof lost before crash test")
	}
	if e := process.Kill(); e != nil {
		t.Fatal("could not terminate owned fixture process")
	}
	deadline := time.Now().Add(time.Second)
	for fresh.valid(t.Context()) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if fresh.valid(t.Context()) {
		t.Fatal("crashed process retained proof")
	}
	if e := control("stop"); e != nil {
		t.Fatal("crash metadata cleanup failed")
	}

	if _, e := os.Stat(filepath.Join(data, "run/tgws.pid")); !os.IsNotExist(e) {
		t.Fatal("PID metadata not cleared")
	}
}
