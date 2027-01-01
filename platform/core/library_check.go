package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Check one cached strategy against the installed package without invoking
// service control, activating queues or touching the user's configuration.
func (m *Manager) checkStrategy(l *library, q Request) Fields {
	require(l != nil && l.Enabled && l.Selected, "Выберите включённую библиотеку для тестов")
	require(l.Active.Revision == q.Hash, "Ревизия изменилась. Обновите список")
	d := l.Active.Data
	d.validate()
	entry, ok := d.Strategies[q.Text]
	require(ok, "Стратегия не найдена")
	engine := entry.Engine
	lock, err := os.OpenFile(m.Root+"/lock", os.O_CREATE|os.O_RDWR, 0600)
	check(err)
	defer lock.Close()
	require(syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil, "Платформа занята. Повторите проверку позже")
	// Read only the committed registry. Do not recover services or collect objects.
	raw, e := os.ReadFile(m.Root + "/state.json")
	require(e == nil, "Нет доступного пакета для проверки")
	var state State
	decode(raw, &state)
	r, ok := state.Active[engine]
	require(ok && r.Meta.ID == engine && state.Schema == 1, "Установленный пакет не поддерживает эту стратегию")
	verifier := Manager{State: state, Root: m.Root, SDK: m.SDK, ABI: m.ABI}
	verifier.integrity(r)
	base := filepath.Join(m.Root, "objects", r.Hash)
	signed := func(path string) string {
		require(r.Meta.Files[path] != "", "В пакете отсутствует %s", path)
		return filepath.Join(base, path)
	}
	// The engines resolve paths and reopen lists after dropping privileges.
	// Keep the registry and package trees private. Stage only validated inputs.
	parent, gid := m.Root, os.Getgid()
	if runtime.GOOS == "android" {
		parent, gid = "/data/local/tmp", 2147483647
	}
	work, err := os.MkdirTemp(parent, ".check-")
	check(err)
	defer func() { check(os.RemoveAll(work)) }()
	stage, err := os.OpenRoot(work)
	check(err)
	defer stage.Close()
	binary, args := strategyArgs(entry, d.Lists, signed, stage, gid)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, signed(binary), args...)
	cmd.Dir = work
	cmd.Env = []string{"PATH=/system/bin:/usr/bin:/bin", "TMPDIR=" + work}
	out := &output{limit: 65536}
	cmd.Stdout = out
	cmd.Stderr = out
	err = cmd.Run()
	require(ctx.Err() == nil, "Превышено время проверки")
	require(err == nil && !out.overflow && strings.Contains(out.buf.String(), "command line parameters verified"), "Ядро не подтвердило параметры стратегии")
	return Fields{"package": r.Meta.Name, "version": r.Meta.Version, "revision": q.Hash, "strategy": q.Text}
}

// Both pinned engines use GID 0x7fffffff after setgid. The process may
// traverse the directory and read the named files, but may not modify them.
// Use descriptors for permissions so umask 0077 cannot mask group access.
func strategyArgs(entry strategyData, lists map[string][]string, signed func(string) string, stage *os.Root, gid int) (string, []string) {
	seq := 0
	put := func(data []byte, ext string) string {
		seq++
		name := strconv.Itoa(seq) + ext
		f, err := stage.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		check(err)
		defer func() {
			if f != nil {
				f.Close()
			}
		}()
		_, err = f.Write(data)
		check(err)
		check(f.Chown(-1, gid))
		check(f.Chmod(0440))
		check(f.Close())
		f = nil
		return filepath.Join(stage.Name(), name)
	}
	binary := "bin/nfqws"
	args := []string{"--dry-run", "--qnum=23101"}
	if entry.Engine == "zapret2" {
		binary = "bin/nfqws2"
		args[1] = "--qnum=23102"
		for _, lua := range []string{"zapret-lib.lua", "zapret-antidpi.lua"} {
			path := signed("resources/lua/upstream/" + lua)
			args = append(args, "--lua-init=@"+put(read(path), ".lua"))
		}
	}
	written := map[string]string{}
	for _, arg := range entry.Args {
		k, v, _ := strings.Cut(arg, "=")
		switch k {
		case "--hostlist", "--hostlist-exclude", "--ipset", "--ipset-exclude":
			if written[v] == "" {
				written[v] = put([]byte(strings.Join(lists[v], "\n")+"\n"), ".txt")
			}
			arg = k + "=" + written[v]
		case "--hostlist-domains":
			// Inline names would otherwise be exposed by process listings.
			arg = "--hostlist=" + put([]byte(strings.ReplaceAll(v, ",", "\n")+"\n"), ".txt")
		}
		args = append(args, arg)
	}
	check(stage.Chown(".", -1, gid))
	check(stage.Chmod(".", 0710))
	return binary, args
}
