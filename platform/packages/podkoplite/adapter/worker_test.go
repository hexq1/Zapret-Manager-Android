package main

import (
	"context"
	"errors"
	"github.com/podkop-net/podkop-experimental/src/backend/engine"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestTUNWorkerChild(t *testing.T) {
	dir := os.Getenv("ZM_TUN_WORKER_CHILD")
	if dir == "" {
		t.Skip("subprocess fixture")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer cancel()
	apps := []appID{{"org.example.client", 10001}}
	service := tunService{journalDir: dir, policy: uidPolicy{change: func(uidRule, bool) error { return nil }}}
	plan := &transportPlan{Config: []byte(`{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}]}`)}
	if err := runTUNWorker(ctx, &service, plan, apps, func(context.Context) ([]appID, error) { return apps, nil }, func() error {
		return writeWorkerReady(dir)
	}); err != nil {
		t.Fatal(err)
	}
}
func TestTUNWorkerProcess(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "-test.run=^TestTUNWorkerChild$", "-test.timeout=15s")
	child.Env = append(os.Environ(), "ZM_TUN_WORKER_CHILD="+dir)
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			child.Process.Kill()
			child.Wait()
		}
	}()
	deadline := time.Now().Add(8 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker never ready")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner.PID != child.Process.Pid || len(j.Rules) != 1 {
			t.Fatal("worker ownership")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if recoverIntents(dir, func(journalRule) error { t.Fatal("removed live worker rule"); return nil }) == nil {
		t.Fatal("recovered live worker")
	}
	if err = child.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err = child.Wait()
	waited = true
	if err != nil {
		t.Fatal("worker stop", err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != (processOwner{}) || len(j.Rules) != 0 {
			t.Fatal("worker leaked ownership")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTUNWorkerRejectsReentry(t *testing.T) {
	box := &lifeFixture{}
	service := tunService{box: box, journalDir: t.TempDir()}
	if runTUNWorker(t.Context(), &service, nil, nil, nil, func() error { return nil }) == nil || box.closed != 0 {
		t.Fatal("worker stopped an already-owned service")
	}
}
func TestTUNWorkerStuckClose(t *testing.T) {
	box := &lifeFixture{closeError: engine.ErrStuck}
	apps := []appID{{"org.example.client", 10001}}
	service := tunService{journalDir: t.TempDir(), build: func([]byte) (engineHandle, error) { return box, nil }, policy: uidPolicy{change: func(uidRule, bool) error { return nil }}}
	if err := service.start(t.Context(), &transportPlan{Config: []byte("{}")}, apps, func(context.Context) ([]appID, error) { return apps, nil }); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if !errors.Is(service.stop(), engine.ErrStuck) {
			t.Fatal("lost stuck state")
		}
	}
	if box.closed != 1 || service.owner == (processOwner{}) {
		t.Fatal("repeated stuck Close or lost owner")
	}
}
