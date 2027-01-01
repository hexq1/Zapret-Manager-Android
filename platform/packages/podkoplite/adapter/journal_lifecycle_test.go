package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
)

func TestJournalLifecycle(t *testing.T) {
	apps := []appID{{"org.example.client", 10001}}
	inventory := func(context.Context) ([]appID, error) { return apps, nil }
	plan := &transportPlan{Config: []byte("{}"), IPv6: true}
	failure := errors.New("fixture failure")
	for _, phase := range []string{"normal", "uncertain-add", "remove", "close", "build"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			box := &lifeFixture{}
			kernel := map[uidRule]bool{}
			blocked := phase == "remove" || phase == "uncertain-add"
			uncertain := phase == "uncertain-add"
			service := tunService{journalDir: dir, build: func([]byte) (engineHandle, error) {
				if phase == "build" {
					return nil, failure
				}
				return box, nil
			}}
			service.policy.change = func(rule uidRule, add bool) error {
				if add {
					// Assert the intent is already committed before touching the fake kernel.
					if err := journalTransaction(dir, func(j *ownershipRecord) error {
						found := false
						for _, r := range j.Rules {
							found = found || r == (journalRule{rule.uid, rule.ipv6})
						}
						if !found {
							t.Fatal("kernel change preceded journal")
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					kernel[rule] = true
					if uncertain && rule.ipv6 {
						return failure
					}
				} else {
					if blocked {
						return failure
					}
					delete(kernel, rule) // deletion must be idempotent after ambiguous results
				}
				return nil
			}
			err := service.start(t.Context(), plan, apps, inventory)
			if phase == "build" {
				if !errors.Is(err, failure) || service.owner != (processOwner{}) {
					t.Fatal("build cleanup", err)
				}
				return
			}
			if phase == "uncertain-add" {
				if !errors.Is(err, failure) || len(kernel) != 2 || box.closed != 0 {
					t.Fatal("uncertain add lost ownership", err)
				}
				// The failed addition isn't in policy.owned; stop must use the journal.
				if len(service.policy.owned) != 1 {
					t.Fatal("fixture didn't leave uncertain rule")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			other := tunService{journalDir: dir, build: service.build, policy: uidPolicy{change: service.policy.change}}
			if other.start(t.Context(), plan, apps, inventory) == nil {
				t.Fatal("second service claimed journal")
			}
			if phase == "close" {
				box.closeError = failure
			}
			err = service.stop()
			if blocked || phase == "close" {
				if !errors.Is(err, failure) || service.owner == (processOwner{}) || service.box == nil {
					t.Fatal("failed stop released owner")
				}
				if blocked && box.closed != 0 {
					t.Fatal("closed engine before rules")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			blocked = false
			box.closeError = nil
			if err = service.stop(); err != nil {
				t.Fatal(err)
			}
			if len(kernel) != 0 || service.box != nil || service.owner != (processOwner{}) {
				t.Fatal("retry leaked resources")
			}
			if err = service.stop(); err != nil {
				t.Fatal("repeated stop", err)
			}
			uncertain = false
			if err = service.start(t.Context(), plan, apps, inventory); err != nil {
				t.Fatal("clean restart", err)
			}
			blocked = false
			if err = service.stop(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOriginalEngineBuildFailure(t *testing.T) {
	service := tunService{journalDir: t.TempDir(), policy: uidPolicy{change: func(uidRule, bool) error {
		t.Fatal("rule change for invalid configuration")
		return nil
	}}}
	apps := []appID{{"org.example.client", 10001}}
	err := service.start(t.Context(), &transportPlan{Config: []byte("{")}, apps, func(context.Context) ([]appID, error) { return apps, nil })
	if err == nil || service.box != nil || service.owner != (processOwner{}) {
		t.Fatal("invalid original engine retained a typed nil handle")
	}
	if err = service.stop(); err != nil {
		t.Fatal(err)
	}
}

func TestOriginalEngineStartFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	config := fmt.Sprintf(`{"log":{"disabled":true},"inbounds":[{"type":"socks","tag":"occupied","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"direct"}]}`, port)
	service := tunService{journalDir: t.TempDir(), policy: uidPolicy{change: func(uidRule, bool) error { t.Fatal("rules installed before failed Start"); return nil }}}
	apps := []appID{{"org.example.client", 10001}}
	err = service.start(t.Context(), &transportPlan{Config: []byte(config)}, apps, func(context.Context) ([]appID, error) { return apps, nil })
	if err == nil {
		t.Fatal("occupied port accepted")
	}
	if service.stop() != nil || service.box != nil || service.owner != (processOwner{}) {
		t.Fatal("failed original Start retained resources")
	}
}
