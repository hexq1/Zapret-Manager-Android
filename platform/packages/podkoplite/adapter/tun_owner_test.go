package main

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

type tunEngineFixture struct{ start, close func() error }

func (f *tunEngineFixture) Start() error                { return f.start() }
func (f *tunEngineFixture) Close(_ time.Duration) error { return f.close() }

func TestTunDescriptorFlags(t *testing.T) {
	for _, flags := range [][]uint16{nil, {unix.IFF_TUN, unix.IFF_TUN}, {0}, {unix.IFF_TUN | unix.IFF_PERSIST}, {unix.IFF_TUN | unix.IFF_MULTI_QUEUE}} {
		if validateTunFlags(flags) == nil {
			t.Fatal("unowned descriptor accepted")
		}
	}
	if err := validateTunFlags([]uint16{unix.IFF_TUN | unix.IFF_NO_PI}); err != nil {
		t.Fatal(err)
	}
}
func TestTunOwnershipLifecycle(t *testing.T) {
	for _, phase := range []string{"normal", "occupied", "lookup-error", "descriptor", "descriptor-changed", "alias", "index", "foreign-after-close", "close-failure", "cancel-after-start"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var link netlink.Link
			makeLink := func(index int, alias string) netlink.Link {
				return &netlink.Tuntap{LinkAttrs: netlink.LinkAttrs{Name: podTunName, Index: index, Alias: alias, Flags: net.FlagUp}}
			}
			if phase == "occupied" {
				link = makeLink(90, "foreign")
			}
			failure := errors.New("fixture failure")
			calls, closed, built, aliases := 0, 0, 0, 0
			failClose := phase == "close-failure"
			network := tunNetwork{
				byName: func(string) (netlink.Link, error) {
					if phase == "lookup-error" {
						return nil, failure
					}
					if link == nil {
						return nil, unix.ENODEV
					}
					return link, nil
				},
				byIndex: func(int) (netlink.Link, error) {
					if link == nil {
						return nil, unix.ENODEV
					}
					return link, nil
				},
				descriptor: func() error {
					calls++
					if phase == "descriptor" || phase == "descriptor-changed" && calls == 2 {
						return failure
					}
					return nil
				},
				setAlias: func(l netlink.Link, alias string) error {
					aliases++
					if err := journalTransaction(dir, func(j *ownershipRecord) error {
						if j.Tun == nil || j.Tun.Index != 7 || j.Tun.Alias != alias {
							t.Fatal("alias before durable identity")
						}
						return nil
					}); err != nil {
						t.Fatal(err)
					}
					l.Attrs().Alias = alias
					if phase == "alias" {
						return failure
					}
					if phase == "index" {
						link = makeLink(8, alias)
					}
					return nil
				},
			}
			service := tunService{ownTun: true, journalDir: dir, tunLinks: &network,
				policy: uidPolicy{change: func(uidRule, bool) error { return nil }},
			}
			service.build = func([]byte) (engineHandle, error) {
				built++
				if err := journalTransaction(dir, func(j *ownershipRecord) error {
					if j.Tun == nil || j.Tun.Index != 0 {
						t.Fatal("engine before TUN intent")
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				return &tunEngineFixture{
					start: func() error {
						link = makeLink(7, "")
						if phase == "cancel-after-start" {
							cancel()
						}
						return nil
					},
					close: func() error {
						closed++
						if failClose {
							return failure
						}
						if phase == "foreign-after-close" {
							link = makeLink(8, "foreign")
						} else {
							link = nil
						}
						return nil
					},
				}, nil
			}
			apps := []appID{{"org.example.client", 10001}}
			inventory := func(context.Context) ([]appID, error) { return apps, nil }
			err := service.start(ctx, &transportPlan{Config: []byte("{}")}, apps, inventory)
			normal := phase == "normal" || phase == "foreign-after-close" || phase == "close-failure"
			if (err == nil) != normal {
				t.Fatal("unexpected startup result", phase, err)
			}
			if phase == "occupied" {
				if built != 0 || link.Attrs().Alias != "foreign" || aliases != 0 {
					t.Fatal("foreign TUN changed")
				}
				return
			}
			if phase == "lookup-error" {
				if built != 0 {
					t.Fatal("build after failed inventory")
				}
				return
			}
			if !normal {
				if closed != 1 || service.owner != (processOwner{}) || link != nil {
					t.Fatal("failed claim leaked state")
				}
				if phase == "descriptor-changed" && aliases != 0 {
					t.Fatal("claimed descriptor after it changed")
				}
				return
			}
			if err = writeWorkerReady(dir); err != nil {
				t.Fatal(err)
			}
			err = service.stop()
			if checkWorkerReady(dir, os.Getpid()) == nil {
				t.Fatal("ready survived stop")
			}
			if phase == "foreign-after-close" || phase == "close-failure" {
				if err == nil || service.owner == (processOwner{}) {
					t.Fatal("released unresolved TUN")
				}
				if phase == "foreign-after-close" {
					if link.Attrs().Alias != "foreign" || link.Attrs().Index != 8 {
						t.Fatal("foreign interface modified")
					}
					link = nil // external owner removes its own interface in this fixture
				}
				failClose = false
				if err = service.stop(); err != nil {
					t.Fatal("retry", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if service.owner != (processOwner{}) || link != nil {
				t.Fatal("TUN ownership not released")
			}
		})
	}
}

func TestTunCrashWriter(t *testing.T) {
	dir := os.Getenv("ZM_TUN_CRASH_CHILD")
	if dir == "" {
		t.Skip("subprocess fixture")
	}
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		j.Tun = &tunIntent{Name: podTunName, Alias: tunOwnerAlias(owner)}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	plan, _ := ownedRoutePlan(owner, 7, false)
	if err = recordRouteIntent(dir, owner, plan[0]); err != nil {
		t.Fatal(err)
	}
	if err = recordIntent(dir, owner, journalRule{10001, false}); err != nil {
		t.Fatal(err)
	}
}
func TestTunCrashRecoveryOrder(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(exe, "-test.run=^TestTunCrashWriter$")
	child.Env = append(os.Environ(), "ZM_TUN_CRASH_CHILD="+dir)
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("writer: %v %s", err, out)
	}
	occupied := false
	n := tunNetwork{
		byName: func(string) (netlink.Link, error) {
			if occupied {
				return &netlink.Dummy{LinkAttrs: netlink.LinkAttrs{Name: podTunName, Index: 90, Alias: "foreign"}}, nil
			}
			return nil, unix.ENODEV
		},
		byIndex:    func(int) (netlink.Link, error) { return nil, unix.ENODEV },
		setAlias:   func(netlink.Link, string) error { t.Fatal("recovery modified foreign link"); return nil },
		descriptor: func() error { t.Fatal("recovery inspected descriptor"); return nil },
	}
	if n.release(dir, processOwner{}, true) == nil {
		t.Fatal("TUN released before routes and UID")
	}
	if err = recoverIntents(dir, func(journalRule) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = clearRouteIntents(dir, processOwner{}, true, func(routeIntent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner == (processOwner{}) || j.Tun == nil {
			t.Fatal("released unresolved TUN owner")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	occupied = true
	if n.release(dir, processOwner{}, true) == nil {
		t.Fatal("foreign interface accepted as absent")
	}
	occupied = false
	if err = n.release(dir, processOwner{}, true); err != nil {
		t.Fatal(err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != (processOwner{}) || j.Tun != nil {
			t.Fatal("TUN recovery leaked intent")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestTunStoredIndexReuse(t *testing.T) {
	dir := t.TempDir()
	owner, err := inspectOwner(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err = claimJournal(dir, owner); err != nil {
		t.Fatal(err)
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		j.Tun = &tunIntent{Name: podTunName, Alias: tunOwnerAlias(owner), Index: 7}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	aliases, descriptors := 0, 0
	link := &netlink.Tuntap{LinkAttrs: netlink.LinkAttrs{Name: podTunName, Alias: tunOwnerAlias(owner), Index: 8, Flags: net.FlagUp}}
	n := tunNetwork{
		byName:     func(string) (netlink.Link, error) { return link, nil },
		byIndex:    func(int) (netlink.Link, error) { return link, nil },
		setAlias:   func(netlink.Link, string) error { aliases++; return nil },
		descriptor: func() error { descriptors++; return nil },
	}
	wrong := owner
	wrong.Start++
	if _, err = n.confirm(dir, wrong); err == nil || descriptors != 0 {
		t.Fatal("foreign owner inspected kernel boundary")
	}
	if _, err = n.confirm(dir, owner); err == nil || aliases != 0 {
		t.Fatal("reclaimed changed ifindex")
	}
	if err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Tun.Index != 7 {
			t.Fatal("rewrote old TUN ownership")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
