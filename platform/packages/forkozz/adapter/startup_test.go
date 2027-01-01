package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Opt in only inside an isolated Android network namespace. The engine is
// copied to a temporary directory; package data and host routes are untouched.
func TestEngineLifecycle(t *testing.T) {
	source := os.Getenv("ZM_FORKOZZ_TEST_ENGINE")
	if source == "" {
		t.Skip("requires an Android engine and an isolated network namespace")
	}
	self, err := os.Readlink("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.Readlink("/proc/1/ns/net")
	if err != nil || self == init {
		t.Fatal("requires a separate network namespace")
	}
	if _, err := net.InterfaceByName(tunName); err == nil {
		t.Fatal("TUN already exists in test namespace")
	}
	root := t.TempDir()
	check(os.Mkdir(filepath.Join(root, "bin"), 0700))
	in, err := os.Open(source)
	check(err)
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(root, "bin/sing-box"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	check(err)
	_, err = io.Copy(out, in)
	check(out.Close())
	check(err)
	t.Chdir(root)
	previousData := data
	data = filepath.Join(root, "data")
	check(os.Mkdir(data, 0700))
	t.Cleanup(func() { stopEngine(); data = previousData })
	config := []byte(`{"inbounds":[{"type":"tun","interface_name":"zm-forkozz","address":["198.18.231.1/30"],"auto_route":false,"stack":"gvisor"}],"outbounds":[{"type":"direct"}]}`)
	check(os.WriteFile(filepath.Join(data, "config.json"), config, 0600))
	startEngine()
	pid := owned()
	if pid == 0 || !tunReady() {
		t.Fatal("engine published before TUN readiness")
	}
	// Simulate a crash and immediately start again in the same namespace.
	check(syscall.Kill(pid, syscall.SIGKILL))
	deadline := time.Now().Add(2 * time.Second)
	for owned() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	startEngine()
	if owned() == 0 || owned() == pid || !tunReady() {
		t.Fatal("crash restart failed")
	}
	stopEngine()
	if owned() != 0 || tunReady() {
		t.Fatal("stop leaked engine or TUN")
	}
	// A live engine without a TUN must fail and be killed without publishing
	// ownership. This exercises startEngine's failure cleanup, not just polling.
	check(os.WriteFile(filepath.Join(data, "config.json"), []byte(`{"outbounds":[{"type":"direct"}]}`), 0600))
	var failure any
	func() {
		defer func() { failure = recover() }()
		startEngine()
	}()
	if failure == nil || !strings.Contains(fmt.Sprint(failure), "TUN") || owned() != 0 {
		t.Fatalf("expected TUN timeout, got %v", failure)
	}
	if _, err := os.Stat(filepath.Join(data, "engine.pid")); !os.IsNotExist(err) {
		t.Fatal("failed startup left ownership file")
	}
	processes, err := os.ReadDir("/proc")
	check(err)
	for _, process := range processes {
		exe, _ := os.Readlink(filepath.Join("/proc", process.Name(), "exe"))
		if exe == engine() {
			t.Fatal("failed startup leaked an engine process")
		}
	}
}

func TestWaitEngine(t *testing.T) {
	for _, name := range []string{"delayed", "timeout", "exited"} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command("sleep", "10")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
			birth := identity(cmd.Process.Pid)
			if birth == "" {
				t.Fatal("missing process identity")
			}
			if name == "exited" {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
			checks := 0
			id, err := waitEngine(cmd.Process.Pid, 250*time.Millisecond, func() bool {
				checks++
				return name == "delayed" && checks == 3
			})
			switch name {
			case "delayed":
				if err != nil || id != birth || checks != 3 {
					t.Fatalf("premature readiness: id=%q checks=%d err=%v", id, checks, err)
				}
			case "timeout":
				if err == nil || !strings.Contains(err.Error(), "TUN") || id != "" {
					t.Fatalf("missing TUN accepted: id=%q err=%v", id, err)
				}
			case "exited":
				if err == nil || !strings.Contains(err.Error(), "завершился") || checks != 0 || id != "" {
					t.Fatalf("dead process accepted: id=%q checks=%d err=%v", id, checks, err)
				}
			}
		})
	}
}
