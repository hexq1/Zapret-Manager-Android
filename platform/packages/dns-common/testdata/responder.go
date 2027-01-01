// Local test process only. No upstream sockets or encrypted transport.
package main

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func respond(packet []byte) []byte {
	var msg dnsmessage.Message
	if msg.Unpack(packet) != nil || msg.Response || len(msg.Questions) != 1 {
		return nil
	}
	q := msg.Questions[0]
	if q.Name.String() != "example.org." || q.Type != dnsmessage.TypeA {
		return nil
	}
	msg.Response = true
	state, _ := os.ReadFile(os.Getenv("ZM_DATA") + "/fixture")
	switch string(state) {
	case "refuse":
		msg.RCode = dnsmessage.RCodeServerFailure
	case "wrong":
		msg.ID++
	case "drop":
		return nil
	default:
		msg.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class, Type: q.Type, TTL: 10}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}}}
	}
	answer, _ := msg.Pack()
	return answer
}
func main() {
	if len(os.Args) < 3 || os.Args[1] != "-config" {
		os.Exit(1)
	}
	b, err := os.ReadFile(os.Args[2])
	if err != nil {
		os.Exit(1)
	}
	port := "5354"
	if strings.Contains(string(b), "127.0.0.1:5053") {
		port = "5053"
	}
	if len(os.Args) == 4 && os.Args[3] == "-check" {
		return
	}
	for _, host := range []string{"127.0.0.1", "::1"} {
		addr := net.JoinHostPort(host, port)
		tcp, e := net.Listen("tcp", addr)
		if e != nil {
			os.Exit(1)
		}
		udp, e := net.ListenPacket("udp", addr)
		if e != nil {
			os.Exit(1)
		}
		go func() {
			for {
				c, e := tcp.Accept()
				if e != nil {
					return
				}
				c.SetDeadline(time.Now().Add(4 * time.Second))
				var size [2]byte
				if _, e = io.ReadFull(c, size[:]); e == nil {
					raw := make([]byte, binary.BigEndian.Uint16(size[:]))
					if _, e = io.ReadFull(c, raw); e == nil {
						a := respond(raw)
						if len(a) > 0 {
							c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(a))), a...))
						} else {
							time.Sleep(3500 * time.Millisecond)
						}
					}
				}
				c.Close()
			}
		}()
		go func() {
			buf := make([]byte, 4096)
			for {
				n, peer, e := udp.ReadFrom(buf)
				if e != nil {
					return
				}
				if a := respond(buf[:n]); len(a) > 0 {
					udp.WriteTo(a, peer)
				}
			}
		}()
	}
	select {}
}
