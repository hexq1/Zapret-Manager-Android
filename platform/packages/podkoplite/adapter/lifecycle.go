package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/podkop-net/podkop-experimental/src/backend/engine"
)

type engineHandle interface {
	Start() error
	Close(time.Duration) error
}

// Orchestration for the future TUN service. No Android route executor is
// registered yet, and the package's public start remains disabled.
type tunService struct {
	tunLinks    *tunNetwork
	ownTun      bool
	routes      []routeIntent
	routeChange func(routeIntent, bool) error
	closeStuck  bool
	journalDir  string
	owner       processOwner
	box         engineHandle
	policy      uidPolicy
	build       func([]byte) (engineHandle, error)
}

func originalEngine(config []byte) (engineHandle, error) {
	box, err := engine.Build(config)
	if err != nil {
		return nil, err
	}
	return box, nil
}

func (s *tunService) stop() error {
	// Retain the engine if a rule could still deliver traffic to its TUN.
	if s.owner != (processOwner{}) {
		if err := invalidateWorkerReady(s.journalDir, s.owner); err != nil {
			return err
		}
		if err := clearOwnedIntents(s.journalDir, s.owner, func(r journalRule) error {
			return s.policy.change(uidRule{r.UID, r.IPv6}, false)
		}); err != nil {
			return err
		}
		if err := clearRouteIntents(s.journalDir, s.owner, false, func(r routeIntent) error {
			if s.routeChange == nil {
				return errors.New("missing route executor")
			}
			return s.routeChange(r, false)
		}); err != nil {
			return err
		}
		s.policy.owned = nil
	} else if err := s.policy.clear(); err != nil {
		return err
	}
	if s.box != nil {
		if s.closeStuck {
			return engine.ErrStuck
		}
		if err := s.box.Close(time.Second); err != nil {
			if errors.Is(err, engine.ErrStuck) {
				s.closeStuck = true
			}
			return err
		}
		s.box = nil
	}
	if s.owner != (processOwner{}) {
		if err := s.tunNetwork().release(s.journalDir, s.owner, false); err != nil {
			return err
		}
		if err := releaseJournal(s.journalDir, s.owner); err != nil {
			return err
		}
		s.owner = processOwner{}
	}
	return nil
}

func (s *tunService) start(ctx context.Context, plan *transportPlan, selection []appID, inventory func(context.Context) ([]appID, error)) error {
	if s.box != nil || len(s.policy.owned) != 0 || s.owner != (processOwner{}) {
		return errors.New("Остались ресурсы предыдущего запуска")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if plan == nil || len(plan.Config) == 0 || s.policy.change == nil || inventory == nil {
		return incompatible
	}
	catalog, err := inventory(ctx)
	if err != nil {
		return err
	}
	if _, err = selectedUIDs(catalog, selection); err != nil {
		return err
	}
	if s.journalDir != "" {
		owner, err := inspectOwner(os.Getpid())
		if err != nil {
			return err
		}
		if err = claimJournal(s.journalDir, owner); err != nil {
			return err
		}
		s.owner = owner
	}
	if s.ownTun {
		if s.owner == (processOwner{}) {
			return errors.New("TUN requires persistent ownership")
		}
		if err = s.tunNetwork().prepare(s.journalDir, s.owner); err != nil {
			return errors.Join(err, s.stop())
		}
	}
	build := s.build
	if build == nil {
		build = originalEngine
	}
	s.box, err = build(plan.Config)
	if err != nil {
		return errors.Join(err, s.stop())
	}
	if s.box == nil {
		return errors.Join(incompatible, s.stop())
	}
	if err = ctx.Err(); err != nil {
		return errors.Join(err, s.stop())
	}
	if err = s.box.Start(); err != nil {
		return errors.Join(err, s.stop())
	}
	if err = ctx.Err(); err != nil {
		return errors.Join(err, s.stop())
	}
	if s.ownTun {
		index, err := s.tunNetwork().confirm(s.journalDir, s.owner)
		if err != nil {
			return errors.Join(err, s.stop())
		}
		if s.routeChange != nil {
			s.routes, err = ownedRoutePlan(s.owner, index, plan.IPv6)
			if err != nil {
				return errors.Join(err, s.stop())
			}
		}
	}
	for _, r := range s.routes {
		if err = ctx.Err(); err != nil {
			return errors.Join(err, s.stop())
		}
		if s.owner == (processOwner{}) || s.routeChange == nil {
			return errors.Join(errors.New("routes require persistent ownership and executor"), s.stop())
		}
		if err = recordRouteIntent(s.journalDir, s.owner, r); err != nil {
			return errors.Join(err, s.stop())
		}
		if err = s.routeChange(r, true); err != nil {
			return errors.Join(err, s.stop())
		}
	}
	// Revalidate ownership after engine startup and after installing all rules.
	policy := s.policy
	if s.owner != (processOwner{}) {
		policy.change = func(rule uidRule, add bool) error {
			intent := journalRule{rule.uid, rule.ipv6}
			if add {
				if err := recordIntent(s.journalDir, s.owner, intent); err != nil {
					return err
				}
				return s.policy.change(rule, true)
			}
			if err := s.policy.change(rule, false); err != nil {
				return err
			}
			return forgetIntent(s.journalDir, s.owner, intent)
		}
	}
	err = policy.install(ctx, selection, plan.IPv6, inventory)
	s.policy.owned = policy.owned
	if err != nil {
		return errors.Join(err, s.stop())
	}
	return nil
}

func (s *tunService) tunNetwork() tunNetwork {
	if s.tunLinks != nil {
		return *s.tunLinks
	}
	return kernelTunNetwork()
}
