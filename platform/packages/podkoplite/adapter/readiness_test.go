package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkerReadinessOwnership(t *testing.T) {
	dir := t.TempDir()
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if writeWorkerReady(dir) == nil {
		t.Fatal("unclaimed readiness")
	}
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if err = writeWorkerReady(dir); err != nil {
		t.Fatal(err)
	}
	if err = checkWorkerReady(dir, owner.PID); err != nil {
		t.Fatal(err)
	}
	if checkWorkerReady(dir, owner.PID+1) == nil {
		t.Fatal("accepted different PID")
	}
	file := filepath.Join(dir, "ready")
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("ready permissions")
	}
	if err = invalidateWorkerReady(dir, owner); err != nil {
		t.Fatal(err)
	}
	if checkWorkerReady(dir, owner.PID) == nil {
		t.Fatal("ready survived stopping")
	}
	if err = invalidateWorkerReady(dir, owner); err != nil {
		t.Fatal("repeat invalidate", err)
	}
	if err = writeWorkerReady(dir); err != nil {
		t.Fatal(err)
	}
	if err = releaseJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if checkWorkerReady(dir, owner.PID) == nil {
		t.Fatal("stale ready survived release")
	}
}
