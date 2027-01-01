package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"syscall"
)

type journalRule struct {
	UID  int
	IPv6 bool
}
type ownershipRecord struct {
	Tun    *tunIntent `json:",omitempty"`
	Schema int
	Owner  processOwner
	Rules  []journalRule
	Routes []routeIntent `json:",omitempty"`
}

// Contains only process identity and exact UID intents. Never configuration,
// subscription links or shell commands. Each intent reaches disk before use.
func journalTransaction(dir string, action func(*ownershipRecord) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	lock, err := root.OpenFile("ownership.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	record := ownershipRecord{Schema: 1}
	file, err := root.Open("ownership.json")
	if err == nil {
		record = ownershipRecord{}
		raw, readErr := io.ReadAll(io.LimitReader(file, 65537))
		if readErr != nil || len(raw) > 65536 {
			file.Close()
			return errors.New("ownership journal exceeds limit")
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		err = dec.Decode(&record)
		if err == nil {
			var extra any
			if dec.Decode(&extra) != io.EOF {
				err = errors.New("trailing journal data")
			}
		}
		file.Close()
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if record.Schema != 1 || len(record.Rules) > 2048 || len(record.Routes) > 64 {
		return errors.New("invalid ownership journal")
	}
	if (len(record.Rules) > 0 || len(record.Routes) > 0 || record.Tun != nil) && record.Owner == (processOwner{}) {
		return errors.New("rules without owner")
	}
	if record.Owner != (processOwner{}) && !record.Owner.valid() {
		return errors.New("invalid journal owner")
	}
	if record.Tun != nil && !record.Tun.valid(record.Owner) {
		return errors.New("invalid journal TUN")
	}
	seen := map[journalRule]bool{}
	for _, r := range record.Rules {
		if r.UID < 10000 || r.UID > 19999 || seen[r] {
			return errors.New("invalid journal rule")
		}
		seen[r] = true
	}
	seenRoutes := map[routeIntent]bool{}
	for _, r := range record.Routes {
		if !r.valid(record.Owner) || seenRoutes[r] {
			return errors.New("invalid journal route")
		}
		seenRoutes[r] = true
	}
	before, _ := json.Marshal(record)
	actionErr := action(&record)
	after, err := json.Marshal(record)
	if err != nil {
		return errors.Join(actionErr, err)
	}
	if string(before) == string(after) {
		return actionErr
	}
	// OpenRoot prevents a pre-existing symlink from escaping the private directory.
	if err = root.Remove("ownership.next"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(actionErr, err)
	}
	next, err := root.OpenFile("ownership.next", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.Join(actionErr, err)
	}
	if _, err = next.Write(after); err == nil {
		err = next.Sync()
	}
	err = errors.Join(err, next.Close())
	if err == nil {
		err = root.Rename("ownership.next", "ownership.json")
	}
	if err != nil {
		return errors.Join(actionErr, err)
	}
	directory, err := root.Open(".")
	if err == nil {
		err = errors.Join(directory.Sync(), directory.Close())
	}
	return errors.Join(actionErr, err)
}

func recordIntent(dir string, owner processOwner, r journalRule) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || owner != current {
		return errors.New("journal owner is not this process")
	}
	if r.UID < 10000 || r.UID > 19999 {
		return errors.New("invalid UID intent")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != (processOwner{}) && j.Owner != owner {
			return errors.New("previous ownership requires recovery")
		}
		for _, old := range j.Rules {
			if old == r {
				return errors.New("duplicate UID intent")
			}
		}
		if len(j.Rules) >= 2048 {
			return errors.New("ownership journal full")
		}
		j.Owner = owner
		j.Rules = append(j.Rules, r)
		return nil
	})
}

// Recovery persists each successful removal separately. A failure keeps its
// intent for retry and never guesses whether the original add reached kernel.
func recoverIntents(dir string, remove func(journalRule) error) error {
	if remove == nil {
		return errors.New("missing rule remover")
	}
	for {
		remaining := false
		err := journalTransaction(dir, func(j *ownershipRecord) error {
			if j.Owner != (processOwner{}) {
				alive, err := j.Owner.alive()
				if err != nil {
					return err
				}
				if alive {
					return errors.New("journal process is still alive")
				}
			}
			if len(j.Rules) > 0 {
				r := j.Rules[len(j.Rules)-1]
				if err := remove(r); err != nil {
					return err
				}
				j.Rules = j.Rules[:len(j.Rules)-1]
			}
			remaining = len(j.Rules) > 0
			if !remaining && len(j.Routes) == 0 && j.Tun == nil {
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

// Called only after the external rule remover confirms success. Keep process
// ownership even with zero rules until the engine itself has closed.
func forgetIntent(dir string, owner processOwner, r journalRule) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner {
		return errors.New("journal owner is not this process")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner {
			return errors.New("journal ownership changed")
		}
		for n, old := range j.Rules {
			if old == r {
				j.Rules = append(j.Rules[:n], j.Rules[n+1:]...)
				break
			}
		}
		return nil
	})
}
func releaseJournal(dir string, owner processOwner) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner {
		return errors.New("journal owner is not this process")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner || len(j.Rules) != 0 || len(j.Routes) != 0 || j.Tun != nil {
			return errors.New("journal still has owned resources")
		}
		j.Owner = processOwner{}
		return nil
	})
}

// Claim before building the engine, including the interval with no UID rules.
func claimJournal(dir string, owner processOwner) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner {
		return errors.New("journal owner is not this process")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != (processOwner{}) || len(j.Rules) != 0 || len(j.Routes) != 0 || j.Tun != nil {
			return errors.New("previous ownership requires recovery")
		}
		j.Owner = owner
		return nil
	})
}

// Normal stop uses the same durable intents as recovery, including uncertain
// additions. Unlike recovery, only this exact live owner may perform the stop.
func clearOwnedIntents(dir string, owner processOwner, remove func(journalRule) error) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner || remove == nil {
		return errors.New("invalid live journal owner")
	}
	for {
		remaining := false
		err = journalTransaction(dir, func(j *ownershipRecord) error {
			if j.Owner != owner {
				return errors.New("journal ownership changed")
			}
			if len(j.Rules) > 0 {
				rule := j.Rules[len(j.Rules)-1]
				if err := remove(rule); err != nil {
					return err
				}
				j.Rules = j.Rules[:len(j.Rules)-1]
			}
			remaining = len(j.Rules) > 0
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
