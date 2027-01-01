package main

import (
	"errors"
	"os"
)

func recordRouteIntent(dir string, owner processOwner, r routeIntent) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner || !r.valid(owner) {
		return errors.New("invalid route intent owner")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner {
			return errors.New("route journal ownership changed")
		}
		if len(j.Routes) >= 64 {
			return errors.New("route journal full")
		}
		for _, old := range j.Routes {
			if old == r {
				return errors.New("duplicate route intent")
			}
		}
		j.Routes = append(j.Routes, r)
		return nil
	})
}

// Rules must be removed before routes. Dead-owner recovery uses the same
// persisted intents and refuses live owners or an unreadable process identity.
func clearRouteIntents(dir string, owner processOwner, recovery bool, remove func(routeIntent) error) error {
	if !recovery {
		current, err := inspectOwner(os.Getpid())
		if err != nil || current != owner {
			return errors.New("invalid live route owner")
		}
	}
	for {
		remaining := false
		err := journalTransaction(dir, func(j *ownershipRecord) error {
			if len(j.Rules) != 0 {
				return errors.New("UID rules remain before route cleanup")
			}
			if recovery {
				if j.Owner != (processOwner{}) {
					alive, err := j.Owner.alive()
					if err != nil {
						return err
					}
					if alive {
						return errors.New("route owner is alive")
					}
				}
			} else if j.Owner != owner {
				return errors.New("route ownership changed")
			}
			if len(j.Routes) > 0 {
				if remove == nil {
					return errors.New("missing route remover")
				}
				r := j.Routes[len(j.Routes)-1]
				if err := remove(r); err != nil {
					return err
				}
				j.Routes = j.Routes[:len(j.Routes)-1]
			}
			remaining = len(j.Routes) > 0
			if recovery && !remaining && j.Tun == nil {
				j.Owner = processOwner{}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if !remaining {
			return nil
		}
	}
}
