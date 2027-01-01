package transport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"zm/androidapps"
)

const coreSHA = "1e4b6189fda803ba2d7d616f19ed478be6be2ce18cedd15611eae8c2f8b66e98"

func recordedPID(path string) (int, uint64, error) {
	raw, e := os.ReadFile(path)
	if e != nil || len(raw) > 1024 {
		return 0, 0, denied
	}
	f := strings.Fields(string(raw))
	if len(f) != 2 {
		return 0, 0, denied
	}
	pid, e := strconv.Atoi(f[0])
	if e != nil || pid <= 1 {
		return 0, 0, denied
	}
	stamp, e := strconv.ParseUint(f[1], 10, 64)
	if e != nil || stamp == 0 {
		return 0, 0, denied
	}
	return pid, stamp, nil
}
func currentProxy(ctx context.Context, data string) (*proxyResource, error) {
	pid, stamp, e := recordedPID(filepath.Join(data, "run/tgws.pid"))
	if e != nil {
		return nil, e
	}
	cwd, e := os.Getwd()
	if e != nil {
		return nil, e
	}
	raw, e := hex.DecodeString(coreSHA)
	if e != nil {
		return nil, e
	}
	var digest [32]byte
	copy(digest[:], raw)
	return captureResource(ctx, pid, stamp, filepath.Join(cwd, "bin/tg-ws-proxy"), digest, netip.MustParseAddrPort("127.0.0.1:1080"))
}

// Browser HTTPS/WebSocket is not an MTProto transport. Keep it out until a
// compatible adapter has been verified, even if a browser was saved in the UI.
func eligibleClients(ctx context.Context, selected map[int]string, query androidapps.ActivityQuery) error {
	sets := []map[string]bool{}
	for _, args := range [][]string{{"-a", "android.intent.action.VIEW", "-d", "tg://resolve?domain=telegram"}, {"-a", "android.intent.action.MAIN", "-c", "android.intent.category.APP_BROWSER"}} {
		raw, e := query(ctx, args...)
		if e != nil {
			return e
		}
		names, e := androidapps.ParseActivities(raw)
		if e != nil {
			return e
		}
		sets = append(sets, names)
	}
	for _, name := range selected {
		if sets[1][name] && !sets[0][name] {
			return errors.New("Telegram Web: совместимый прозрачный транспорт пока недоступен. Исключите браузер из выбора")
		}
	}
	return nil
}

// Controller is a private package entry point. No PID/path/hash/rules from UI.
func Controller(ctx context.Context, verb string) (result error) {
	data := os.Getenv("ZM_DATA")
	if !filepath.IsAbs(data) {
		return denied
	}
	state := filepath.Join(data, "run/transparent")
	if e := os.MkdirAll(state, 0700); e != nil {
		return e
	}
	if verb == "recover" {
		file, e := openReadiness(state)
		if e != nil {
			return e
		}
		defer func() { result = errors.Join(result, file.close()) }()
		return recoverNAT(file.root, nativeNAT)
	}
	proxy, e := currentProxy(ctx, data)
	if e != nil {
		return errors.New("local proxy proof failed")
	}
	if verb == "ready" {
		pid, stamp, e := recordedPID(filepath.Join(data, "run/tgws_worker.pid"))
		if e != nil {
			return e
		}
		cwd, e := os.Getwd()
		if e != nil {
			return e
		}
		exe := filepath.Join(cwd, "bin/tg-worker")
		raw, e := os.ReadFile(exe)
		if e != nil {
			return e
		}
		_, e = checkLaunchedReadiness(ctx, state, proxy, pid, stamp, exe, sha256.Sum256(raw))
		return e
	}
	if verb != "run" {
		return denied
	}
	p, watch, e := selectionPolicy(ctx, data, proxy, androidapps.List)
	if e != nil {
		return errors.New("select eligible Telegram applications first")
	}
	if e = eligibleClients(ctx, p.selected, androidapps.QueryActivities); e != nil {
		return e
	}
	file, e := openReadiness(state)
	if e != nil {
		return e
	}
	defer func() { result = errors.Join(result, file.close()) }()
	if e = recoverNAT(file.root, nativeNAT); e != nil {
		return e
	}
	var plan *natPlan
	revoke := func() error {
		e := file.revoke()
		if plan != nil {
			if err := plan.remove(context.Background(), nativeNAT); err != nil {
				return errors.Join(e, err)
			}
			if err := file.root.Remove("nat.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
				return errors.Join(e, err)
			}
			plan = nil
		}
		return e
	}
	defer func() { result = errors.Join(result, revoke()) }()
	publish := func(record workerReady) error {
		n, e := prepareNAT(p, record)
		if e != nil {
			return e
		}
		plan = &n
		if e = n.install(ctx, file.root, nativeNAT); e != nil {
			return fmt.Errorf("capture rules unavailable: %w", e)
		}
		return file.publish(ctx, record, proxy)
	}
	return runWorkerAt(ctx, p, proxy, watch, publish, revoke, nil, "127.0.0.1:21080")
}
