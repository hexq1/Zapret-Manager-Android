package main

import (
	"context"
	"encoding/json"
	"errors"

	"zm/androidapps"

	"github.com/podkop-net/podkop-experimental/src/backend/plan"
)

type appID = androidapps.ID

var badCatalog = androidapps.ErrCatalog
var changedApps = androidapps.ErrSelection

func eligibleApps(all, third []byte) ([]appID, error) { return androidapps.Eligible(all, third) }
func ownerApps(ctx context.Context) ([]appID, error)  { return androidapps.List(ctx) }

func selectedUIDs(catalog, selection []appID) ([]int, error) {
	return androidapps.Selection(catalog, selection)
}

func (s *session) appRPC(ctx context.Context, method string, args []string, catalog []appID) object {
	failure := func(err error) object { return object{"error": err.Error()} }
	if method == "pl_apps" && len(args) == 0 {
		_, e := selectedUIDs(catalog, s.saved.Apps)
		return object{"apps": catalog, "selected": s.saved.Apps, "stale": len(s.saved.Apps) > 0 && e != nil}
	}
	if method == "pl_apps_clear" && len(args) == 0 {
		s.saved.Apps = nil
	} else if method == "pl_apps_save" && len(args) == 1 {
		var selection []appID
		if json.Unmarshal([]byte(args[0]), &selection) != nil {
			return failure(changedApps)
		}
		if _, e := selectedUIDs(catalog, selection); e != nil {
			return failure(e)
		}
		s.saved.Apps = selection
	} else if method == "pl_apps_check" && len(args) == 0 {
		if _, e := selectedUIDs(catalog, s.saved.Apps); e != nil {
			return failure(e)
		}
		if len(s.saved.Feed) == 0 {
			return failure(errors.New("Сначала сохраните подписку"))
		}
		servers, e := parseFeed(ctx, s.saved.Feed)
		if e == nil {
			// Preview a dual-stack gVisor interface, not the connectivity of the current network.
			if p, err := s.compileFor(servers, plan.Facts{IPv6: true}); err == nil {
				if preview, err := androidPlan(p, catalog, s.saved.Apps); err == nil {
					return object{"ok": true, "applications": len(preview.UIDRanges), "ipv6": preview.IPv6}
				}
			}
		}
		return failure(errors.New("Не удалось проверить план PodKapot для Android. Проверьте подписку и правила"))
	} else {
		return failure(errors.New("Некорректный запрос приложений"))
	}
	if e := s.commit(); e != nil {
		return failure(errors.New("Не удалось сохранить выбор приложений"))
	}
	return object{"ok": true}
}
