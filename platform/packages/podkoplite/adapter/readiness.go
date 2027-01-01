package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
)

// Readiness belongs to one exact process and its currently claimed journal.
// A stale ready file remains invalid across stop, crash and PID reuse.
type workerReadiness struct {
	Schema int
	Owner  processOwner
}

func writeWorkerReady(dir string) error {
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		return err
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner {
			return errors.New("worker does not own journal")
		}
		data, err := json.Marshal(workerReadiness{1, owner})
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		if err = root.Remove("ready.next"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		file, err := root.OpenFile("ready.next", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if _, err = file.Write(data); err == nil {
			err = file.Sync()
		}
		err = errors.Join(err, file.Close())
		if err != nil {
			return err
		}
		if err = root.Rename("ready.next", "ready"); err != nil {
			return err
		}
		directory, err := root.Open(".")
		if err != nil {
			return err
		}
		return errors.Join(directory.Sync(), directory.Close())
	})
}
func checkWorkerReady(dir string, pid int) error {
	return journalTransaction(dir, func(j *ownershipRecord) error {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		file, err := root.Open("ready")
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(file, 4097))
		file.Close()
		if err != nil || len(raw) > 4096 {
			return errors.New("invalid worker readiness")
		}
		var ready workerReadiness
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&ready); err != nil {
			return errors.New("invalid worker readiness")
		}
		var extra any
		if dec.Decode(&extra) != io.EOF || ready.Schema != 1 || !ready.Owner.valid() || ready.Owner != j.Owner || ready.Owner.PID != pid {
			return errors.New("worker readiness owner mismatch")
		}
		alive, err := ready.Owner.alive()
		if err != nil {
			return err
		}
		if !alive {
			return errors.New("worker is not alive")
		}
		return nil
	})
}

// Invalidate before any policy is removed, while the journal still proves
// this process owns the service. Missing readiness is already stopped.
func invalidateWorkerReady(dir string, owner processOwner) error {
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner {
		return errors.New("invalid readiness owner")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner {
			return errors.New("readiness ownership changed")
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		if err = root.Remove("ready"); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		directory, err := root.Open(".")
		if err != nil {
			return err
		}
		return errors.Join(directory.Sync(), directory.Close())
	})
}
