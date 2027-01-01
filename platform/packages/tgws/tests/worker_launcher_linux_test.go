package transport

import (
	"context"
	"crypto/sha256"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"zm/androidapps"
)

func fixturePID(path string) (int, uint64, error) {
	raw, e := os.ReadFile(path)
	if e != nil {
		return 0, 0, e
	}
	f := strings.Fields(string(raw))
	if len(f) != 2 {
		return 0, 0, denied
	}
	pid, e := strconv.Atoi(f[0])
	if e != nil {
		return 0, 0, e
	}
	stamp, e := strconv.ParseUint(f[1], 10, 64)
	return pid, stamp, e
}

// A child launched only by the isolated test controller. Inventory is modeled;
// the service process, listener, readiness file and launcher are real.
func TestWorkerChild(t *testing.T) {
	if os.Getenv("ZM_TG_WORKER_MODEL") != "1" {
		t.Skip("isolated subprocess helper")
	}
	root := os.Getenv("ZM_TG_WORKER_ROOT")
	data := os.Getenv("ZM_DATA")
	pid, stamp, e := fixturePID(filepath.Join(data, "run/tgws.pid"))
	if e != nil {
		t.Fatal("no original proxy metadata")
	}
	exe := filepath.Join(root, "bin/tg-ws-proxy")
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal("no fixture executable")
	}
	r, e := captureResource(t.Context(), pid, stamp, exe, sha256.Sum256(raw), netip.MustParseAddrPort("127.0.0.1:1080"))
	if e != nil {
		t.Fatal("proxy proof unavailable")
	}
	f, e := openReadiness(filepath.Join(data, "worker"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.close()
	ctx, cancel := signal.NotifyContext(t.Context(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	p := policy{selected: map[int]string{10001: "org.example.client"}, proxyUID: r.listener.uid}
	e = runWorker(ctx, p, r, func(context.Context) ([]androidapps.ID, error) {
		return []androidapps.ID{{Package: "org.example.client", UID: 10001}}, nil
	}, func(v workerReady) error { return f.publish(ctx, v, r) }, f.revoke, nil)
	if e != nil && ctx.Err() == nil {
		t.Fatal("worker stopped unexpectedly")
	}
}

func TestOriginalWorkerLauncher(t *testing.T) {
	source := os.Getenv("ZM_TG_RESOURCE_FIXTURE")
	if source == "" {
		t.Skip("requires an isolated Linux payload")
	}
	root := t.TempDir()
	if e := os.CopyFS(root, os.DirFS(source)); e != nil {
		t.Fatal(e)
	}
	data := t.TempDir()
	if e := os.Mkdir(filepath.Join(data, "worker"), 0700); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	workerExe := filepath.Join(root, "bin/tg-worker")
	if e := os.WriteFile(workerExe, raw, 0700); e != nil {
		t.Fatal(e)
	}
	workerHash := sha256.Sum256(raw)
	script := `#!/bin/sh
MODDIR=$(pwd -P)
STATE="$ZM_DATA/run"
LOG="$ZM_DATA"
PROCESS_LOG_SILENT=1
BB="$MODDIR/bin/multi"
log(){ :; }
. "$MODDIR/lib/process.sh" || exit 1
case "$1" in
start) process_start tg_worker tg-worker '-test.run=^TestWorkerChild$' -test.timeout=12s ;;
stop) process_stop tg_worker tg-worker ;;
*) exit 2 ;;
esac
`
	launcher := filepath.Join(root, "worker-launch.sh")
	if e := os.WriteFile(launcher, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	run := func(path, verb string) error {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, verb)
		cmd.Dir = root
		cmd.Env = []string{"PATH=/usr/bin:/bin", "ZM_DATA=" + data, "ZM_TG_WORKER_MODEL=1", "ZM_TG_WORKER_ROOT=" + root}
		return cmd.Run()
	}
	control := filepath.Join(root, "bin/control")
	defer func() {
		if e := run(control, "stop"); e != nil {
			t.Error("fixture proxy cleanup failed")
		}
	}()
	defer func() {
		if e := run(launcher, "stop"); e != nil {
			t.Error("fixture worker cleanup failed")
		}
	}()
	if e := run(control, "start"); e != nil {
		t.Fatal("fixture proxy start failed")
	}
	pid, stamp, e := fixturePID(filepath.Join(data, "run/tgws.pid"))
	if e != nil {
		t.Fatal(e)
	}
	proxyExe := filepath.Join(root, "bin/tg-ws-proxy")
	raw, e = os.ReadFile(proxyExe)
	if e != nil {
		t.Fatal(e)
	}
	r, e := captureResource(t.Context(), pid, stamp, proxyExe, sha256.Sum256(raw), netip.MustParseAddrPort("127.0.0.1:1080"))
	if e != nil {
		t.Fatal("proxy unavailable")
	}
	if e := run(launcher, "start"); e != nil {
		t.Fatal("original launcher start failed")
	}
	workerPID, workerStamp, e := fixturePID(filepath.Join(data, "run/tg_worker.pid"))
	if e != nil {
		t.Fatal(e)
	}
	stateDir := filepath.Join(data, "worker")
	var record workerReady
	deadline := time.Now().Add(3 * time.Second)
	for {
		record, e = checkLaunchedReadiness(t.Context(), stateDir, r, workerPID, workerStamp, workerExe, workerHash)
		if e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("launched worker never ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, e := checkLaunchedReadiness(t.Context(), stateDir, r, workerPID, workerStamp+1, workerExe, workerHash); e == nil {
		t.Fatal("wrong worker stamp accepted")
	}
	if e := run(launcher, "stop"); e != nil {
		t.Fatal("original launcher stop failed")
	}
	if record.valid(t.Context(), r) {
		t.Fatal("worker socket remained live")
	}
	if _, e := os.Stat(filepath.Join(stateDir, "ready")); !os.IsNotExist(e) {
		t.Fatal("readiness not revoked")
	}
	if _, e := os.Stat(filepath.Join(data, "run/tg_worker.pid")); !os.IsNotExist(e) {
		t.Fatal("worker PID file not removed")
	}
}
