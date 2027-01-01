package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

var localNetworks = []string{
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"224.0.0.0/4",
	"240.0.0.0/4",
}

type RouteOperation struct {
	Add []string `json:"add"`
	Del []string `json:"del"`
}

type RouteJournal struct {
	Filters bool             `json:"filters,omitempty"`
	Guard   bool             `json:"guard,omitempty"`
	Boot    string           `json:"boot"`
	Ops     []RouteOperation `json:"ops"`
}

func bootID() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b)), err
}

func routeJournalPath() string {
	return filepath.Join(data, "routes-owned.json")
}

func routeOperations(p RoutePolicy) []RouteOperation {
	var ops []RouteOperation
	for _, af := range []string{"-4", "-6"} {
		networks := localNetworks
		if af == "-6" {
			if len(p.UIDs) == 1 && p.UIDs[0] == 2000 {
				continue
			}
			networks = []string{"::1/128", "fe80::/10", "fc00::/7", "ff00::/8"}
		}
		add := func(kind string, args ...string) {
			ops = append(ops, RouteOperation{append([]string{af, kind, "add"}, args...), append([]string{af, kind, "del"}, args...)})
		}
		for _, network := range networks {
			add("route", "throw", network, "table", routeTable)
		}
		if p.Kill {
			add("route", "unreachable", "default", "metric", "32000", "table", routeTable)
		}
		add("route", "default", "dev", tunName, "table", routeTable)
		for _, uid := range p.UIDs {
			if uid == 2000 {
				if af == "-4" {
					add("rule", "pref", routePref, "to", "192.0.2.77/32", "uidrange", uidRange(uid), "lookup", routeTable)
				}
				continue
			}
			add("rule", "pref", routePref, "uidrange", uidRange(uid), "lookup", routeTable)
		}
	}
	return ops
}

func currentGuard() *RouteJournal {
	var j RouteJournal
	b, e := os.ReadFile(routeJournalPath())
	boot, err := bootID()
	if err != nil || e != nil || json.Unmarshal(b, &j) != nil || j.Boot != boot || !j.Guard {
		return nil
	}
	return &j
}

func guardActive() bool { return currentGuard() != nil }

// When TUN disappears Linux removes its device routes. Keep the UID rules
// and unreachable routes in place across crashes until the new TUN is ready.
func restoreTun(p RoutePolicy) error {
	j := currentGuard()
	if j == nil || !reflect.DeepEqual(j.Ops, routeOperations(p)) {
		return fmt.Errorf("Изменился выбор приложений. Остановите Forkozz и запустите снова")
	}
	for _, op := range j.Ops {
		if len(op.Add) > 5 && op.Add[1] == "route" && op.Add[4] == "dev" && op.Add[5] == tunName {
			if _, err := ip(op.Add...); err != nil {
				return err
			}
		}
	}
	return nil
}

func managedRouteStop() error {
	path := routeJournalPath()

	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}

	var j RouteJournal
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}

	boot, err := bootID()
	if err != nil {
		return err
	}

	if j.Boot != boot {
		return os.Remove(path)
	}

	for len(j.Ops) > 0 {
		i := len(j.Ops) - 1
		out, err := ip(j.Ops[i].Del...)

		if err != nil &&
			!strings.Contains(out, "No such process") &&
			!strings.Contains(out, "No such file or directory") &&
			!strings.Contains(out, "Cannot find device") &&
			!strings.Contains(out, "FIB table does not exist") {
			return err
		}

		j.Ops = j.Ops[:i]
		if err := writePrivateJSON(path, j); err != nil {
			return err
		}
	}

	if j.Filters {
		if err := tunnelFilters(true); err != nil {
			return err
		}
	}
	return os.Remove(path)
}

func managedRouteStart(p RoutePolicy) error {
	if err := validatePolicy(p); err != nil {
		return err
	}
	if owned() == 0 {
		return fmt.Errorf("Forkozz is not running")
	}

	if err := managedRouteStop(); err != nil {
		return err
	}

	for _, af := range []string{"-4", "-6"} {
		rules, err := ip(af, "rule", "show")
		if err != nil {
			return err
		}

		for _, line := range strings.Split(rules, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), routePref+":") {
				return fmt.Errorf("routing priority occupied")
			}
		}

		routes, err := ip(af, "route", "show", "table", routeTable)
		if err != nil && !strings.Contains(routes, "FIB table does not exist") {
			return err
		}
		if err == nil && strings.TrimSpace(routes) != "" {
			return fmt.Errorf("routing table occupied")
		}

	}
	boot, err := bootID()
	if err != nil {
		return err
	}
	j := RouteJournal{Boot: boot}
	path := routeJournalPath()

	j.Filters = true
	if err := writePrivateJSON(path, j); err != nil {
		return err
	}
	if err := tunnelFilters(false); err != nil {
		_ = managedRouteStop()
		return err
	}
	for _, op := range routeOperations(p) {
		j.Ops = append(j.Ops, op)

		if err := writePrivateJSON(path, j); err != nil {
			_ = managedRouteStop()
			return err
		}

		if _, err := ip(op.Add...); err != nil {
			j.Ops = j.Ops[:len(j.Ops)-1]

			if saveErr := writePrivateJSON(path, j); saveErr != nil {
				return fmt.Errorf("%v; journal: %v", err, saveErr)
			}
			if cleanupErr := managedRouteStop(); cleanupErr != nil {
				return fmt.Errorf("%v; cleanup: %v", err, cleanupErr)
			}
			return err
		}
	}

	if p.Kill {
		j.Guard = true
		if err := writePrivateJSON(path, j); err != nil {
			_ = managedRouteStop()
			return err
		}
	}
	return nil
}
