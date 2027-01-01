// Local editor for the StressOzz Zapret2 strategy card. The only invocation
// of nfqws2 is --dry-run, with a fixed, package-owned preamble.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

type profile struct {
	Head     []string
	Trailing bool
	UCI      string
}
type config struct {
	Active string `json:"active"`
	UCI    string `json:"uci"`
}
type result map[string]any

var stale = errors.New("Конфигурация изменилась. Перечитайте файл перед сохранением")
var invalid = errors.New("Блоки или параметры не соответствуют шаблону")
var noEnabledBlocks = errors.New("Оставьте хотя бы один включённый блок с фильтром")
var rejectedParameters = errors.New("nfqws2 отклонил параметры. Правки не сохранены")

func publicEditorError(err error) string {
	switch {
	case errors.Is(err, stale):
		return stale.Error()
	case errors.Is(err, invalid):
		return invalid.Error()
	case errors.Is(err, noEnabledBlocks):
		return noEnabledBlocks.Error()
	case errors.Is(err, rejectedParameters):
		return rejectedParameters.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "Проверка Zapret2 превысила время ожидания. Правки не сохранены"
	case errors.Is(err, context.Canceled):
		return "Операция Zapret2 отменена. Правки не сохранены"
	case errors.Is(err, os.ErrPermission):
		return "Нет доступа к файлам Zapret2. Проверьте диагностику пакета"
	case errors.Is(err, os.ErrNotExist):
		return "Файлы Zapret2 недоступны. Проверьте диагностику пакета"
	case errors.Is(err, syscall.ENOSPC):
		return "Недостаточно места для настроек Zapret2. Правки не сохранены"
	default:
		return "Не удалось выполнить операцию Zapret2. Правки не сохранены"
	}
}

var ports = regexp.MustCompile(`^--filter-(tcp|udp)=[0-9]{1,5}(-[0-9]{1,5})?(,[0-9]{1,5}(-[0-9]{1,5})?)*$`)

// Only signed options and numeric port lists can reach the executable.
// Never evaluate user text or accept a custom script, path or option name.
func arguments(p profile, text string) ([]string, error) {
	permitted := map[string]bool{}
	sections := map[string]bool{}
	for _, line := range strings.Split(p.UCI, "\n") {
		if strings.HasPrefix(line, "config strategy '") {
			sections[line] = true
		}
		if strings.HasPrefix(line, "\tlist arg '") {
			permitted[strings.TrimSpace(line)] = true
		}
	}
	args := append([]string{}, p.Head...)
	enabled, seen, flag, hasArg, filter := false, false, false, false, false
	count := 0
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case i == 0:
			if line != "config zapret2 'main'" {
				return nil, invalid
			}
		case line == "":
		case sections[line] && line == raw:
			if seen && (!flag || !filter) {
				return nil, invalid
			}
			delete(sections, line)
			seen, flag, hasArg, filter = true, false, false, false
		case seen && !flag && (line == "option enabled '1'" || line == "option enabled '0'"):
			enabled = strings.HasSuffix(line, "'1'")
			flag = true
			if enabled {
				if count > 0 {
					args = append(args, "--new")
				}
				count++
			}
		case flag && len(line) > 11 && strings.HasPrefix(line, "list arg '") && strings.HasSuffix(line, "'"):
			arg := line[10 : len(line)-1]
			if !permitted[line] && !ports.MatchString(arg) {
				return nil, invalid
			}
			if strings.HasPrefix(arg, "--filter-") {
				filter = true
			}
			if enabled {
				args = append(args, arg)
			}
			hasArg = true
		default:
			return nil, invalid
		}
	}
	if !hasArg || !filter || len(sections) != 0 || count == 0 {
		return nil, noEnabledBlocks
	}
	if p.Trailing {
		args = append(args, "--new")
	}
	return args, nil
}

func run() (any, error) {
	if len(os.Args) != 3 || os.Args[1] != "rpc" {
		return nil, invalid
	}
	var q struct{ Args []string }
	if json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&q) != nil {
		return nil, invalid
	}
	method := os.Args[2]
	data := os.Getenv("ZM_DATA")
	if !filepath.IsAbs(data) {
		return nil, invalid
	}
	raw, e := os.ReadFile("resources/profiles.json")
	if e != nil {
		return nil, e
	}
	var profiles map[string]profile
	if json.Unmarshal(raw, &profiles) != nil {
		return nil, invalid
	}
	path := filepath.Join(data, "strategy.json")
	s := config{"flowseal", profiles["flowseal"].UCI}
	raw, e = os.ReadFile(path)
	if e == nil {
		if json.Unmarshal(raw, &s) != nil || profiles[s.Active].UCI == "" {
			return nil, invalid
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	dir, e := os.MkdirTemp(data, ".edit-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	switch method {
	case "profiles":
		names := []string{}
		for name := range profiles {
			names = append(names, name)
		}
		sort.Strings(names)
		return result{"names": names, "active": s.Active}, nil
	case "select", "restore", "z2_conf_restore":
		if method == "z2_conf_restore" && (len(q.Args) != 1 || q.Args[0] != s.UCI) {
			return nil, stale
		}
		if method == "select" {
			if len(q.Args) != 1 || profiles[q.Args[0]].UCI == "" {
				return nil, invalid
			}
			s.Active = q.Args[0]
		}
		s.UCI = profiles[s.Active].UCI
	default:
		if method == "z2_conf_set" {
			if len(q.Args) != 2 || q.Args[1] != s.UCI {
				return nil, stale
			}
			if len(q.Args[0]) > 65536 || strings.ContainsRune(q.Args[0], 0) {
				return nil, invalid
			}
			q.Args = q.Args[:1]
		}
		n, ok := map[string]int{"z2_conf_get": 0, "z2_conf_set": 1, "z2_strat_get": 0, "z2_strat_set": 1, "z2_strat_block_get": 1, "z2_strat_block_set": 2}[method]
		if !ok || len(q.Args) != n {
			return nil, invalid
		}
		file := filepath.Join(dir, "zapret2")
		if e = os.WriteFile(file, []byte(s.UCI), 0600); e != nil {
			return nil, e
		}
		for _, sub := range []string{"delta", "override"} {
			if e = os.Mkdir(filepath.Join(dir, sub), 0700); e != nil {
				return nil, e
			}
		}
		cmd := exec.CommandContext(ctx, "sh", append([]string{"resources/handlers.sh", method}, q.Args...)...)
		cmd.Env = []string{"PATH=/system/bin:/usr/bin:/bin", "ZM_STATE_DIR=" + dir, "TMPDIR=" + dir, "LC_ALL=C"}
		b, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var r result
		if json.Unmarshal(b, &r) != nil {
			return nil, invalid
		}
		if r["error"] != nil {
			return r, nil
		}
		if err != nil {
			return nil, err
		}
		if method == "z2_conf_get" {
			// esc_ml on host sed drops one final newline. The editor must
			// compare the exact snapshot for stale writes on both platforms.
			text, ok := r["content"].(string)
			if !ok || text != s.UCI && text+"\n" != s.UCI {
				return nil, invalid
			}
			r["content"] = s.UCI
		}
		if strings.HasSuffix(method, "_get") {
			return r, nil
		}
		if r["ok"] != true {
			return nil, invalid
		}
		b, e = os.ReadFile(file)
		if e != nil {
			return nil, e
		}
		s.UCI = string(b)
	}
	args, e := arguments(profiles[s.Active], s.UCI)
	if e != nil {
		return nil, e
	}
	binary, e := filepath.Abs("bin/nfqws2")
	if e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, binary, append([]string{"--dry-run", "--qnum=23102"}, args...)...)
	if runtime.GOOS == "android" {
		// nfqws2 reopens lists and Lua after dropping privileges during --dry-run.
		// Never relax /data/adb permissions or copy any state or user configuration.
		work, err := os.MkdirTemp("/data/local/tmp", ".zm-check-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(work)
		root, err := os.OpenRoot(work)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		for _, dir := range []string{"resources/bin", "resources/list", "resources/lua"} {
			err = filepath.WalkDir(dir, func(name string, d os.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if d.IsDir() {
					return root.MkdirAll(name, 0711)
				}
				if !d.Type().IsRegular() {
					return invalid
				}
				b, e := os.ReadFile(name)
				if e != nil {
					return e
				}
				if e = root.WriteFile(name, b, 0400); e != nil {
					return e
				}
				if e = root.Chown(name, 2147483647, -1); e != nil {
					return e
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		for _, dir := range []string{"resources", "resources/bin", "resources/list", "resources/lua", "resources/lua/upstream", "."} {
			if err = root.Chmod(dir, 0711); err != nil {
				return nil, err
			}
		}
		cmd.Dir = work
	}
	b, e := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(e, os.ErrNotExist) || errors.Is(e, os.ErrPermission) {
		return nil, e
	}
	if e != nil || !bytes.Contains(b, []byte("command line parameters verified")) {
		return nil, rejectedParameters
	}
	pending := filepath.Join(dir, "pending")
	raw, e = json.Marshal(s)
	if e != nil {
		return nil, e
	}
	if e = os.WriteFile(pending, raw, 0600); e != nil {
		return nil, e
	}
	if e = os.Rename(pending, path); e != nil {
		return nil, e
	}
	return result{"ok": true, "active": s.Active}, nil
}
func main() {
	syscall.Umask(0077)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "status":
			os.Exit(3)
		case "stop":
			return
		case "start":
			fmt.Fprintln(os.Stderr, "Доступно только редактирование стратегий Zapret2")
			os.Exit(1)
		}
	}
	r, e := run()
	if e != nil {
		r = result{"error": publicEditorError(e)}
	}
	json.NewEncoder(os.Stdout).Encode(r)
}
