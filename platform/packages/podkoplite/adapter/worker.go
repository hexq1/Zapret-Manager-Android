package main

import (
	"context"
	"errors"
	"time"
)

// Called inside a separately launched service process. The platform launcher
// will own PID/starttime and translate its stop request to context cancellation.
func runTUNWorker(ctx context.Context, s *tunService, plan *transportPlan, apps []appID, inventory func(context.Context) ([]appID, error), ready func() error) error {
	if s == nil || s.journalDir == "" || ready == nil {
		return errors.New("worker requires persistent ownership and readiness")
	}
	if s.box != nil || s.owner != (processOwner{}) || len(s.policy.owned) > 0 {
		return errors.New("worker requires a fresh service")
	}
	err := s.start(ctx, plan, apps, inventory)
	if err == nil {
		if err = ctx.Err(); err == nil {
			err = ready()
			if err == nil {
				<-ctx.Done()
			}
		}
	}
	// Never exit while a failed rule removal could still feed this engine.
	// SIGKILL remains recoverable through the durable journal.
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if stopErr := s.stop(); stopErr == nil {
			return err
		}
		<-ticker.C
	}
}
