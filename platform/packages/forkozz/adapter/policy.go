package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

type RoutePolicy struct {
	Kill bool  `json:"-"`
	UIDs []int `json:"uids"`
}

func validatePolicy(p RoutePolicy) error {
	if len(p.UIDs) == 0 || len(p.UIDs) > 1024 {
		return fmt.Errorf("invalid UID count")
	}

	seen := map[int]bool{}

	for _, uid := range p.UIDs {
		if uid != 2000 && (uid < 10000 || uid > 19999) {
			return fmt.Errorf("unsupported UID: %d", uid)
		}
		if seen[uid] {
			return fmt.Errorf("duplicate UID: %d", uid)
		}
		seen[uid] = true
	}

	return nil
}

func loadPolicy() (RoutePolicy, error) {
	var p RoutePolicy

	b, err := os.ReadFile(filepath.Join(data, "routing.json"))
	if err != nil {
		return p, err
	}

	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}

	if err := validatePolicy(p); err != nil {
		return p, err
	}

	sort.Ints(p.UIDs)
	return p, nil
}

func uidRange(uid int) string {
	s := strconv.Itoa(uid)
	return s + "-" + s
}

func writePrivateJSON(path string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return writePrivateBytes(path, b)
}

func writePrivateBytes(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".state-")
	if err != nil {
		return err
	}

	defer os.Remove(f.Name())
	defer f.Close()

	if _, err := f.Write(b); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(f.Name(), path)
}
