package transport

import (
	"context"
	"errors"
	"maps"
	"os"

	"zm/androidapps"
)

func savedSelection(data string) ([]androidapps.ID, error) {
	root, e := os.OpenRoot(data)
	if e != nil {
		return nil, denied
	}
	defer root.Close()
	state, e := androidapps.ReadSelection(root)
	if e != nil {
		return nil, denied
	}
	return state.Apps, nil
}

// Read the controller-owned settings file, never a package/UID map passed by UI
// to the worker. Any change revokes this worker instead of silently expanding it.
func selectionPolicy(ctx context.Context, data string, proxy *proxyResource, list func(context.Context) ([]androidapps.ID, error)) (policy, func(context.Context) ([]androidapps.ID, error), error) {
	if list == nil || !proxy.valid(ctx) {
		return policy{}, nil, denied
	}
	initial, e := savedSelection(data)
	if e != nil {
		return policy{}, nil, denied
	}
	catalog, e := list(ctx)
	if e != nil || ctx.Err() != nil {
		return policy{}, nil, denied
	}
	if _, e = androidapps.Selection(catalog, initial); e != nil {
		return policy{}, nil, denied
	}
	p := policy{selected: map[int]string{}, proxyUID: proxy.listener.uid, networks: telegramNetworks()}
	for _, a := range initial {
		p.selected[a.UID] = a.Package
	}
	if !selectedCurrent(p, catalog) {
		return policy{}, nil, denied
	}
	expected := maps.Clone(p.selected)
	watch := func(ctx context.Context) ([]androidapps.ID, error) {
		if ctx.Err() != nil {
			return nil, denied
		}
		current, e := list(ctx)
		if e != nil {
			return nil, denied
		}
		saved, e := savedSelection(data)
		if e != nil {
			return nil, denied
		}
		if _, e = androidapps.Selection(current, saved); e != nil {
			return nil, denied
		}
		chosen := map[int]string{}
		for _, a := range saved {
			chosen[a.UID] = a.Package
		}
		if !maps.Equal(chosen, expected) || ctx.Err() != nil {
			return nil, denied
		}
		return current, nil
	}
	return p, watch, nil
}

func runSelectedWorker(ctx context.Context, data, stateDir string, proxy *proxyResource) (result error) {
	p, watch, e := selectionPolicy(ctx, data, proxy, androidapps.List)
	if e != nil {
		return e
	}
	file, e := openReadiness(stateDir)
	if e != nil {
		return e
	}
	defer func() { result = errors.Join(result, file.close()) }()
	return runWorker(ctx, p, proxy, watch, func(r workerReady) error { return file.publish(ctx, r, proxy) }, file.revoke, nil)
}
