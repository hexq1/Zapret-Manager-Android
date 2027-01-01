package main

import (
	"fmt"
	"os"
)

func start() {
	policy, err := loadPolicy()
	check(err)

	check(verifyApps(policy))
	if owned() != 0 {
		if _, err := os.Stat(routeJournalPath()); err == nil {
			return
		}
	}

	s, err := readSection(data, "")
	check(err)
	policy.Kill = s.G.Kill
	recovering := policy.Kill && guardActive()
	if !recovering {
		check(managedRouteStop())
	}
	startEngine()
	if recovering {
		if err := tunnelFilters(false); err != nil {
			stopEngine()
			check(err)
		}
		if err := restoreTun(policy); err != nil {
			stopEngine()
			check(err)
		}
		_, _ = upstream(data, nil, "grpkeep")
		return
	}

	if err := managedRouteStart(policy); err != nil {
		stopEngine()
		panic(fmt.Errorf("Ошибка маршрутизации: %w", err))
	}
	_, _ = upstream(data, nil, "grpkeep")
}

func stop() {
	err := managedRouteStop()
	stopEngine()
	check(err)
}
