// Probe a Telegram-only SOCKS5 listener with an unauthenticated MTProto request.
// Does not read proxy secrets, accounts, messages or configuration files.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
)

func run() error {
	direct := len(os.Args) == 3 && os.Args[1] == "--direct-uid"
	target := "127.0.0.1:1080"
	if direct {
		uid, e := strconv.Atoi(os.Args[2])
		if e != nil || uid < 10000 || uid > 19999 {
			return fmt.Errorf("invalid user 0 UID")
		}
		if e = syscall.Setgroups([]int{}); e != nil {
			return e
		}
		if e = syscall.Setgid(uid); e != nil {
			return e
		}
		if e = syscall.Setuid(uid); e != nil {
			return e
		}
		target = "149.154.167.51:443"
	} else if len(os.Args) != 1 {
		return fmt.Errorf("usage: tg-probe [--direct-uid UID]")
	}
	c, e := net.DialTimeout("tcp4", target, 4*time.Second)
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(18 * time.Second))
	if !direct {
		if _, e = c.Write([]byte{5, 1, 0}); e != nil {
			return e
		}
		var greeting [2]byte
		if _, e = io.ReadFull(c, greeting[:]); e != nil {
			return e
		}
		if greeting != [2]byte{5, 0} {
			return fmt.Errorf("SOCKS5 authentication rejected")
		}
		if _, e = c.Write([]byte{5, 1, 0, 1, 149, 154, 167, 51, 1, 187}); e != nil {
			return e
		}
		var reply [4]byte
		if _, e = io.ReadFull(c, reply[:]); e != nil {
			return e
		}
		if reply[0] != 5 || reply[1] != 0 {
			return fmt.Errorf("SOCKS5 CONNECT rejected code %d", reply[1])
		}
		n := 0
		switch reply[3] {
		case 1:
			n = 6
		case 4:
			n = 18
		case 3:
			var b [1]byte
			if _, e = io.ReadFull(c, b[:]); e != nil {
				return e
			}
			n = int(b[0]) + 2
		default:
			return fmt.Errorf("invalid SOCKS5 address")
		}
		if _, e = io.CopyN(io.Discard, c, int64(n)); e != nil {
			return e
		}
	}
	var packet [44]byte
	binary.LittleEndian.PutUint32(packet[:4], 40)
	now := time.Now()
	id := (uint64(now.Unix()) << 32) | ((uint64(now.Nanosecond())<<32)/1e9)&^3
	binary.LittleEndian.PutUint64(packet[12:20], id)
	binary.LittleEndian.PutUint32(packet[20:24], 20)
	binary.LittleEndian.PutUint32(packet[24:28], 0xbe7e8ef1)
	if _, e = rand.Read(packet[28:44]); e != nil {
		return e
	}
	if _, e = c.Write(append([]byte{0xee, 0xee, 0xee, 0xee}, packet[:]...)); e != nil {
		return e
	}
	var size [4]byte
	if _, e = io.ReadFull(c, size[:]); e != nil {
		return e
	}
	length := binary.LittleEndian.Uint32(size[:])
	if length < 40 || length > 1<<20 {
		return fmt.Errorf("invalid MTProto reply size %d", length)
	}
	body := make([]byte, length)
	if _, e = io.ReadFull(c, body); e != nil {
		return e
	}
	if binary.LittleEndian.Uint32(body[20:24]) != 0x05162463 || !bytes.Equal(body[24:40], packet[28:44]) {
		return fmt.Errorf("reply is not nonce-matched resPQ")
	}
	if direct {
		fmt.Println("PASS direct UID req_pq_multi -> resPQ, nonce matched")
	} else {
		fmt.Println("PASS SOCKS5 req_pq_multi -> resPQ, nonce matched")
	}
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Println("FAIL", e)
		os.Exit(1)
	}
}
