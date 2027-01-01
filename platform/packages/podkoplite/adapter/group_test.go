package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Both local SOCKS5 fixtures answer directly. They never dial the requested
// endpoint. A separate response header identifies the actual data path.
func localMember(t *testing.T, name string, delay time.Duration, down *atomic.Bool) string {
	t.Helper()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				c.SetDeadline(time.Now().Add(4 * time.Second))
				b := make([]byte, 258)
				if _, err := io.ReadFull(c, b[:2]); err != nil || b[0] != 5 {
					return
				}
				if _, err := io.ReadFull(c, b[:int(b[1])]); err != nil {
					return
				}
				c.Write([]byte{5, 0})
				if _, err := io.ReadFull(c, b[:10]); err != nil || b[3] != 1 || !net.IP(b[4:8]).Equal(net.ParseIP("192.0.2.9")) {
					return
				}
				if down != nil && down.Load() {
					return
				}
				c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
				line, _ := bufio.NewReader(c).ReadString('\n')
				if !strings.Contains(line, "HTTP/") {
					return
				}
				time.Sleep(delay)
				fmt.Fprintf(c, "HTTP/1.1 204 No Content\r\nX-Member: %s\r\nConnection: close\r\n\r\n", name)
			}(conn)
		}
	}()
	return "socks5://" + l.Addr().String() + "#" + name + "\n"
}

func TestGroupPaths(t *testing.T) {
	for _, mode := range []string{"manual", "failover", "fastest", "balance"} {
		t.Run(mode, func(t *testing.T) {
			s, e := openSession(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			s.root = os.Getenv("PL_RELEASE")
			delay := 130 * time.Millisecond
			if mode == "manual" {
				delay = 4 * time.Millisecond
			}
			var primaryDown atomic.Bool
			primaryDown.Store(mode == "failover")
			second := 8 * time.Millisecond
			if mode == "manual" {
				second = 120 * time.Millisecond
			}
			feed := localMember(t, "First", delay, &primaryDown) + localMember(t, "Second", second, nil)
			arg, _ := json.Marshal(object{"url": "https://example.invalid/list", "mode": mode, "pin": "Second", "nodes": "First\nSecond", "svc": "1", "services": "discord", "st": "1", "dns": "quad9", "quic": "1", "bt": "bypass", "v6": "bypass"})
			ctx, cancel := context.WithTimeout(t.Context(), 13*time.Second)
			defer cancel()
			if _, e = s.save(ctx, string(arg), []byte(feed)); e != nil {
				t.Fatal(e)
			}
			srv, e := s.rpc(ctx, "pl_srv", nil)
			if e != nil {
				t.Fatal(e)
			}
			encoded, _ := json.Marshal(srv)
			if !strings.Contains(string(encoded), "selector") || strings.Contains(string(encoded), "socks5://") {
				t.Fatal("missing or unsafe group metadata")
			}
			nodes, e := parseFeed(ctx, s.saved.Feed)
			if e != nil {
				t.Fatal(e)
			}
			result, e := s.compile(nodes)
			if e != nil {
				t.Fatal(e)
			}
			g, e := startProbeGroup(result, nodes, s.saved.Pin, "http://192.0.2.9/generate_204")
			if e != nil {
				t.Fatal(e)
			}
			defer g.box.Close(time.Second)
			measured, e := g.measure(ctx)
			if e != nil {
				t.Fatal(e)
			}
			delays := measured["res"].(map[string]uint16)
			if len(delays) == 0 {
				t.Fatal("no group results")
			}
			for id := range delays {
				if id != "node-1" && id != "node-2" {
					t.Fatal("unmapped tag")
				}
			}
			request := func() string {
				t.Helper()
				conn, e := g.box.Dial(ctx, g.rule.Selector, "192.0.2.9:80")
				if e != nil {
					t.Fatal(e)
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(2 * time.Second))
				io.WriteString(conn, "GET / HTTP/1.0\r\nHost: local.invalid\r\n\r\n")
				raw, e := io.ReadAll(conn)
				if e != nil || !strings.Contains(string(raw), "204 No Content") {
					t.Fatal("no HTTP response", e)
				}
				return string(raw)
			}
			raw := request()
			if mode != "balance" && !strings.Contains(raw, "X-Member: Second") {
				t.Error("wrong member selected")
			}
			if mode == "failover" {
				// Keep the very same engine, selector and feed. The recovered
				// primary has higher latency than the healthy backup.
				primaryDown.Store(false)
				// Probes of a hop are spaced by 2s, including background
				// checks. Two intervals plus the HTTP response exceed 4s.
				probe, err := g.box.TestGroup(ctx, g.rule.Test, 7*time.Second)
				if err != nil || len(probe) != 2 {
					t.Fatal("primary did not recover", len(probe), err)
				}
				// TestGroup schedules selection asynchronously.
				for {
					states, err := g.box.OutboundStates([]string{g.rule.Test})
					if err != nil {
						t.Fatal(err)
					}
					if g.display[states[g.rule.Test].Now] == "node-1" {
						break
					}
					select {
					case <-ctx.Done():
						t.Fatal("primary not selected after recovery")
					case <-time.After(25 * time.Millisecond):
					}
				}
				if !strings.Contains(request(), "X-Member: First") {
					t.Fatal("selector did not return to primary")
				}
				t.Log("HTTP 204 via backup, then via recovered slower primary in same instance")
			}
			if mode == "balance" {
				states, e := g.box.OutboundStates([]string{g.rule.Test})
				if e != nil || states[g.rule.Test].Mode != "balance" {
					t.Fatal("balance inactive", e)
				}
			}
			t.Log("HTTP 204 via generated selector, URL-test results", len(delays))
		})
	}
}
