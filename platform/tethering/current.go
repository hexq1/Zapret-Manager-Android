package tethering

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"time"
)

var ErrInventory = errors.New("Не удалось подтвердить общий список клиентов раздачи")

type boundedOutput struct{ bytes.Buffer }

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 1<<20 {
		return 0, ErrInventory
	}
	return b.Buffer.Write(p)
}

// Current reads the manager's existing RPC. Selection is never reconstructed
// from a caller's MAC/UID map; this does not acquire the service-state lock.
func Current(ctx context.Context) (Inventory, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "/data/adb/modules/zm-platform/bin/zm-platform")
	c.Stdin = bytes.NewBufferString("{\"Op\":\"tether\",\"Method\":\"inventory\"}\n")
	out := &boundedOutput{}
	c.Stdout = out
	if e := c.Run(); e != nil {
		return Inventory{}, ErrInventory
	}
	return decodeCurrent(out.Bytes())
}
func decodeCurrent(raw []byte) (Inventory, error) {
	var r struct {
		Result Inventory `json:"result"`
		Error  string    `json:"error"`
	}
	if len(raw) > 1<<20 {
		return Inventory{}, ErrInventory
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&r); e != nil {
		return Inventory{}, ErrInventory
	}
	var extra any
	if d.Decode(&extra) != io.EOF || r.Error != "" {
		return Inventory{}, ErrInventory
	}
	inv := r.Result
	if inv.Interfaces == nil || len(inv.Clients) > 1024 || len(inv.Selected) > 128 || len(inv.Resolved) > 4096 {
		return Inventory{}, ErrInventory
	}
	for name, kind := range inv.Interfaces {
		if Kind(name) == "" || Kind(name) != kind {
			return Inventory{}, ErrInventory
		}
	}
	for _, c := range inv.Clients {
		if inv.Interfaces[c.Interface] == "" || MAC(c.MAC) != c.MAC || c.MAC == "" {
			return Inventory{}, ErrInventory
		}
		for _, a := range c.Addresses {
			if a == "" || Address(a) != a {
				return Inventory{}, ErrInventory
			}
		}
	}
	if !slices.Equal(inv.Resolved, inv.ResolveSelection()) {
		return Inventory{}, ErrInventory
	}
	return inv, nil
}
