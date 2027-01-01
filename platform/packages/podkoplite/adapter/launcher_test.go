package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Opt-in: execute the real pinned process.sh and zm-launch in a private fixture.
// The child uses the original engine but no system route executor.
func TestPlatformWorkerLauncher(t *testing.T) {
	fixture := os.Getenv("ZM_PROCESS_FIXTURE")
	if fixture == "" {
		t.Skip("Set ZM_PROCESS_FIXTURE prepared by prepare_worker_fixture.py")
	}
	state := t.TempDir()
	sh := "/bin/sh"
	bb := filepath.Join(fixture, "bin/multi")
	if runtime.GOOS == "android" {
		sh = "/system/bin/sh"
		bb = "/data/adb/ap/bin/busybox"
	}
	run := func(op string) (string, error) {
		cmd := exec.Command(sh, filepath.Join(fixture, "worker-control.sh"), op)
		cmd.Env = append(os.Environ(), "ZM_TUN_WORKER_CHILD="+state, "ZM_TEST_BUSYBOX="+bb)
		raw, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(raw)), err
	}
	defer run("stop")
	start := func() int {
		os.Remove(filepath.Join(state, "ready"))
		if text, err := run("start"); err != nil {
			t.Fatalf("launcher start: %v %s", err, text)
		}
		text, err := run("pid")
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(text)
		if err != nil || pid <= 1 {
			t.Fatal("invalid process.sh PID")
		}
		deadline := time.Now().Add(4 * time.Second)
		for {
			if _, err = os.Stat(filepath.Join(state, "ready")); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("no worker readiness")
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err = journalTransaction(state, func(j *ownershipRecord) error {
			if j.Owner.PID != pid || len(j.Rules) != 1 {
				t.Fatal("readiness owner mismatch")
			}
			alive, err := j.Owner.alive()
			if err != nil || !alive {
				t.Fatal("worker isn't owned")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err = checkWorkerReady(state, pid); err != nil {
			t.Fatal(err)
		}
		return pid
	}
	pid := start()
	original, err := os.ReadFile(filepath.Join(state, "podworker.pid"))
	if err != nil {
		t.Fatal(err)
	}
	owner, err := inspectOwner(pid)
	if err != nil {
		t.Fatal(err)
	}
	// A mismatched starttime must never authorize TERM or KILL.
	stale := strconv.Itoa(pid) + " " + strconv.FormatUint(owner.Start+1, 10) + "\n"
	if err = os.WriteFile(filepath.Join(state, "podworker.pid"), []byte(stale), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = run("stop"); err != nil {
		t.Fatal(err)
	}
	if alive, err := owner.alive(); err != nil || !alive {
		t.Fatal("stale PID record stopped a process")
	}
	if err = os.WriteFile(filepath.Join(state, "podworker.pid"), original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = run("stop"); err != nil {
		t.Fatal(err)
	}
	if err = journalTransaction(state, func(j *ownershipRecord) error {
		if j.Owner != (processOwner{}) || len(j.Rules) != 0 {
			t.Fatal("graceful launcher stop leaked journal")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	pid = start()
	identity, err := inspectOwner(pid)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Executable != filepath.Join(fixture, "bin/control") {
		t.Fatal("unexpected child executable")
	}
	if err = syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		alive, err := identity.alive()
		if err != nil {
			t.Fatal(err)
		}
		if !alive {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker didn't exit")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if checkWorkerReady(state, pid) == nil {
		t.Fatal("dead worker still ready")
	}
	removed := 0
	if err = recoverIntents(state, func(journalRule) error { removed++; return nil }); err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatal("crash intent not recovered")
	}
	if _, err = run("stop"); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(state, "podworker.pid")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale PID file retained")
	}
	start()
	if _, err = run("stop"); err != nil {
		t.Fatal("restart cleanup", err)
	}
}
