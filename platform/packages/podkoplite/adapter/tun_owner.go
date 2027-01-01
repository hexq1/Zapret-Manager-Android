package main

import (
	"errors"
	"net"
	"os"
	"strconv"

	"github.com/sagernet/netlink"
	"golang.org/x/sys/unix"
)

const podTunName = "zm-podkapot"

type tunIntent struct {
	Name, Alias string
	Index       int
}

func (t tunIntent) valid(owner processOwner) bool {
	return owner.valid() && t.Name == podTunName && t.Alias == tunOwnerAlias(owner) && t.Index >= 0
}
func tunMissing(err error) bool {
	var missing netlink.LinkNotFoundError
	return errors.As(err, &missing) || errors.Is(err, unix.ENODEV)
}

type tunNetwork struct {
	byName     func(string) (netlink.Link, error)
	byIndex    func(int) (netlink.Link, error)
	setAlias   func(netlink.Link, string) error
	descriptor func() error
}

func kernelTunNetwork() tunNetwork {
	return tunNetwork{netlink.LinkByName, netlink.LinkByIndex, netlink.LinkSetAlias, ownTunDescriptor}
}
func (n tunNetwork) valid() bool {
	return n.byName != nil && n.byIndex != nil && n.setAlias != nil && n.descriptor != nil
}
func (n tunNetwork) prepare(dir string, owner processOwner) error {
	if !n.valid() {
		return errors.New("missing TUN network adapter")
	}
	if _, err := n.byName(podTunName); err == nil {
		return errors.New("PodKapot TUN name occupied")
	} else if !tunMissing(err) {
		return err
	}
	current, err := inspectOwner(os.Getpid())
	if err != nil || current != owner {
		return errors.New("invalid TUN owner")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner || j.Tun != nil {
			return errors.New("TUN ownership occupied")
		}
		j.Tun = &tunIntent{Name: podTunName, Alias: tunOwnerAlias(owner)}
		return nil
	})
}

// Inspect only our descriptors, without closing them. Persistent and multi-queue
// TUNs could belong to or be shared with another process.
func ownTunDescriptor() error {
	files, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return err
	}
	var flags []uint16
	for _, file := range files {
		fd, err := strconv.Atoi(file.Name())
		if err != nil {
			continue
		}
		request, err := unix.NewIfreq("")
		if err != nil {
			return err
		}
		if unix.IoctlIfreq(fd, unix.TUNGETIFF, request) != nil || request.Name() != podTunName {
			continue
		}
		flags = append(flags, request.Uint16())
	}
	return validateTunFlags(flags)
}
func validateTunFlags(flags []uint16) error {
	if len(flags) != 1 {
		return errors.New("no unique owned TUN descriptor")
	}
	if flags[0]&unix.IFF_TUN == 0 || flags[0]&(unix.IFF_PERSIST|unix.IFF_MULTI_QUEUE) != 0 {
		return errors.New("TUN descriptor is persistent or shared")
	}
	return nil
}

func (n tunNetwork) confirm(dir string, owner processOwner) (int, error) {
	if !n.valid() {
		return 0, errors.New("missing TUN network adapter")
	}
	currentOwner, err := inspectOwner(os.Getpid())
	if err != nil || currentOwner != owner {
		return 0, errors.New("invalid confirming TUN owner")
	}
	if err := n.descriptor(); err != nil {
		return 0, err
	}
	link, err := n.byName(podTunName)
	if err != nil {
		return 0, err
	}
	attrs := link.Attrs()
	index := attrs.Index
	if link.Type() != "tuntap" && link.Type() != "tun" {
		return 0, errors.New("unexpected TUN link type")
	}
	if index <= 0 || attrs.Flags&net.FlagUp == 0 {
		return 0, errors.New("TUN is not up")
	}
	alias := tunOwnerAlias(owner)
	if attrs.Alias != "" && attrs.Alias != alias {
		return 0, errors.New("foreign TUN alias")
	}
	err = journalTransaction(dir, func(j *ownershipRecord) error {
		if j.Owner != owner || j.Tun == nil || !j.Tun.valid(owner) {
			return errors.New("TUN ownership changed")
		}
		if j.Tun.Index != 0 && j.Tun.Index != index {
			return errors.New("TUN index changed")
		}
		j.Tun.Index = index
		return nil
	})
	if err != nil {
		return 0, err
	}
	if err = n.descriptor(); err != nil {
		return 0, err
	}
	if err = n.setAlias(link, alias); err != nil {
		return 0, err
	}
	current, err := n.byIndex(index)
	if err != nil {
		return 0, err
	}
	if current.Attrs().Index != index || current.Attrs().Name != podTunName || current.Attrs().Alias != alias {
		return 0, errors.New("TUN changed during claim")
	}
	return index, nil
}

// The original engine closes its nonpersistent TUN descriptor. Never delete
// a remaining interface by name: a reused name/index may be someone else's.
func (n tunNetwork) release(dir string, owner processOwner, recovery bool) error {
	if !n.valid() {
		return errors.New("missing TUN network adapter")
	}
	return journalTransaction(dir, func(j *ownershipRecord) error {
		if len(j.Rules) != 0 || len(j.Routes) != 0 {
			return errors.New("rules or routes remain before TUN release")
		}
		if j.Tun == nil {
			return nil
		}
		if recovery {
			alive, err := j.Owner.alive()
			if err != nil {
				return err
			}
			if alive {
				return errors.New("TUN owner is alive")
			}
		} else {
			current, err := inspectOwner(os.Getpid())
			if err != nil || owner != current || j.Owner != owner {
				return errors.New("invalid live TUN owner")
			}
		}
		if _, err := n.byName(j.Tun.Name); err == nil {
			return errors.New("TUN remains after engine close")
		} else if !tunMissing(err) {
			return err
		}
		j.Tun = nil
		if recovery {
			j.Owner = processOwner{}
		}
		return nil
	})
}
