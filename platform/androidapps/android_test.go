package androidapps

import (
	"os"
	"runtime"
	"testing"
)

// Explicit device probe, never part of unattended host verification. Reads
// user 0 metadata only; does not print package names, change settings or route.
func TestAndroidOwnerInventory(t *testing.T) {
	if runtime.GOOS != "android" || os.Getenv("ZM_ANDROID_APP_INVENTORY_PROBE") != "1" {
		t.Skip("requires an explicitly authorized Android inventory probe")
	}
	catalog, err := List(t.Context())
	if err != nil || len(catalog) == 0 {
		t.Fatal("owner-profile inventory unavailable")
	}
	seen := map[int]bool{}
	for _, app := range catalog {
		if app.UID < 10000 || app.UID > 19999 || app.Package == "" || app.Package == "org.zapret.platform" || seen[app.UID] {
			t.Fatal("ineligible or shared UID returned")
		}
		seen[app.UID] = true
	}
	t.Logf("owner-profile inventory confirmed: %d eligible applications", len(catalog))
}
