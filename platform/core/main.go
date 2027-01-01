package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

type Archive struct {
	Size       int
	ID, SHA256 string
	Revision   int
}

func (m *Manager) phase(id, phase string) {
	atomic(m.Root+"/activity", encode(Fields{"ID": id, "state": phase}))
}

type Request struct {
	Op, ID, Method, Mode, Text, URL string
	Values, Approve                 Fields
	Auto                            bool
	Hour                            int
	Args                            []string
	Hash                            string
	Page                            int
	Archives                        []Archive
	Backup                          Config
}

func (m *Manager) snapshot() any {
	status, issues := Fields{}, Fields{}
	owners := Fields{}
	for _, id := range sorted(m.Active) {
		status[id] = m.status(id)
		if status[id] == "running" || status[id] == "busy" {
			for _, r := range m.resources(id) {
				owners[r] = id
			}
		}
	}
	for id := range m.Active {
		if status[id] == "stopped" && !m.ready(id) {
			status[id] = "needs_config"
		}
		for _, b := range sorted(m.Active) {
			if c := m.conflict(id, b); c != "" && (status[b] == "running" || status[b] == "busy") {
				issues[id] += m.Active[b].Meta.Name + " (" + c + ") "
				if status[id] == "stopped" {
					status[id] = "conflict"
				}
			}
		}
		if m.Errors[id] != "" && status[id] == "stopped" {
			status[id] = "error"
		}
	}
	logs, _ := os.ReadFile(m.Root + "/events")
	mem, _ := os.ReadFile("/proc/meminfo")
	load, _ := os.ReadFile("/proc/loadavg")
	versions := Fields{}
	for id, p := range m.Previous {
		versions[id] = p.Meta.Version
	}
	var scheduler string
	if st, e := os.Stat(m.Root + "/tick"); e == nil && time.Since(st.ModTime()) < 150*time.Second {
		scheduler = st.ModTime().Format(time.RFC3339)
	}
	return map[string]any{"recovery": m.RecoveryError, "pending": sorted(m.Pending), "warnings": m.warnings(status), "scheduler": scheduler, "timezone": time.Local.String(), "api": 1, "sdk": m.SDK, "abi": m.ABI, "packages": m.Active, "rollback": versions, "config": m.Config, "desired": m.Desired, "status": status, "errors": m.Errors, "conflicts": issues, "owners": owners, "logs": string(logs), "memory": string(mem), "load": string(load), "time": time.Now().Format(time.RFC3339)}
}
func (m *Manager) dispatch(q Request, input io.Reader) any {
	id := q.ID
	switch q.Op {
	case "snapshot":
		return m.snapshot()
	case "backup":
		return m.Config
	case "restore":
		c := q.Backup
		require(c.Schema == 1 && c.Settings != nil && len(c.Lists) <= 262144, "invalid backup")
		for key, p := range c.Settings {
			require(idPattern.MatchString(key) && p != nil && p.Values != nil && p.Hour >= -1 && p.Hour <= 23, "invalid preferences")
		}
		for _, pref := range c.Settings {
			for k, v := range pref.Values {
				require(idPattern.MatchString(k) && len(v) <= 65536, "invalid setting %s", k)
			}
		}
		for key := range m.Active {
			require(m.status(key) == "stopped" && !m.Desired[key], "stop %s first", key)
		}
		m.Config = c
		for _, r := range m.Active {
			m.configure(r.Meta)
		}
	case "lists":
		require(len(q.Text) <= 262144, "list too large")
		m.Lists = q.Text
	case "inspect", "install":
		require(len(q.Archives) > 0 && len(q.Archives) <= 16, "select 1–16 packages")
		var inspected []map[string]any
		seen := map[string]bool{}
		total := 0
		for _, a := range q.Archives {
			require(a.Size > 0 && a.Size <= 128<<20, "invalid archive size")
			total += a.Size
			require(total <= 256<<20, "batch too large")
			b := make([]byte, a.Size)
			_, e := io.ReadFull(input, b)
			check(e)
			hash := digest(b)
			require(a.SHA256 == "" || a.SHA256 == hash, "archive SHA-256 mismatch")
			// Approval is bound to the exact ZIP inspected by the native confirmation dialog.
			if q.Op == "install" && q.Approve[hash] != "" {
				require(idPattern.MatchString(a.ID) && a.SHA256 == hash, "invalid approval")
				if m.Pins[a.ID] == "" {
					m.Pins[a.ID] = q.Approve[hash]
				}
			}
			if q.Op == "install" {
				m.phase(a.ID, "updating")
			}
			r := m.stage(b, q.Op == "inspect")
			p := r.Meta
			require(!seen[p.ID] && (a.ID == "" || a.ID == p.ID) && (a.Revision == 0 || a.Revision == p.Revision), "unexpected or duplicate package: %s", p.ID)
			seen[p.ID] = true
			inspected = append(inspected, map[string]any{"ID": p.ID, "Name": p.Name, "Version": p.Version, "Publisher": p.Publisher, "SHA256": hash, "Revision": p.Revision, "Dependencies": p.Dependencies})
			if q.Op == "install" {
				m.replace(p.ID, r, false)
			} else {
				// Project the whole batch without executing any incoming adapter.
				m.Active[p.ID] = r
			}
		}
		m.checkInstallConflicts()
		if q.Op == "inspect" {
			return inspected
		}
		m.order()
	case "boot", "tick":
		m.tick(q.Op == "boot")
		if q.Op == "tick" {
			f, e := os.Create(m.Root + "/tick")
			check(e)
			check(f.Close())
		}
		return true
	default:
		r, ok := m.Active[id]
		require(ok, "not installed: %s", id)
		pref := m.Settings[id]
		switch q.Op {
		case "remove":
			m.replace(id, Release{}, false)
			m.order()
		case "rollback":
			prev, ok := m.Previous[id]
			require(ok, "no rollback version")
			m.phase(id, "updating")
			m.integrity(prev)
			m.replace(id, prev, true)
			m.checkInstallConflicts()
			m.order()
		case "start", "stop", "restart", "switch":
			m.action(id, q.Op)
			return true
		case "automation":
			require(!r.Meta.EditorOnly, "%s · доступен только редактор", r.Meta.Name)
			require(q.Hour >= -1 && q.Hour <= 23, "invalid hour")
			pref.Auto = q.Auto
			pref.Hour = q.Hour
		case "configure":
			require(m.status(id) == "stopped" && !m.Desired[id], "stop %s first", id)
			_, ok := r.Meta.Modes[q.Mode]
			require(ok || len(r.Meta.Modes) == 0 && q.Mode == "", "unknown mode")
			pref.Mode = q.Mode
			for k, v := range q.Values {
				_, ok := r.Meta.Settings[k]
				require(ok && len(v) <= 65536, "invalid setting %s", k)
				pref.Values[k] = v
			}
			delete(m.Errors, id)
		case "page":
			require(q.Hash == r.Hash && q.Page >= 0 && q.Page < len(r.Meta.Pages), "page changed")
			path := r.Meta.Pages[q.Page].Module
			require(path != "", "missing page module")
			m.integrity(r)
			body := read(m.Root + "/objects/" + r.Hash + "/" + path)
			require(len(body) <= 1<<20 && digest(body) == r.Meta.Files[path], "invalid page module")
			return string(body)
		case "rpc":
			require(slices.Contains(r.Meta.RPC, q.Method), "RPC denied")
			m.integrity(r)
			if q.Hash != "" {
				require(q.Hash == r.Hash, "Обновите страницу пакета")
			}
			if slices.Contains(r.Meta.ExclusiveRPC, q.Method) {
				require(m.status(id) != "busy", "Дождитесь завершения теста")
				if !r.Meta.EditorOnly {
					target := m.live()
					target[id] = true
					m.checkSet(target)
				}
			}
			out, e := m.invoke(id, "rpc", q.Method, q.Args)
			require(e == nil, "%s: %v %s", q.Method, e, out)
			return out
		case "diagnose":
			m.integrity(r)
			return m.status(id)
		default:
			panic("unknown operation")
		}
	}
	require(len(encode(m.Config)) < 900000, "settings too large")
	m.save()
	return true
}
func (m *Manager) transaction(q Request, input io.Reader) (res any) {
	mkdir(m.Root)
	if slices.Contains([]string{"catalog_verify", "catalog_cached", "catalog_plan", "catalog_trust"}, q.Op) {
		return m.catalogRequest(q)
	}
	if q.Op == "capabilities" {
		return m.capabilities()
	}
	if q.Op == "tether" {
		return m.tetherRequest(q, readTethering)
	}
	if q.Op == "library" {
		return m.libraryTransaction(q, downloadLibrary)
	}
	lock, e := os.OpenFile(m.Root+"/lock", os.O_CREATE|os.O_RDWR, 0600)
	check(e)
	defer lock.Close()
	if q.Op == "activity" {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return Fields{"state": "idle"}
		}
		require(err == syscall.EWOULDBLOCK, "cannot inspect lock")
		b, err := os.ReadFile(m.Root + "/activity")
		if err != nil {
			return Fields{"state": "busy"}
		}
		var phase Fields
		decode(b, &phase)
		return phase
	}
	check(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX))
	defer os.Remove(m.Root + "/activity")
	m.load()
	m.RecoveryError = ""
	if q.Op == "boot" {
		m.Pending = nil
	} else if q.Op != "stop" {
		if err := attempt(m.recover); err != nil {
			// Keep the journal for a later retry, but allow inspection and
			// explicit stop. Mutations still require successful recovery.
			m.RecoveryError = err.Error()
			m.log("recovery failed: " + m.RecoveryError)
			require(slices.Contains([]string{"snapshot", "backup", "page", "diagnose"}, q.Op), "recovery: %v", err)
		}
	}
	if q.Op != "snapshot" && q.Op != "tick" {
		m.log("request " + q.Op + " " + q.ID)
	}
	defer func() {
		if e := recover(); e != nil {
			switch q.Op {
			case "inspect", "install", "rollback", "remove":
				// Reload the committed registry and collect staging under flock.
				if err := attempt(m.load); err != nil {
					m.log("cleanup: " + err.Error())
				}
			}
			m.log(fmt.Sprint(e))
			panic(e)
		}
	}()
	res = m.dispatch(q, input)
	if q.Op == "remove" || q.Op == "install" || q.Op == "inspect" {
		m.load()
	}
	return
}
func main() {
	syscall.Umask(0077)
	var result any
	err := attempt(func() {
		require(os.Geteuid() == 0, "root required")
		sdk, e := exec.Command("/system/bin/getprop", "ro.build.version.sdk").Output()
		check(e)
		if zone, err := exec.Command("/system/bin/getprop", "persist.sys.timezone").Output(); err == nil {
			if loc, err := time.LoadLocation(strings.TrimSpace(string(zone))); err == nil {
				time.Local = loc
			}
		}
		level, e := strconv.Atoi(strings.TrimSpace(string(sdk)))
		check(e)
		abi, e := exec.Command("/system/bin/getprop", "ro.product.cpu.abi").Output()
		check(e)
		m := Manager{Root: "/data/adb/zm-platform", SDK: level, ABI: packageABI(string(abi))}
		input := bufio.NewReaderSize(os.Stdin, 1<<20)
		line, e := input.ReadSlice('\n')
		check(e)
		var q Request
		decode(line, &q)
		result = m.transaction(q, input)
		// Update opted-in repositories only after releasing the service lock.
		if q.Op == "tick" {
			_ = attempt(func() { m.libraryTransaction(q, downloadLibrary) })
		}
	})
	if err != nil {
		fmt.Println(string(encode(Fields{"error": err.Error()})))
		os.Exit(1)
	}
	fmt.Println(string(encode(map[string]any{"result": result})))
}
