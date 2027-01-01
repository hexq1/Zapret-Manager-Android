// Probe the kernel option on two short-lived, self-connected loopback sockets.
// No root commands, redirects, app enumeration, payloads, or address logging.
package main

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/sagernet/sing/common/control"
)

func outcome(err error) string {
	switch {
	case errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
		return "permission-denied"
	case errors.Is(err, syscall.ENOPROTOOPT), errors.Is(err, syscall.EOPNOTSUPP):
		return "unsupported"
	case errors.Is(err, syscall.ENOENT):
		return "no-conntrack-entry"
	default:
		return "unavailable"
	}
}

func probe(network, host string) string {
	listener, err := net.ListenTCP(network, &net.TCPAddr{IP: net.ParseIP(host)})
	if err != nil {
		return "listen-" + outcome(err)
	}
	defer listener.Close()
	deadline := time.Now().Add(2 * time.Second)
	if listener.SetDeadline(deadline) != nil {
		return "deadline-failed"
	}
	dialer := net.Dialer{Deadline: deadline}
	client, err := dialer.Dial(network, listener.Addr().String())
	if err != nil {
		return "dial-" + outcome(err)
	}
	defer client.Close()
	socket, err := listener.AcceptTCP()
	if err != nil {
		return "accept-" + outcome(err)
	}
	defer socket.Close()
	if socket.RemoteAddr().String() != client.LocalAddr().String() {
		return "different-peer"
	}
	addr, err := control.GetOriginalDestination(socket)
	if err != nil {
		return outcome(err)
	}
	if addr != listener.Addr().(*net.TCPAddr).AddrPort() {
		return "unexpected-destination"
	}
	return "loopback-confirmed"
}
func main() {
	result := map[string]string{"ipv4": probe("tcp4", "127.0.0.1"), "ipv6": probe("tcp6", "::1")}
	if json.NewEncoder(os.Stdout).Encode(result) != nil {
		os.Exit(1)
	}
}
