package main

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

func sorted[T any](items map[string]T) []string { return slices.Sorted(maps.Keys(items)) }
func attempt(f func()) (err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("%v", e)
		}
	}()
	f()
	return nil
}

type output struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (o *output) Write(b []byte) (int, error) {
	n := min(len(b), o.limit-o.buf.Len())
	o.buf.Write(b[:n])
	o.overflow = o.overflow || n < len(b)
	return len(b), nil
}
func (m *Manager) run(id, verb, method string) (string, error) {
	return m.invoke(id, verb, method, nil)
}
func (m *Manager) invoke(id, verb, method string, args []string) (string, error) {
	r, ok := m.Active[id]
	require(ok, "not installed: %s", id)
	dir := m.Root + "/objects/" + r.Hash
	// Even a status query executes privileged code. Never launch an altered entry point.
	if e := attempt(func() {
		require(digest(read(dir+"/bin/control")) == r.Meta.Files["bin/control"], "damaged control: %s", id)
	}); e != nil {
		return "", e
	}
	data := m.Root + "/data/" + id
	mkdir(data)
	timeout := 10 * time.Second
	if r.Meta.Maintenance {
		timeout = 40 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, dir+"/bin/control", verb, method)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/system/bin:/system/xbin:/usr/bin:/bin", "ZM_DATA=" + data, "ZM_MODE=" + m.Settings[id].Mode, "ZM_ID=" + id}
	cmd.Stdin = bytes.NewReader(encode(map[string]any{"settings": m.Settings[id].Values, "lists": m.Lists, "args": args, "auto": m.Settings[id].Auto, "desired": m.Desired[id]}))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out := &output{limit: 8192}
	if verb == "rpc" {
		out.limit = 1 << 20
	}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	if out.overflow && verb == "rpc" {
		return "", fmt.Errorf("adapter RPC output exceeds 1 MiB")
	}
	return strings.TrimSpace(out.buf.String()), err
}
func (m *Manager) status(id string) string {
	_, e := m.run(id, "status", "")
	if e == nil {
		return "running"
	}
	if code, ok := e.(*exec.ExitError); ok && code.ExitCode() == 4 {
		return "busy"
	}
	if code, ok := e.(*exec.ExitError); ok && code.ExitCode() == 3 {
		return "stopped"
	}
	return "error"
}
func (m *Manager) ready(id string) bool {
	for _, key := range m.Active[id].Meta.Required {
		if strings.TrimSpace(m.Settings[id].Values[key]) == "" {
			return false
		}
	}
	return true
}
func (m *Manager) resources(id string) []string {
	p := m.Active[id].Meta
	res := slices.Concat(p.Resources, p.Modes[m.Settings[id].Mode])
	if id == "zapret" || id == "zapret2" {
		res = append(res, "dpi")
	}
	return res
}
func (m *Manager) conflict(a, b string) string {
	if a == b {
		return ""
	}
	if slices.Contains(m.Active[a].Meta.Conflicts, b) || slices.Contains(m.Active[b].Meta.Conflicts, a) {
		return "совместный запуск запрещён пакетом"
	}
	for _, x := range m.resources(a) {
		for _, y := range m.resources(b) {
			if x == y || strings.HasPrefix(x, y+":") || strings.HasPrefix(y, x+":") {
				return x + " / " + y
			}
		}
	}
	return ""
}
func (m *Manager) live() map[string]bool {
	live := map[string]bool{}
	for id := range m.Active {
		s := m.status(id)
		require(s != "error", "%s: unknown status", id)
		if s == "running" || s == "busy" {
			live[id] = true
		}
	}
	return live
}
func (m *Manager) checkSet(target map[string]bool) {
	for _, id := range sorted(target) {
		p, ok := m.Active[id]
		require(ok && m.ready(id), "configuration required: %s", id)
		require(!p.Meta.EditorOnly, "%s · доступен только редактор", p.Meta.Name)
		for dep := range p.Meta.Dependencies {
			require(target[dep], "%s requires running %s", id, dep)
		}
		for b := range target {
			if c := m.conflict(id, b); c != "" {
				panic(fmt.Errorf("Конфликт запуска %s ↔ %s: %s", p.Meta.Name, m.Active[b].Meta.Name, c))
			}
		}
	}
}
func (m *Manager) log(line string) {
	path := m.Root + "/events"
	if st, e := os.Stat(path); e == nil && st.Size() > 128<<10 {
		_ = os.Rename(path, path+".old")
	}
	if f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); e == nil {
		defer f.Close()
		fmt.Fprintln(f, time.Now().Format(time.RFC3339), line)
	}
}
func (m *Manager) move(target map[string]bool, restart string) {
	m.checkSet(target)
	order := m.order()
	step := func(id, action, want string) {
		phase := "starting"
		if action == "stop" {
			phase = "stopping"
		}
		require(m.status(id) != "busy", "%s · дождитесь завершения фоновой операции", id)
		m.phase(id, phase)
		m.log("control " + action + " " + id)
		out, e := m.run(id, action, "")
		require(e == nil, "%s %s: %v %s", action, id, e, out)
		require(m.status(id) == want, "%s %s: expected %s", action, id, want)
	}
	live := m.live()
	for _, id := range slices.Backward(order) {
		if live[id] && (!target[id] || id == restart) {
			step(id, "stop", "stopped")
			delete(live, id)
		}
	}
	for _, id := range order {
		if target[id] && !live[id] {
			m.integrity(m.Active[id])
			step(id, "start", "running")
		}
	}
}
func (m *Manager) recover() {
	if m.Pending == nil {
		return
	}
	m.log("recover")
	m.move(m.Pending, "")
	m.Pending = nil
	m.save()
}
func (m *Manager) action(id, verb string) {
	require(m.Active[id].Hash != "", "not installed: %s", id)
	require(m.status(id) != "busy", "%s · дождитесь завершения фоновой операции", id)
	live := m.live()
	target := maps.Clone(live)
	restart := ""
	if verb == "stop" {
		delete(target, id)
	} else {
		if verb == "restart" {
			restart = id
			for a := range live {
				_, depends := m.Active[a].Meta.Dependencies[id]
				require(!depends, "%s requires %s", a, id)
			}
		}
		wanted := map[string]bool{}
		var add func(string)
		add = func(key string) {
			if wanted[key] {
				return
			}
			wanted[key] = true
			for d := range m.Active[key].Meta.Dependencies {
				add(d)
			}
		}
		add(id)
		if verb == "switch" {
			for a := range wanted {
				for b := range live {
					if m.conflict(a, b) != "" {
						delete(target, b)
					}
				}
			}
		}
		maps.Copy(target, wanted)
	}
	m.checkSet(target)
	m.Pending = live
	m.save()
	if err := attempt(func() { m.move(target, restart) }); err != nil {
		m.Errors[id] = err.Error()
		if re := attempt(m.recover); re != nil {
			panic(fmt.Errorf("%v; recovery: %v", err, re))
		}
		panic(err)
	}
	m.Pending = nil
	for a := range live {
		if !target[a] {
			delete(m.Desired, a)
		}
	}
	if verb == "stop" {
		delete(m.Desired, id)
	} else {
		for a := range target {
			if !live[a] || a == id {
				m.Desired[a] = true
				delete(m.Errors, a)
			}
		}
	}
	delete(m.Errors, id)
	m.save()
}
func (m *Manager) tick(boot bool) {
	if boot {
		// Desired state only survives a service crash within the same Android boot.
		m.Desired = map[string]bool{}
		m.save()
	}
	now := time.Now()
	slot := now.Format("2006-01-02T15")
	for _, id := range m.order() {
		pref := m.Settings[id]
		if m.Active[id].Meta.EditorOnly {
			continue
		}
		if m.Active[id].Meta.Maintenance && m.status(id) == "running" {
			if err := attempt(func() {
				m.checkSet(m.live())
				m.integrity(m.Active[id])
				out, e := m.run(id, "tick", "")
				require(e == nil, "%s: %v %s", id, e, out)
			}); err != nil {
				m.log(err.Error())
				m.Errors[id] = err.Error()
				m.save()
			}
		}
		scheduled := pref.Hour == now.Hour() && pref.Last != slot
		if !(boot && pref.Auto || scheduled || m.Desired[id] && m.status(id) == "stopped") {
			continue
		}
		err := attempt(func() { m.action(id, "start") })
		if err != nil {
			m.log(err.Error())
			m.Errors[id] = err.Error()
			if m.Pending != nil {
				panic(err)
			}
		} else if scheduled {
			pref.Last = slot
		}
		m.save()
	}
}
