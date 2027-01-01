package androidapps

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var activityComponent = regexp.MustCompile(`^([A-Za-z0-9_.]+)/[A-Za-z0-9_.$]+$`)

type ActivityQuery func(context.Context, ...string) ([]byte, error)

// QueryActivities always addresses the owner profile, including custom schemes.
func QueryActivities(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/system/bin/cmd", append([]string{"package", "query-activities", "--components", "--user", "0"}, args...)...).Output()
}
func ParseActivities(raw []byte) (map[string]bool, error) {
	out := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "No activities found" {
			continue
		}
		m := activityComponent.FindStringSubmatch(line)
		if m == nil {
			return nil, ErrCatalog
		}
		out[m[1]] = true
	}
	return out, nil
}
