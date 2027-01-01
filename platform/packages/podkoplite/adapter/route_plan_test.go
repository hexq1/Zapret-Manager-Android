package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
)

func TestOwnedRoutePlan(t *testing.T) {
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	for _, dual := range []bool{false, true} {
		plan, err := ownedRoutePlan(owner, 7, dual)
		expected := 11
		if dual {
			expected = 17
		}
		if err != nil || len(plan) != expected {
			t.Fatal("route plan", len(plan), err)
		}
		for n, r := range plan {
			if !r.valid(owner) {
				t.Fatal("invalid generated intent")
			}
			if r.Kind == "tun" && (n == 0 || plan[n-1].Kind != "unreachable" || r.Alias != tunOwnerAlias(owner)) {
				t.Fatal("missing fallback or TUN ownership")
			}
		}
	}
	if _, err = ownedRoutePlan(owner, 0, true); err == nil {
		t.Fatal("invalid TUN index")
	}
}
func TestRouteJournalLifecycle(t *testing.T) {
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := ownedRoutePlan(owner, 7, true)
	apps := []appID{{"org.example.client", 10001}}
	inventory := func(context.Context) ([]appID, error) { return apps, nil }
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal", true: "uncertain-route"}[fail], func(t *testing.T) {
			dir := t.TempDir()
			box := &lifeFixture{}
			kernel := map[routeIntent]bool{}
			blocked := fail
			failure := errors.New("route failure")
			service := tunService{journalDir: dir, routes: plan,
				build:  func([]byte) (engineHandle, error) { return box, nil },
				policy: uidPolicy{change: func(uidRule, bool) error { return nil }},
			}
			service.routeChange = func(r routeIntent, add bool) error {
				if add {
					if box.started != 1 {
						t.Fatal("route before engine")
					}
					if err := journalTransaction(dir, func(j *ownershipRecord) error {
						found := false
						for _, saved := range j.Routes {
							found = found || saved == r
						}
						if !found {
							t.Fatal("route before durable intent")
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					kernel[r] = true
					if fail && r.Kind == "tun" {
						return failure
					}
				} else {
					if blocked {
						return failure
					}
					delete(kernel, r)
				}
				return nil
			}
			err := service.start(t.Context(), &transportPlan{Config: []byte("{}")}, apps, inventory)
			if fail {
				if !errors.Is(err, failure) || service.box == nil || box.closed != 0 || len(kernel) == 0 {
					t.Fatal("lost uncertain route", err)
				}
				if releaseJournal(dir, owner) == nil {
					t.Fatal("released pending routes")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			blocked = false
			if err = service.stop(); err != nil {
				t.Fatal(err)
			}
			if len(kernel) != 0 || service.box != nil || service.owner != (processOwner{}) {
				t.Fatal("route cleanup leaked state")
			}
		})
	}
}
func TestRouteCleanupOrder(t *testing.T) {
	dir := t.TempDir()
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := ownedRoutePlan(owner, 7, false)
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if err = recordRouteIntent(dir, owner, plan[0]); err != nil {
		t.Fatal(err)
	}
	if recordRouteIntent(dir, owner, plan[0]) == nil {
		t.Fatal("duplicate route")
	}
	bad := plan[len(plan)-1]
	bad.Alias = "unrelated"
	if recordRouteIntent(dir, owner, bad) == nil {
		t.Fatal("foreign TUN alias")
	}
	rule := journalRule{10001, false}
	if err = recordIntent(dir, owner, rule); err != nil {
		t.Fatal(err)
	}
	if clearRouteIntents(dir, owner, false, func(routeIntent) error { t.Fatal("route removed before UID"); return nil }) == nil {
		t.Fatal("ignored UID rules")
	}
	if err = forgetIntent(dir, owner, rule); err != nil {
		t.Fatal(err)
	}
	if err = clearRouteIntents(dir, owner, false, func(routeIntent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = releaseJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
}

func TestRouteCrashWriter(t *testing.T) {
	dir := os.Getenv("ZM_ROUTE_CHILD")
	if dir == "" {
		t.Skip("subprocess fixture")
	}
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	plan, _ := ownedRoutePlan(owner, 7, false)
	if err = recordRouteIntent(dir, owner, plan[0]); err != nil {
		t.Fatal(err)
	}
	if err = recordIntent(dir, owner, journalRule{10001, false}); err != nil {
		t.Fatal(err)
	}
}
func TestRouteCrashRecovery(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "-test.run=^TestRouteCrashWriter$")
	child.Env = append(os.Environ(), "ZM_ROUTE_CHILD="+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("writer: %v %s", err, out)
	}
	if clearRouteIntents(dir, processOwner{}, true, func(routeIntent) error { t.Fatal("route before UID recovery"); return nil }) == nil {
		t.Fatal("recovery order")
	}
	if err = recoverIntents(dir, func(journalRule) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner == (processOwner{}) || len(j.Routes) != 1 {
			t.Fatal("UID recovery released pending routes")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("fixture failure")
	if !errors.Is(clearRouteIntents(dir, processOwner{}, true, func(routeIntent) error { return failure }), failure) {
		t.Fatal("failed removal not retained")
	}
	removed := 0
	if err = clearRouteIntents(dir, processOwner{}, true, func(routeIntent) error { removed++; return nil }); err != nil || removed != 1 {
		t.Fatal("route retry", err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != (processOwner{}) || len(j.Routes) != 0 || len(j.Rules) != 0 {
			t.Fatal("leaked recovered ownership")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
