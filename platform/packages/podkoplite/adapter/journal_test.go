package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestJournalCrashWriter(t *testing.T) {
	dir := os.Getenv("ZM_JOURNAL_CHILD")
	if dir == "" {
		t.Skip("subprocess fixture")
	}
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []journalRule{{10001, false}, {10001, true}} {
		if err = recordIntent(dir, owner, rule); err != nil {
			t.Fatal(err)
		}
	}
}
func TestOwnershipIdentity(t *testing.T) {
	own, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	alive, err := own.alive()
	if err != nil || !alive {
		t.Fatal("own process")
	}
	own.Start++
	if live, err := own.alive(); err != nil || live {
		t.Fatal("reused PID accepted")
	}
	own, err = inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = recordIntent(dir, own, journalRule{10001, false}); err != nil {
		t.Fatal(err)
	}
	if recoverIntents(dir, func(journalRule) error { t.Fatal("touched live owner"); return nil }) == nil {
		t.Fatal("live recovery accepted")
	}
	if recordIntent(dir, own, journalRule{10001, false}) == nil {
		t.Fatal("duplicate intent")
	}
	own.Start++
	if recordIntent(dir, own, journalRule{10002, false}) == nil {
		t.Fatal("forged identity")
	}
}

func TestJournalRecovery(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "-test.run=^TestJournalCrashWriter$")
	child.Env = append(os.Environ(), "ZM_JOURNAL_CHILD="+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("writer failed: %v %s", err, out)
	}
	file := filepath.Join(dir, "ownership.json")
	stat, err := os.Stat(file)
	if err != nil || stat.Mode().Perm() != 0600 {
		t.Fatal("journal permissions")
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("fixture failure")
	removed := []journalRule{}
	err = recoverIntents(dir, func(rule journalRule) error {
		if !rule.IPv6 {
			return failure
		}
		removed = append(removed, rule)
		return nil
	})
	if !errors.Is(err, failure) || len(removed) != 1 || !removed[0].IPv6 {
		t.Fatal("partial recovery", err)
	}
	after, err := os.ReadFile(file)
	if err != nil || string(before) == string(after) {
		t.Fatal("successful removal not persisted")
	}
	removed = nil
	if err = recoverIntents(dir, func(rule journalRule) error { removed = append(removed, rule); return nil }); err != nil || len(removed) != 1 || removed[0].IPv6 {
		t.Fatal("retry", err)
	}
	if err = recoverIntents(dir, func(journalRule) error { t.Fatal("duplicate removal"); return nil }); err != nil {
		t.Fatal(err)
	}
}
func TestJournalMalformed(t *testing.T) {
	for _, raw := range []string{`{"Schema":1}` + strings.Repeat(" ", 65536), "{}", "{", `{"Schema":1,"Rules":[{"UID":10001}]}`, `{"Schema":2}`, `{"Schema":1,"Extra":"x"}`, `{"Schema":1}{}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "ownership.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if recoverIntents(dir, func(journalRule) error { t.Fatal("invalid journal used"); return nil }) == nil {
			t.Fatal("malformed journal accepted", raw)
		}
		now, err := os.ReadFile(path)
		if err != nil || string(now) != raw {
			t.Fatal("invalid journal overwritten")
		}
	}
}

func TestJournalOrderAndContainment(t *testing.T) {
	dir := t.TempDir()
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	rule := journalRule{10001, false}
	if err = recordIntent(dir, owner, rule); err != nil {
		t.Fatal(err)
	}
	if releaseJournal(dir, owner) == nil {
		t.Fatal("released before rules")
	}
	if err = forgetIntent(dir, owner, rule); err != nil {
		t.Fatal(err)
	}
	if err = forgetIntent(dir, owner, rule); err != nil {
		t.Fatal("idempotent forget", err)
	}
	if recoverIntents(dir, func(journalRule) error { return nil }) == nil {
		t.Fatal("released live engine with no rules")
	}
	if err = releaseJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if err = recoverIntents(dir, func(journalRule) error { t.Fatal("unexpected removal"); return nil }); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "other")
	raw := []byte(`{"Schema":1}`)
	if err = os.WriteFile(outside, raw, 0600); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err = os.Symlink(outside, filepath.Join(target, "ownership.json")); err != nil {
		t.Fatal(err)
	}
	if recordIntent(target, owner, rule) == nil {
		t.Fatal("followed external symlink")
	}
	after, err := os.ReadFile(outside)
	if err != nil || string(after) != string(raw) {
		t.Fatal("external file changed")
	}
}

func TestJournalConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	for _, uid := range []int{10001, 10002} {
		go func(uid int) { done <- recordIntent(dir, owner, journalRule{uid, false}) }(uid)
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if len(j.Rules) != 2 {
			t.Fatal("lost intent")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
