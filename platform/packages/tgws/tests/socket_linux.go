package transport

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// socketOwner is kernel socket evidence, not an Android package identity or a
// resource lease. It must not be used by itself to permit interception.
type socketOwner struct {
	uid   int
	inode uint64
}

func procEndpoint(endpoint netip.AddrPort) (string, bool) {
	a := endpoint.Addr()
	if !a.IsValid() || a.Is4In6() || a.Zone() != "" || endpoint.Port() == 0 {
		return "", false
	}
	var hex string
	if a.Is4() {
		b := a.As4()
		hex = fmt.Sprintf("%08X", binary.NativeEndian.Uint32(b[:]))
	} else {
		b := a.As16()
		for i := 0; i < len(b); i += 4 {
			hex += fmt.Sprintf("%08X", binary.NativeEndian.Uint32(b[i:i+4]))
		}
	}
	return fmt.Sprintf("%s:%04X", hex, endpoint.Port()), true
}

// The client-side local socket keeps the original destination after OUTPUT
// redirection. Match that exact tuple, never the accepted server-side socket's
// UID (which belongs to the adapter). Android availability remains unverified.
func readTCPConnectionOwner(ctx context.Context, r io.Reader, client, destination netip.AddrPort) (socketOwner, error) {
	local, ok := procEndpoint(client)
	remote, valid := procEndpoint(destination)
	if !ok || !valid || client.Addr().BitLen() != destination.Addr().BitLen() || ctx.Err() != nil {
		return socketOwner{}, denied
	}
	scan := bufio.NewScanner(r)
	var owner socketOwner
	for scan.Scan() {
		if ctx.Err() != nil {
			return socketOwner{}, denied
		}
		row := strings.Fields(scan.Text())
		if len(row) < 2 || row[1] != local {
			continue
		}
		if len(row) < 3 {
			return socketOwner{}, denied
		}
		if row[2] != remote {
			continue
		}
		if len(row) < 10 {
			return socketOwner{}, denied
		}
		if row[3] != "01" { // Only ESTABLISHED client sockets.
			continue
		}
		uid, e := strconv.ParseUint(row[7], 10, 32)
		inode, e2 := strconv.ParseUint(row[9], 10, 64)
		if owner.inode != 0 || e != nil || e2 != nil || inode == 0 || uid > uint64(^uint(0)>>1) {
			return socketOwner{}, denied
		}
		owner = socketOwner{int(uid), inode}
	}
	if scan.Err() != nil || owner.inode == 0 || ctx.Err() != nil {
		return socketOwner{}, denied
	}
	return owner, nil
}

func tcpConnectionOwner(ctx context.Context, client, destination netip.AddrPort) (socketOwner, error) {
	if ctx.Err() != nil || !client.IsValid() {
		return socketOwner{}, denied
	}
	path := "/proc/net/tcp"
	if client.Addr().Is6() {
		path += "6"
	}
	f, err := os.Open(path)
	if err != nil {
		return socketOwner{}, denied
	}
	defer f.Close()
	return readTCPConnectionOwner(ctx, f, client, destination)
}
