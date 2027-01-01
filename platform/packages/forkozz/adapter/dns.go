package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Same example.com A query and reply schema as StressOzz fk_dns_test.
// The phone has no dig. For DoT require a verified DNS reply over TLS.
const dnsQuery = "AAABAAABAAAAAAAAB2V4YW1wbGUDY29tAAABAAE"

func dohURL(server string) (string, error) {
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return "", errors.New("Укажите URL DNS over HTTPS")
	}
	if u.Path == "" {
		u.Path = "/dns-query"
	}
	q := u.Query()
	q.Set("dns", dnsQuery)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func checkReply(q, b []byte) bool {
	return len(b) >= len(q) && bytes.Equal(q[:2], b[:2]) && b[2]&0x82 == 0x80 && b[3]&15 == 0 &&
		binary.BigEndian.Uint16(b[6:8]) > 0 && bytes.Equal(q[12:], b[12:len(q)])
}
func probeDNS(ctx context.Context, kind, addr string) bool {
	q, _ := base64.RawURLEncoding.DecodeString(dnsQuery)
	if kind == "doh" {
		endpoint, err := dohURL(addr)
		if err != nil {
			return false
		}
		req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if err != nil {
			return false
		}
		req.Header.Set("Accept", "application/dns-message")
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		b, err := io.ReadAll(io.LimitReader(res.Body, 65536))
		return err == nil && res.StatusCode == 200 && checkReply(q, b)
	}
	if _, err := rand.Read(q[:2]); err != nil {
		return false
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		port := "53"
		if kind == "dot" {
			port = "853"
		}
		addr = net.JoinHostPort(addr, port)
	}
	var conn net.Conn
	var err error
	if kind == "dot" {
		conn, err = (&tls.Dialer{}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "udp", addr)
	}
	if err != nil {
		return false
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	if kind == "dot" {
		if binary.Write(conn, binary.BigEndian, uint16(len(q))) != nil {
			return false
		}
	}
	if _, err = conn.Write(q); err != nil {
		return false
	}
	if kind == "dot" {
		var size uint16
		if binary.Read(conn, binary.BigEndian, &size) != nil {
			return false
		}
		b := make([]byte, size)
		_, err = io.ReadFull(conn, b)
		return err == nil && checkReply(q, b)
	}
	b := make([]byte, 4096)
	n, err := conn.Read(b)
	return err == nil && checkReply(q, b[:n])
}
func testDNS(kind, list string) (any, error) {
	items := strings.Fields(list)
	if len(items) == 0 || len(items) > 32 || (kind != "doh" && kind != "dot" && kind != "udp") {
		return nil, errors.New("Выберите протокол и от 1 до 32 серверов")
	}
	cfg, err := readSection(data, "")
	if err != nil {
		return nil, err
	}
	via := "direct"
	result := make([]object, len(items))
	if cfg.DNS.Detour && owned() != 0 && kind == "doh" {
		via = "vpn"
		var targets []string
		for _, s := range items {
			u, err := dohURL(s)
			if err != nil {
				return nil, err
			}
			targets = append(targets, u)
		}
		b, err := upstream(data, []byte(strings.Join(targets, "\n")), "dnsvpn")
		if err != nil {
			return nil, err
		}
		var report struct {
			Results []struct {
				URL string
				MS  int
			}
		}
		if json.Unmarshal(b, &report) != nil || len(report.Results) != len(items) {
			return nil, errors.New("Не получены результаты проверки DNS")
		}
		for i, r := range report.Results {
			result[i] = object{"server": items[i], "ms": r.MS, "ok": r.MS > 0, "how": "vpn"}
		}
	} else {
		if cfg.DNS.Detour {
			via = "direct_detour"
		}
		jobs := make(chan struct{}, 12)
		var wg sync.WaitGroup
		for i, server := range items {
			jobs <- struct{}{}
			wg.Go(func() {
				defer func() { <-jobs }()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				start := time.Now()
				ok := probeDNS(ctx, kind, server)
				result[i] = object{"server": server, "ok": ok, "ms": max(1, time.Since(start).Milliseconds()), "how": kind}
			})
		}
		wg.Wait()
	}
	return object{"type": kind, "via": via, "results": result}, nil
}
