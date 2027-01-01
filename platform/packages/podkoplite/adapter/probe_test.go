package main

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

// A loopback-only SOCKS5 responder proves the engine used this specific
// outbound. It never dials the address requested by the client.
func TestProbe(t *testing.T) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	done := make(chan bool, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		b := make([]byte, 258)
		if _, e = io.ReadFull(c, b[:2]); e != nil || b[0] != 5 {
			return
		}
		if _, e = io.ReadFull(c, b[:int(b[1])]); e != nil {
			return
		}
		c.Write([]byte{5, 0})
		if _, e = io.ReadFull(c, b[:10]); e != nil || !bytes.Equal(b[:8], []byte{5, 1, 0, 1, 192, 0, 2, 9}) {
			return
		}
		c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
		line, _ := bufio.NewReader(c).ReadString('\n')
		if !bytes.Contains([]byte(line), []byte("/generate_204")) {
			return
		}
		time.Sleep(8 * time.Millisecond)
		io.WriteString(c, "HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n")
		done <- true
	}()
	nodes, e := parseFeed(t.Context(), []byte("socks5://"+ln.Addr().String()+"#Local\n"))
	if e != nil {
		t.Fatal(e)
	}
	delay, e := probe(nodes[0], "http://192.0.2.9/generate_204")
	if e != nil || delay == 0 {
		t.Fatal(e, delay)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("proxy was not used")
	}
}
