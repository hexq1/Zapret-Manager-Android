package transport

import (
	"crypto/sha256"
	"net"
	"os"
	"path/filepath"
	"testing"

	"zm/procowner"
)

func TestWorkerReadinessRecord(t *testing.T) {
	_, r, _ := workerFixture(t)
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	file, e := openReadiness(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer file.close()
	if extra, e := openReadiness(dir); e == nil {
		extra.close()
		t.Fatal("second worker acquired lock")
	}
	l := loopback(t)
	addr := l.Addr().(*net.TCPAddr).AddrPort()
	proof, ok := procowner.Listener(os.Getpid(), int(addr.Port()))
	if !ok {
		t.Fatal("no listener")
	}
	record := workerReady{os.Getpid(), addr, proof}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256(raw)
	if e := file.publish(t.Context(), record, r); e != nil {
		t.Fatal(e)
	}
	got, e := checkReadiness(t.Context(), dir, r, exe, hash)
	if e != nil || got != record {
		t.Fatal("live readiness unavailable", e)
	}
	original, e := os.ReadFile(filepath.Join(dir, "ready"))
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{append(append([]byte{}, original...), []byte(" {}")...), []byte(`{"Schema":2}`), []byte(`{"Schema":1,"unknown":true}`)} {
		if e := os.WriteFile(filepath.Join(dir, "ready"), bad, 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := checkReadiness(t.Context(), dir, r, exe, hash); e == nil {
			t.Fatal("malformed readiness accepted")
		}
	}
	if e := file.revoke(); e == nil {
		t.Fatal("foreign replacement removed")
	}
	if e := os.WriteFile(filepath.Join(dir, "ready"), original, 0600); e != nil {
		t.Fatal(e)
	}
	l.Close()
	if _, e := checkReadiness(t.Context(), dir, r, exe, hash); e == nil {
		t.Fatal("closed worker accepted")
	}
	if e := file.revoke(); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "ready")); !os.IsNotExist(e) {
		t.Fatal("ready marker leaked")
	}
	if e := os.WriteFile(filepath.Join(dir, "ready"), original, 0600); e != nil {
		t.Fatal(e)
	}
	if e := file.close(); e != nil {
		t.Fatal(e)
	}
	if _, e := checkReadiness(t.Context(), dir, r, exe, hash); e == nil {
		t.Fatal("unlocked stale marker accepted")
	}
}

func TestWorkerReadinessSymlink(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(t.TempDir(), "target")
	if e := os.WriteFile(target, []byte("preserve"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(target, filepath.Join(dir, "worker.lock")); e != nil {
		t.Fatal(e)
	}
	if f, e := openReadiness(dir); e == nil {
		f.close()
		t.Fatal("symlink lock accepted")
	}
	raw, e := os.ReadFile(target)
	if e != nil || string(raw) != "preserve" {
		t.Fatal("foreign file changed")
	}
}

func TestWorkerReadinessPublicDirectory(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0755); e != nil {
		t.Fatal(e)
	}
	if f, e := openReadiness(dir); e == nil {
		f.close()
		t.Fatal("public state directory accepted")
	}
}
