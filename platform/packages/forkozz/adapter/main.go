package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var data = os.Getenv("ZM_DATA")

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func engine() string {
	p, err := filepath.Abs("bin/sing-box")
	check(err)
	return p
}

func identity(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	s := string(b)
	i := strings.LastIndex(s, ")")
	if i < 0 {
		return ""
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 20 || fields[0] == "Z" {
		return ""
	}
	return fields[19]
}

func owned() int {
	b, err := os.ReadFile(filepath.Join(data, "engine.pid"))
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) != 2 {
		return 0
	}
	pid, err := strconv.Atoi(f[0])
	if err != nil || pid <= 1 {
		return 0
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil || exe != engine() || identity(pid) != f[1] {
		return 0
	}
	return pid
}

func startEngine() {
	if owned() != 0 {
		return
	}

	config := filepath.Join(data, "config.json")

	err := exec.Command(engine(), "check", "-c", config).Run()
	if err != nil {
		panic("Sing-box отклонил конфигурацию")
	}

	cmd := exec.Command(engine(), "run", "-c", config)
	// Do not persist transport errors containing private endpoints or URLs.
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	check(cmd.Start())

	pid := cmd.Process.Pid
	success := false

	defer func() {
		if !success {
			cmd.Process.Kill()
			cmd.Wait()
			os.Remove(filepath.Join(data, "engine.pid"))
		}
	}()

	id, err := waitEngine(pid, 5*time.Second, tunReady)
	check(err)

	check(os.WriteFile(
		filepath.Join(data, "engine.pid"),
		[]byte(fmt.Sprintf("%d %s\n", pid, id)), 0600,
	))

	if owned() != pid {
		panic("Не удалось подтвердить процесс sing-box")
	}

	check(cmd.Process.Release())
	success = true
}

func tunReady() bool {
	// Interface creation precedes IFF_UP. Query the current network namespace.
	iface, err := net.InterfaceByName(tunName)
	return err == nil && iface.Flags&net.FlagUp != 0
}

func waitEngine(pid int, timeout time.Duration, ready func() bool) (string, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	for {
		id := identity(pid)
		if id == "" {
			return "", fmt.Errorf("Sing-box завершился при запуске")
		}
		if ready() {
			return id, nil
		}
		select {
		case <-deadline.C:
			return "", fmt.Errorf("Sing-box не подготовил TUN-интерфейс за %s", timeout)
		case <-poll.C:
		}
	}
}

func stopEngine() {
	pid := owned()
	if pid != 0 {
		check(syscall.Kill(pid, syscall.SIGTERM))

		for i := 0; i < 50 && owned() == pid; i++ {
			time.Sleep(100 * time.Millisecond)
		}

		if owned() == pid {
			check(syscall.Kill(pid, syscall.SIGKILL))
			for i := 0; i < 20 && owned() == pid; i++ {
				time.Sleep(100 * time.Millisecond)
			}
		}

		if owned() == pid {
			panic("Не удалось остановить sing-box")
		}
	}

	os.Remove(filepath.Join(data, "engine.pid"))
}

func main() {
	syscall.Umask(0077)
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
	}()

	if data == "" || len(os.Args) < 2 {
		panic("Invalid adapter invocation")
	}

	check(os.MkdirAll(data, 0700))

	switch os.Args[1] {
	case "routes-start":
		policy, err := loadPolicy()
		check(err)
		check(managedRouteStart(policy))
	case "routes-stop":
		check(managedRouteStop())
	case "route-test-start":
		check(testRouteStart())
	case "route-test-stop":
		testRouteStop()
	case "prepare":
		check(prepare())
	case "start":
		if owned() == 0 {
			if _, err := loadPolicy(); err != nil {
				panic("Выберите приложения на вкладке «Приложения»")
			}
			check(generateActive())
		}
		start()
	case "tick":
		if owned() != 0 {
			check(maintenance())
		}
	case "stop":
		stop()
	case "status":
		if owned() == 0 {
			input, err := readInput()
			check(err)
			if !input.Desired || !guardActive() {
				check(managedRouteStop())
			}
		}
		if owned() == 0 {
			os.Exit(3)
		}
	case "rpc":
		if len(os.Args) != 3 {
			panic("Invalid RPC invocation")
		}
		input, err := readInput()
		check(err)
		result, err := rpc(os.Args[2], input.Args)
		if os.Args[2] == "status" && err == nil {
			result.(object)["desired"] = input.Desired
		}
		if err != nil {
			result = map[string]any{"error": err.Error()}
		}
		check(json.NewEncoder(os.Stdout).Encode(result))

	default:
		panic("Unsupported operation")
	}
}
