package transport

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
)

func TestTCPConnectionOwnerRecords(t *testing.T) {
	for _, pair := range [][2]string{
		{"192.0.2.5:32123", "149.154.167.50:443"},
		{"[2001:db8::5]:32123", "[2001:b28:f23d::123]:443"},
	} {
		client := netip.MustParseAddrPort(pair[0])
		dst := netip.MustParseAddrPort(pair[1])
		local, _ := procEndpoint(client)
		remote, _ := procEndpoint(dst)
		row := fmt.Sprintf("0: %s %s 01 00000000:00000000 00:00000000 00000000 10001 0 456\n", local, remote)
		read := func(text string) (socketOwner, error) {
			return readTCPConnectionOwner(t.Context(), strings.NewReader("header\n"+text), client, dst)
		}
		owner, err := read(row)
		if err != nil || owner != (socketOwner{10001, 456}) {
			t.Fatal("valid tuple", owner, err)
		}
		for name, text := range map[string]string{
			"duplicate":               row + row,
			"different UID duplicate": row + strings.Replace(row, "10001", "10002", 1),
			"negative UID":            strings.Replace(row, "10001", "-1", 1),
			"overflow UID":            strings.Replace(row, "10001", "4294967296", 1),
			"no inode":                strings.Replace(row, " 456", " 0", 1),
			"invalid inode":           strings.Replace(row, " 456", " invalid", 1),
			"listening":               strings.Replace(row, " 01 ", " 0A ", 1),
			"time wait":               strings.Replace(row, " 01 ", " 06 ", 1),
			"wrong port":              strings.Replace(row, ":7D7B", ":7D7C", 1),
			"reversed":                strings.ReplaceAll(strings.Replace(strings.Replace(row, local, "PLACEHOLDER", 1), remote, local, 1), "PLACEHOLDER", remote),
			"truncated duplicate":     row + fmt.Sprintf("0: %s\n", local),
			"truncated":               fmt.Sprintf("0: %s %s\n", local, remote),
			"scanner failure":         row + strings.Repeat("x", 70000),
		} {
			t.Run(pair[0]+"/"+name, func(t *testing.T) {
				if _, e := read(text); e == nil {
					t.Fatal("untrusted socket approved")
				}
			})
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, e := readTCPConnectionOwner(ctx, strings.NewReader(row), client, dst); e == nil {
			t.Fatal("cancelled lookup approved")
		}
	}
	for _, s := range []string{"127.0.0.1:0", "[::ffff:127.0.0.1]:80", "[fe80::1%lo]:80"} {
		if _, ok := procEndpoint(netip.MustParseAddrPort(s)); ok {
			t.Fatal("invalid endpoint", s)
		}
	}
	// Verify the proc word format independently of record construction above.
	if got, _ := procEndpoint(netip.MustParseAddrPort("127.0.0.1:1443")); got != "0100007F:05A3" {
		t.Fatal("unexpected proc encoding", got)
	}
}

// Safe on Linux or Android. Uses only sockets created by this test; no original
// destination, redirection, proxy configuration or app inventory is accessed.
func TestTCPConnectionOwner(t *testing.T) {
	for _, network := range []string{"tcp4", "tcp6"} {
		t.Run(network, func(t *testing.T) {
			host := "127.0.0.1"
			if network == "tcp6" {
				host = "::1"
			}
			server, err := net.ListenTCP(network, &net.TCPAddr{IP: net.ParseIP(host)})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			client, err := net.DialTCP(network, nil, server.Addr().(*net.TCPAddr))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			accepted, err := server.AcceptTCP()
			if err != nil {
				t.Fatal(err)
			}
			defer accepted.Close()
			local := client.LocalAddr().(*net.TCPAddr).AddrPort()
			dst := server.Addr().(*net.TCPAddr).AddrPort()
			owner, err := tcpConnectionOwner(t.Context(), local, dst)
			if err != nil || owner.uid != os.Getuid() || owner.inode == 0 {
				t.Fatal("client owner unavailable", err)
			}
			peer, err := tcpConnectionOwner(t.Context(), dst, local)
			if err != nil || peer.uid != os.Getuid() || peer.inode == 0 || peer.inode == owner.inode {
				t.Fatal("server socket confused with client", err)
			}
			client.Close()
			accepted.Close()
			if _, err := tcpConnectionOwner(t.Context(), local, dst); err == nil {
				t.Fatal("closed client approved")
			}
		})
	}
}
