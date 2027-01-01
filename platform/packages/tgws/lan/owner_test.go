package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// Read-only /proc proof with only this test process's ephemeral loopback socket.
// Does not load the proxy, read credentials, install rules or expose a LAN port.
func TestAndroidListenerProof(t *testing.T) {
	if runtime.GOOS != "android" || os.Getenv("ZM_ANDROID_TG_LISTENER_PROBE") != "1" {
		t.Skip("requires an explicitly authorized Android probe")
	}
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	proof, ok := listener(os.Getpid(), port)
	if !ok || proof.Owner.UID != uint32(os.Getuid()) || proof.Inode == 0 || proof.Owner.Start == 0 {
		t.Fatal("listener proof unavailable")
	}
	if _, ok := listener(1, port); ok {
		t.Fatal("foreign process accepted")
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := listener(os.Getpid(), port); ok {
		t.Fatal("closed listener accepted")
	}
	fmt.Println("loopback-listener-owner-confirmed")
}

// Child mode never reads proxy state. Only the parent-created stdin pipe keeps
// its ephemeral listener alive; the parent bounds and owns this subprocess.
func TestListenerChild(t *testing.T) {
	if os.Getenv("ZM_TG_LISTENER_CHILD") != "1" {
		t.Skip("subprocess helper")
	}
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	fmt.Println(l.Addr().(*net.TCPAddr).Port)
	var one [1]byte
	os.Stdin.Read(one[:])
}

func TestListenerCrossProcess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestListenerChild$", "-test.timeout=4s")
	cmd.Env = append(os.Environ(), "ZM_TG_LISTENER_CHILD=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		if cmd.ProcessState == nil {
			cmd.Wait()
		}
	}()
	scan := bufio.NewScanner(stdout)
	if !scan.Scan() {
		t.Fatal("child listener unavailable", scan.Err())
	}
	port, err := strconv.Atoi(scan.Text())
	if err != nil {
		t.Fatal("invalid child response")
	}
	proof, ok := listener(cmd.Process.Pid, port)
	if !ok || proof.Owner.UID != uint32(os.Getuid()) || proof.Inode == 0 || proof.Owner.Start == 0 {
		t.Fatal("child ownership not confirmed")
	}
	if _, ok := listener(os.Getpid(), port); ok {
		t.Fatal("parent accepted as child socket owner")
	}
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal("child did not finish", err)
	}
	if _, ok := listener(cmd.Process.Pid, port); ok {
		t.Fatal("dead child accepted")
	}
}
