package transport

import (
	"context"

	"zm/androidapps"
)

// freshInventory never consumes a client-supplied catalog. The production
// reader is androidapps.List, which queries PackageManager for user 0 only.
func freshInventory(inspect lookup, list func(context.Context) ([]androidapps.ID, error)) lookup {
	return func(ctx context.Context, key socketKey) (observation, error) {
		if inspect == nil || list == nil || ctx.Err() != nil {
			return observation{}, denied
		}
		obs, err := inspect(ctx, key)
		if err != nil || len(obs.matches) != 1 || ctx.Err() != nil {
			return observation{}, denied
		}
		catalog, err := list(ctx)
		if err != nil || len(catalog) == 0 || ctx.Err() != nil {
			return observation{}, denied
		}
		owners := map[int][]string{}
		for _, app := range catalog {
			if app.UID < 10000 || app.UID > 19999 || app.Package == "" || app.Package == "org.zapret.platform" {
				return observation{}, denied
			}
			owners[app.UID] = append(owners[app.UID], app.Package)
		}
		// Existing socket evidence must have exactly one eligible current owner.
		// Shared/replaced ownership is never restored from an old observation.
		if len(owners[obs.matches[0].uid]) != 1 {
			return observation{}, denied
		}
		obs.owners = owners
		return obs, nil
	}
}
