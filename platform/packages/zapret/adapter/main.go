package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

var data = os.Getenv("ZM_DATA")
var input struct {
	Args          []string
	Auto, Desired bool
}

const old = "/data/adb/zapret-manager/state/"

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, f string, args ...any) {
	if !ok {
		panic(fmt.Sprintf(f, args...))
	}
}
func attempt(f func()) (err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("%v", e)
		}
	}()
	f()
	return nil
}
func fallback(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
func read(path string) string { b, e := os.ReadFile(path); check(e); return string(b) }
func optional(path string) string {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return ""
	}
	check(e)
	return string(b)
}
func encode(v any) string { b, e := json.Marshal(v); check(e); return string(b) }
func load(name string, dest any) {
	if raw := optional(data + "/" + name); raw != "" {
		check(json.Unmarshal([]byte(raw), dest))
	}
}
func save(name, body string) {
	dir := filepath.Dir(data + "/" + name)
	check(os.MkdirAll(dir, 0700))
	f, e := os.CreateTemp(dir, ".new-")
	check(e)
	defer os.Remove(f.Name())
	defer f.Close()
	_, e = f.WriteString(body)
	check(e)
	check(f.Sync())
	check(f.Close())
	check(os.Rename(f.Name(), data+"/"+name))
}
func tail(name string) string {
	f, err := os.Open(data + "/" + name)
	if os.IsNotExist(err) {
		return ""
	}
	check(err)
	defer f.Close()
	st, err := f.Stat()
	check(err)
	b := make([]byte, min(st.Size(), 24000))
	_, err = f.ReadAt(b, st.Size()-int64(len(b)))
	check(err)
	return string(b)
}

// Short status polls by the legacy manager also take manager.lock. Wait for
// them, but never start without owning the lock or bypass dpi.desired.
func waitLegacy(f *os.File, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err != syscall.EWOULDBLOCK && err != syscall.EINTR || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
func legacyGuard() func() {
	f, e := os.Open(old + "manager.lock")
	if e != nil && !os.IsNotExist(e) {
		check(e)
	}
	if f != nil {
		if err := waitLegacy(f, 5*time.Second); err != nil {
			f.Close()
			if err == syscall.EWOULDBLOCK {
				panic("Старый менеджер выполняет операцию. Повторите позже.")
			}
			check(err)
		}
	}
	fields := strings.Fields(optional(old + "dpi.desired"))
	if len(fields) > 0 && fields[0] == strings.TrimSpace(read("/proc/sys/kernel/random/boot_id")) && (len(fields) != 2 || fields[1] != "off") {
		if f != nil {
			f.Close()
		}
		panic("В старом менеджере включён Zapret. Остановите его перед запуском пакета.")
	}
	return func() {
		if f != nil {
			f.Close()
		}
	}
}
func engine(action string) string {
	require(runtime.GOOS == "android", "Управление NFQUEUE доступно только на Android")
	cmd := exec.Command("/system/bin/sh", "lib/engine.sh", action)
	out, e := cmd.CombinedOutput()
	if action != "inspect" {
		require(e == nil, "%s · %v · %s", action, e, out)
	}
	return string(out)
}
func own() bool {
	fields := strings.Fields(optional(data + "/run/zapret.pid"))
	if len(fields) != 2 {
		return false
	}
	pid, e := strconv.Atoi(fields[0])
	if e != nil || pid <= 1 {
		return false
	}
	dir := "/proc/" + fields[0] + "/"
	exe, e := os.Readlink(dir + "exe")
	cwd, _ := os.Getwd()
	if e != nil || exe != cwd+"/bin/nfqws" {
		return false
	}
	b, e := os.ReadFile(dir + "stat")
	if e != nil {
		return false
	}
	parts := strings.Fields(string(b))
	return len(parts) > 21 && parts[21] == fields[1]
}
func start(c Config) {
	unlock := legacyGuard()
	defer unlock()
	require(!own(), "Запущен наш экземпляр nfqws")
	c.prepare()
	for _, name := range []string{"events", "zapret.log"} {
		if st, e := os.Stat(data + "/" + name); e == nil && st.Size() > 2<<20 {
			check(os.Rename(data+"/"+name, data+"/"+name+".old"))
		}
	}
	save("dirty", "1")
	engine("start")
	save("active.json", encode(c))
}
func stop() {
	if optional(data+"/dirty") == "" && !own() {
		return
	}
	engine("stop")
	os.Remove(data + "/active.json")
	os.Remove(data + "/dirty")
}
func change(c Config, running bool) {
	c.compile()
	if !running {
		return
	}
	var previous Config
	load("active.json", &previous)
	if maps.Equal(c, previous) && own() {
		return
	}
	stop()
	if e := attempt(func() { start(c) }); e != nil {
		re := attempt(func() {
			stop()
			if previous != nil {
				start(previous)
			}
		})
		if re != nil {
			panic(fmt.Sprintf("%v · восстановление не удалось: %v", e, re))
		}
		panic(e)
	}
}
func network() string {
	b, _ := exec.Command("/system/bin/ip", "-o", "addr", "show", "up", "scope", "global").Output()
	if strings.Contains(string(b), " wlan") {
		return "wifi"
	}
	if strings.Contains(string(b), " rmnet") {
		return "mobile"
	}
	return ""
}

type Store struct {
	Version   int
	Profiles  map[string]Config
	Profile   string
	Automatic bool
	Pending   Config
}

func settings() Store {
	var s Store
	load("config.json", &s)
	if s.Version == 0 {
		c := defaults()
		var legacy Config
		load("settings.json", &legacy)
		for k, v := range legacy {
			if k == "strategy" {
				k = "main"
			}
			if _, ok := c[k]; ok {
				c[k] = v
			}
		}
		s = Store{1, map[string]Config{"wifi": c, "mobile": maps.Clone(c)}, "wifi", false, nil}
	}
	require(s.Version == 1 && s.Profiles[s.Profile] != nil, "Неизвестный формат настроек")
	return s
}
func (s Store) current() Config { return s.Profiles[s.Profile] }
func (s Store) selected() Config {
	if s.Pending != nil {
		return s.Pending
	}
	return s.current()
}
func (s Store) persist() { save("config.json", encode(s)) }
func (s *Store) commit(c Config) {
	wasRunning := own()
	var previous Config
	if wasRunning {
		load("active.json", &previous)
	}
	change(c, wasRunning)
	s.Profiles[s.Profile] = c
	s.Pending = nil
	if e := attempt(s.persist); e != nil {
		if wasRunning && previous != nil {
			change(previous, true)
		}
		panic(e)
	}
}
func (s *Store) follow() {
	if s.Automatic && s.Pending == nil {
		if n := network(); n != "" && s.Profile != n {
			s.Profile = n
			s.commit(s.current())
		}
	}
}
func (s Store) status() Object {
	c := s.selected()
	d := Object{
		"zapret":         "installed",
		"zapret_version": "v72.13-6-g5fa754d",
		"zapret_running": own(),
		"zapret_boot":    input.Auto,
		"strategy":       c.label(),
		"testing":        busy(),
		"pending":        s.Pending != nil,
		"pending_was":    s.current().label(),
		"gv_list":        "1 2 3 4 5 6 7 8 9 10 11 12",
		"gv":             strings.TrimPrefix(c["gv"], "gVideo"),
		"yv_off":         c["youtube"] == "",
		"yt_tcp":         c["youtube"] != "",
		"main_off":       c["main"] == "",
		"quic_yt":        c.on("quic"),
		"quic":           c.on("quic"),
		"ulist":          c.on("userlist"),
		"ulist_count":    len(strings.Fields(c["user"])),
		"ulist_on":       c.on("userlist") && c["main"] != "",
		"zdoh":           c.on("doh"),
		"zdoh_on":        c.on("doh"),
		"zdoh_doms":      "cloudflare-dns.com,dns.google,dns.comss.one,dns.quad9.net",
		"rkn_src":        c["rkn_src"],
		"rkn_on":         c.on("rkn") && c["main"] != "",
		"zmasque":        c.on("masque"),
		"zmasqueonly":    c.on("masqueonly"),
		"profile":        s.Profile,
		"automatic":      s.Automatic,
		"uids":           c["uids"],
		"uidMode":        c["uids_mode"],
		"quic_blocked":   c["block"] == "1",
	}
	if c["remaining"] != "" {
		d["flowseal"] = c["remaining"]
		d["main_fam"] = "fs"
	}
	if c.on("rkn") {
		d["rkn_count"] = strings.Count(optional(data+"/rkn-"+c["rkn_src"]), "\n")
	}
	if strings.HasPrefix(c["main"], "general") {
		d["flowseal"] = c["main"]
	}
	for _, k := range []string{"rkn", "wssize", "hdrezka", "vpnskip", "ipid"} {
		d[k] = c.on(k)
	}
	return d
}
func cat(prefix string) Object {
	items := []Object{}
	for _, k := range choices(prefix) {
		items = append(items, Object{"id": k, "label": k})
	}
	return Object{"items": items}
}
func (s Store) rpc(method string, args []string) any {
	args = append(args, "", "", "", "")
	a, b, v := args[0], args[1], args[2]
	c := maps.Clone(s.selected())
	switch method {
	case "status":
		return s.status()
	case "catalog":
		require(slices.Contains([]string{"general", "v", "Yv"}, a), "Неизвестный каталог")
		return cat(a)
	case "game":
		return Object{"active": c["game"] != "", "current": c["game"], "fake": c["gfake"], "xtreme": c.on("xtreme")}
	case "discord":
		return Object{"active": c["discord_id"] != "", "current": c["discord_id"], "current_fake": c["dfake"], "available": choices("Dv"), "script": c["script"]}
	case "parameters":
		return Object{"content": c.strategy()}
	case "ports":
		_, info := c.compile()
		return info
	case "list":
		return listInfo(c, a)
	case "lists":
		var all []Object
		for id := range lists {
			all = append(all, listInfo(c, id)["info"].(Object))
		}
		return Object{"lists": all}
	case "test_status":
		return testStatus(c)
	case "results":
		return results(a)
	case "cancel":
		require(busy(), "Нет активного теста")
		save("cancel", "1")
		return Object{}
	case "ts":
		key := a
		if _, id, ok := strings.Cut(a, ":"); ok {
			key = id
		}
		body := catalog[key]
		if strings.HasPrefix(a, "text:") {
			body = a[5:]
		}
		if a == "current" {
			body = c.strategy()
		}
		return Object{"ts": strings.Contains(body, "=ts") || strings.Contains(body, ",ts"), "parts": []string{key}}
	case "diagnostics":
		text := "Сеть: " + network() + "\n" + tail("events") + "\n" + tail("zapret.log") + "\n" + tail("job.log")
		if runtime.GOOS == "android" {
			text += "\n" + engine("inspect")
		}
		if own() {
			text += "\n" + read(data+"/run/zapret.args")
		}
		return Object{"text": text}
	case "apps":
		out, e := exec.Command("/system/bin/cmd", "package", "list", "packages", "-U", "-3").Output()
		check(e)
		return Object{"text": string(out)}
	}
	require(!busy(), "Дождитесь окончания теста или отмените его")
	if s.Pending != nil {
		require(method == "pending" || method == "select", "Сначала примените или отмените выбор стратегии")
	}
	switch method {
	case "test":
		require(c["uids_mode"] != "only", "Проверка запускается с UID root. Режим «Только выбранные UID» исключает тестовый трафик.")
		launch(a)
		return Object{"started": true}
	case "test_config":
		return s.testConfig(a, b)
	case "select":
		removed := c[a] != "" && b == "off"
		c = c.selectID(a, b)
		c.compile()
		if own() {
			s.Pending = c
			s.persist()
		} else {
			s.commit(c)
		}
		result := s.status()
		result["removed"] = removed
		return result
	case "pending":
		require(s.Pending != nil, "Нет изменений")
		switch a {
		case "cancel":
			s.Pending = nil
			s.persist()
		case "apply":
			s.commit(c)
		default:
			panic("Неизвестное действие")
		}
	case "save_parameters":
		require(len(a) <= 65536 && strings.TrimSpace(a) != "", "Проверьте размер стратегии")
		c.edit(a)
		args, _ := c.compile()
		require(len(args) > 0, "Нет параметров nfqws")
		s.commit(c)
	case "save_ports":
		require(a == "manual" || a == "sync", "Проверьте режим портов")
		c["mode"] = a
		c["tcp"] = b
		c["udp"] = v
		s.commit(c)
		_, info := c.compile()
		info["changed"] = true
		return info
	case "option":
		key, value, _ := strings.Cut(a, ":")
		if key != "vpnskip" && key != "block" {
			require(c["manual"] == "", "Для ручной стратегии измените параметры в редакторе или выберите стратегию из каталога")
		}
		switch key {
		case "gv":
			if value != "off" {
				value = "gVideo" + value
			}
			c = c.selectID("gv", value)
		case "gfake", "dfake":
			require(fakeName.MatchString(value) && optional("resources/fake/"+value) != "", "Нет ресурса %s. Установите обновление ZIP.", value)
			c[key] = value
		case "xtreme":
			require(c["game"] != "", "Выберите игровую стратегию")
			c[key] = "on"
			if s.selected().on(key) {
				c[key] = "off"
			}
		case "script":
			require(slices.Contains([]string{"off", "stun4all", "quic4all", "discord-media", "discord"}, value), "Неизвестное дополнение")
			c[key] = value
		case "rkn_src":
			require(value == "z4r" || value == "tachyon", "Неизвестный источник")
			c[key] = value
		case "block":
			require(value == "1" || value == "0", "Проверьте блокировку QUIC")
			c[key] = value
		case "rkn", "userlist", "doh", "quic", "ipid", "masque", "masqueonly", "hdrezka", "vpnskip", "wssize":
			require(value == "on" || value == "off", "Ожидается переключатель")
			c[key] = value
			if key == "rkn" && c.on(key) {
				c["userlist"] = "off"
			}
			if key == "userlist" && c.on(key) {
				c["rkn"] = "off"
			}
		default:
			panic("Неизвестная настройка: " + key)
		}
		if c.on("rkn") && (key == "rkn" || key == "rkn_src") {
			updateRKN(c)
		}
		s.commit(c)
	case "profile":
		require(s.Pending == nil, "Сначала примените выбор")
		require(a == "wifi" || a == "mobile", "Неизвестный профиль")
		s.Profile = a
		s.Automatic = b == "on"
		s.commit(s.current())
	case "uids":
		require(a == "exclude" || a == "only" || a == "all", "Проверьте режим UID")
		ids := strings.Fields(b)
		if a == "all" {
			ids = nil
		} else {
			require(len(ids) > 0 && len(ids) <= 256, "Нужно от 1 до 256 UID")
		}
		seen := map[int]bool{}
		for _, id := range ids {
			n, e := strconv.Atoi(id)
			require(e == nil && n >= 10000 && n <= 2147483647 && !seen[n] && strconv.Itoa(n) == id, "Недопустимый или повторный UID %s", id)
			seen[n] = true
		}
		c["uids_mode"] = a
		c["uids"] = strings.Join(ids, "\n")
		if len(ids) > 0 {
			c["uids"] += "\n"
		}
		s.commit(c)
	case "save_list", "restore":
		return s.editLists(method, a, b)
	default:
		panic("Метод не поддерживается")
	}
	return s.status()
}
func run() any {
	require(data != "" && filepath.IsAbs(data) && len(os.Args) > 1, "Нет каталога данных")
	op := os.Args[1]
	if op == "status" {
		if busy() {
			os.Exit(4)
		}
		if !own() {
			if optional(data+"/dirty") != "" {
				stop()
			}
			os.Exit(3)
		}
		return nil
	}
	if op == "stop" {
		require(!busy(), "Идёт тест")
		stop()
		return nil
	}
	check(json.Unmarshal([]byte(read("config/catalog.json")), &catalog))
	if b, e := exec.Command("/system/bin/getprop", "persist.sys.timezone").Output(); e == nil {
		if z, e := time.LoadLocation(strings.TrimSpace(string(b))); e == nil {
			time.Local = z
		}
	}
	s := settings()
	if op == "worker" {
		worker(s)
		return nil
	}
	check(json.NewDecoder(os.Stdin).Decode(&input))
	switch op {
	case "start":
		require(!busy(), "Идёт тест")
		s.follow()
		if optional(data+"/outcome") == "running" {
			save("outcome", "interrupted")
		}
		if e := attempt(func() { start(s.current()) }); e != nil {
			stop()
			panic(e)
		}
		s.persist()
	case "tick":
		if !busy() && own() {
			if optional(data+"/outcome") == "running" {
				// A worker disappeared without its final restore. Never keep a trial profile.
				change(s.current(), true)
				save("outcome", "interrupted")
			}
			s.follow()
			if attempt(func() { engine("check") }) != nil {
				stop()
				start(s.current())
			}
			s.maintenance()
		}
	case "rpc":
		return s.rpc(os.Args[2], input.Args)
	default:
		panic("Неизвестное действие")
	}
	return nil
}
func main() {
	syscall.Umask(0077)
	var result any
	if err := attempt(func() { result = run() }); err != nil {
		if len(os.Args) > 1 && os.Args[1] == "rpc" {
			result = Object{"error": err.Error()}
		} else {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if result != nil {
		fmt.Println(encode(result))
	}
}

var protected = regexp.MustCompile(`(?i)#\s*nochange`).MatchString
