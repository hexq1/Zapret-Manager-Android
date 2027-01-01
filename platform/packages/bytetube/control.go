package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func engine(action, id string) int {
	cmd := exec.Command("sh", "resources/engine.sh", action, id)
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		return 1
	}
	return 0
}
func valid(id string) bool { return len(id) == 2 && id[0] == 'p' && id[1] >= '1' && id[1] <= '6' }

type response map[string]any

func fail(text string) response { return response{"error": text} }

func testList(args []string) response {
	action, text := "info", ""
	if len(args) == 2 && args[0] == "set" && len(args[1]) <= 32768 && !strings.ContainsRune(args[1], 0) {
		action, text = "set", args[1]
	} else if len(args) == 1 && args[0] == "reset" {
		action = "reset"
	} else if len(args) != 0 {
		return fail("Неверный запрос или список больше 32 КиБ")
	}
	call := func(op string) ([]byte, error) {
		c := exec.Command("sh", "resources/engine.sh", "test_list", op)
		c.Stdin = strings.NewReader(text)
		return c.Output()
	}
	raw, e := call(action)
	var result response
	if e != nil || json.Unmarshal(raw, &result) != nil || result == nil {
		return fail("Ошибка обработки списка")
	}
	if result["error"] != nil {
		return result
	}
	body, e := call("get")
	if e != nil || len(body) == 0 {
		return fail("Список недоступен")
	}
	result["text"] = string(body)
	return result
}

func rpc(path, id string) response {
	var q struct{ Args []string }
	if len(os.Args) != 3 || json.NewDecoder(os.Stdin).Decode(&q) != nil {
		return fail("Неверный запрос")
	}
	switch os.Args[2] {
	case "test_list":
		return testList(q.Args)
	case "domains":
		b, err := os.ReadFile("resources/domains.list")
		if err != nil {
			return fail("Список недоступен")
		}
		return response{"domains": strings.Fields(string(b))}
	case "strategy":
		if len(q.Args) != 1 || !valid(q.Args[0]) {
			return fail("Нет такой стратегии")
		}
		if engine("status", id) != 3 {
			return fail("Для смены стратегии остановите ByeTube")
		}
		id = q.Args[0]
		tmp, err := os.CreateTemp(filepath.Dir(path), ".preset-")
		if err != nil {
			return fail("Ошибка записи")
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(id)
		if tmp.Close() != nil || err != nil || os.Rename(tmp.Name(), path) != nil {
			return fail("Стратегия не сохранена")
		}
	case "config":
	default:
		return fail("Неизвестный запрос")
	}
	opts, err := os.ReadFile("resources/" + id)
	if err != nil {
		return fail("Стратегия недоступна")
	}
	return response{"id": id, "byedpi_opts": strings.TrimSpace(string(opts))}
}

func main() {
	syscall.Umask(0077)
	data := os.Getenv("ZM_DATA")
	if len(os.Args) < 2 || !filepath.IsAbs(data) {
		os.Exit(2)
	}
	path := filepath.Join(data, "preset")
	id := "p1"
	b, err := os.ReadFile(path)
	if err == nil {
		id = string(b)
	}
	switch os.Args[1] {
	case "stop", "status":
		os.Exit(engine(os.Args[1], ""))
	}
	if !valid(id) || (err != nil && !os.IsNotExist(err)) {
		fmt.Fprintln(os.Stderr, "Повреждён выбор стратегии")
		os.Exit(1)
	}
	switch os.Args[1] {
	case "rpc":
		json.NewEncoder(os.Stdout).Encode(rpc(path, id))
	case "start":
		os.Exit(engine("start", id))
	default:
		os.Exit(2)
	}
}
