// Package androidapps reads only the Android owner profile through PackageManager.
package androidapps

import (
	"context"
	"errors"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A UID alone can silently acquire a new owner after uninstall.
type ID struct {
	Package string `json:"package"`
	UID     int    `json:"uid"`
}

var packageLine = regexp.MustCompile(`^package:([A-Za-z0-9_.]+)\s+uid:([0-9]+)$`)
var ErrCatalog = errors.New("Не удалось проверить приложения основного профиля")

func Parse(raw []byte) (map[string]int, error) {
	apps := map[string]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := packageLine.FindStringSubmatch(line)
		if m == nil {
			return nil, ErrCatalog
		}
		uid, e := strconv.Atoi(m[2])
		if e != nil {
			return nil, ErrCatalog
		}
		if _, dup := apps[m[1]]; dup {
			return nil, ErrCatalog
		}
		apps[m[1]] = uid
	}
	return apps, nil
}

// The same owner profile and UID limits as Forkozz. Cross-check all
// owners, including system packages sharing a UID with a third-party app.
func Eligible(all, third []byte) ([]ID, error) {
	owners, e := Parse(all)
	if e != nil || len(owners) == 0 {
		return nil, ErrCatalog
	}
	apps, e := Parse(third)
	if e != nil {
		return nil, e
	}
	count := map[int]int{}
	for _, uid := range owners {
		count[uid]++
	}
	for name, uid := range apps {
		if actual, ok := owners[name]; !ok || actual != uid {
			return nil, ErrCatalog
		}
	}
	// System apps with a dedicated application UID are eligible too.
	// Privileged UIDs and shared owners never become selectable.
	out := []ID{}
	for name, uid := range owners {
		if uid < 10000 || uid > 19999 || name == "org.zapret.platform" {
			continue
		}
		if count[uid] == 1 {
			out = append(out, ID{name, uid})
		}
	}
	slices.SortFunc(out, func(a, b ID) int { return strings.Compare(a.Package, b.Package) })
	return out, nil
}

// readInventory verifies that the two PackageManager queries belong to a
// stable owner set, including dedicated system applications omitted by -3.
func readInventory(ctx context.Context, query func(context.Context, ...string) ([]byte, error)) ([]ID, error) {
	if ctx.Err() != nil || query == nil {
		return nil, ErrCatalog
	}
	all, err := query(ctx)
	if err != nil || ctx.Err() != nil {
		return nil, ErrCatalog
	}
	before, err := Parse(all)
	if err != nil || len(before) == 0 {
		return nil, ErrCatalog
	}
	third, err := query(ctx, "-3")
	if err != nil || ctx.Err() != nil {
		return nil, ErrCatalog
	}
	again, err := query(ctx)
	if err != nil || ctx.Err() != nil {
		return nil, ErrCatalog
	}
	after, err := Parse(again)
	if err != nil || !maps.Equal(before, after) {
		return nil, ErrCatalog
	}
	return Eligible(all, third)
}

func List(ctx context.Context) ([]ID, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return readInventory(ctx, func(ctx context.Context, flags ...string) ([]byte, error) {
		args := append([]string{"package", "list", "packages", "-U", "--user", "0"}, flags...)
		return exec.CommandContext(ctx, "/system/bin/cmd", args...).Output()
	})
}
