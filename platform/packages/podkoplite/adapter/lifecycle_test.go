package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/podkop-net/podkop-experimental/src/backend/engine"
)

type lifeFixture struct {
	started, closed        int
	startError, closeError error
}

func (f *lifeFixture) Start() error              { f.started++; return f.startError }
func (f *lifeFixture) Close(time.Duration) error { f.closed++; return f.closeError }

func TestTUNLifecycleFailures(t *testing.T) {
	apps := []appID{{"org.example.client", 10001}}
	inv := func(context.Context) ([]appID, error) { return apps, nil }
	plan := &transportPlan{Config: []byte("{}"), IPv6: true}
	failure := errors.New("fixture failure")
	for _, phase := range []string{"build", "start", "rule", "cleanup", "close", "owner", "cancel"} {
		t.Run(phase, func(t *testing.T) {
			box := &lifeFixture{}
			if phase == "start" {
				box.startError = failure
			}
			added := 0
			blocked := phase == "cleanup"
			if phase == "close" {
				box.closeError = failure
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			service := tunService{build: func([]byte) (engineHandle, error) {
				if phase == "build" {
					return nil, failure
				}
				if phase == "cancel" {
					cancel()
				}
				return box, nil
			}, policy: uidPolicy{change: func(r uidRule, add bool) error {
				if add {
					if added == 1 && (phase == "rule" || phase == "cleanup") {
						return failure
					}
					added++
				} else if blocked {
					return failure
				}
				return nil
			}}}
			calls := 0
			current := func(c context.Context) ([]appID, error) {
				calls++
				if phase == "owner" && calls > 1 {
					return []appID{{"org.other", 10001}}, nil
				}
				return inv(c)
			}
			err := service.start(ctx, plan, apps, current)
			if phase == "close" {
				if err != nil {
					t.Fatal(err)
				}
				if service.stop() == nil || service.box == nil {
					t.Fatal("lost failed close")
				}
			} else if err == nil {
				t.Fatal("failed start accepted")
			}
			if phase == "cleanup" {
				if len(service.policy.owned) != 1 || service.box == nil || box.closed != 0 {
					t.Fatal("orphaned rule")
				}
				if service.start(ctx, plan, apps, inv) == nil {
					t.Fatal("overwrote live engine")
				}
			}
			if phase == "cancel" && box.started != 0 {
				t.Fatal("started cancelled engine")
			}
			blocked = false
			box.closeError = nil
			if service.stop() != nil || service.stop() != nil || service.box != nil || len(service.policy.owned) != 0 {
				t.Fatal("retry cleanup failed")
			}
		})
	}
}

func TestOriginalEngineLifecycle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer server.Close()
	apps := []appID{{"org.example.client", 10001}}
	var box *engine.Instance
	service := tunService{
		build: func(config []byte) (engineHandle, error) {
			var err error
			box, err = engine.Build(config)
			return box, err
		},
		policy: uidPolicy{change: func(uidRule, bool) error { return nil }},
	}
	defer service.stop()
	plan := &transportPlan{Config: []byte(`{"log":{"disabled":true},"outbounds":[{"type":"direct","tag":"direct"}]}`)}
	if err := service.start(t.Context(), plan, apps, func(context.Context) ([]appID, error) { return apps, nil }); err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		return box.Dial(ctx, "direct", address)
	}}}
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	client.CloseIdleConnections()
	if resp.StatusCode != 204 {
		t.Fatal(resp.StatusCode)
	}
	if service.stop() != nil || service.box != nil {
		t.Fatal("close")
	}
}
