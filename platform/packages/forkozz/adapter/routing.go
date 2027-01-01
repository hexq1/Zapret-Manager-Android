package main

import (
	"fmt"
	"os/exec"
	"strings"
)

const routeTable = "23162"
const routePref = "8990"
const tunName = "zm-forkozz"

func ip(args ...string) (string, error) {
	out, err := exec.Command("/system/bin/ip", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("ip %s: %v: %s",
			strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func testRouteStart() error {
	if owned() == 0 {
		return fmt.Errorf("Forkozz is not running")
	}

	rules, err := ip("rule", "show")
	if err != nil {
		return err
	}

	for _, line := range strings.Split(rules, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), routePref+":") {
			return fmt.Errorf("routing priority occupied")
		}
	}

	routes, err := ip("route", "show", "table", routeTable)
	if err != nil && !strings.Contains(routes, "FIB table does not exist") {
		return err
	}

	if err == nil && strings.TrimSpace(routes) != "" {
		return fmt.Errorf("routing table occupied")
	}

	if _, err := ip("route", "add", "1.1.1.1/32",
		"dev", tunName, "table", routeTable); err != nil {
		return err
	}

	if _, err := ip("rule", "add", "pref", routePref,
		"to", "1.1.1.1/32", "uidrange", "2000-2000",
		"lookup", routeTable); err != nil {

		_, _ = ip("route", "del", "1.1.1.1/32",
			"dev", tunName, "table", routeTable)

		return err
	}

	return nil
}

func testRouteStop() {
	_, _ = ip("rule", "del", "pref", routePref,
		"to", "1.1.1.1/32", "uidrange", "2000-2000",
		"lookup", routeTable)

	_, _ = ip("route", "del", "1.1.1.1/32",
		"dev", tunName, "table", routeTable)
}
