package main

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// A worker inherits the open file description, including the lock. A crash
// releases it even when the WebView and the launching CLI are already gone.
func acquire() *os.File {
	f, e := os.OpenFile(data+"/job.lock", os.O_CREATE|os.O_RDWR, 0600)
	check(e)
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		if e == syscall.EWOULDBLOCK {
			return nil
		}
		check(e)
	}
	return f
}
func busy() bool {
	f := acquire()
	if f == nil {
		return true
	}
	f.Close()
	return false
}
func resultFile(key string) string {
	require(regexp.MustCompile(`^(current|domain|v|flowseal|v_flowseal|gvonly|custom|custom_dom|((youtube|custom_yt)(_ipid)?(_gv[0-9]{1,2})?))$`).MatchString(key), "Неизвестный вид результата")
	return "results/" + key
}
func results(key string) Object { return Object{"detail": optional(data + "/" + resultFile(key))} }
func testStatus(c Config) Object {
	now := time.Now()
	var history []Object
	load("history.json", &history)
	auto := Object{"mode": fallback(c["auto_mode"], "v_flowseal"), "time": c["auto_time"], "yt": c.on("auto_yt"), "log": history}
	if len(history) > 0 {
		auto["last"] = history[0]
	}
	mode, arg, _ := strings.Cut(optional(data+"/job"), ":")
	o := Object{"running": busy(), "mode": mode, "key": optional(data + "/key"), "log": tail("job.log"), "ok": optional(data+"/outcome") == "ok", "custom": c["custom"], "time": now.Unix(), "zone": time.Local.String(), "utc_offset": now.Format("-0700"), "auto": auto}
	if mode == "custom_dom" {
		o["custom_domains"] = arg
	}
	if mode == "domain" {
		o["domains"] = arg
	}
	files, _ := os.ReadDir(data + "/results")
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), ".") {
			o["has_results_"+f.Name()] = true
		}
	}
	return o
}
func custom(text string) ([]string, Config) {
	var names []string
	blocks := Config{}
	var name string
	for l := range strings.SplitSeq(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "#") {
			name = strings.TrimSpace(l[1:])
			require(name != "" && !strings.Contains(name, "|") && !slices.Contains(names, name) && len(names) < 64, "Проверьте название своей стратегии")
			names = append(names, name)
		} else {
			require(name != "", "Добавьте #Название перед параметрами")
			blocks[name] += l + "\n"
		}
	}
	for _, n := range names {
		require(blocks[n] != "", "Нет параметров у %s", n)
		Config{"manual": blocks[n]}.compile()
	}
	return names, blocks
}
func (s *Store) testConfig(action, value string) Object {
	c := maps.Clone(s.current())
	switch action {
	case "custom_set":
		require(len(value) < 65536, "Не больше 64 КиБ")
		custom(value)
		c["custom"] = value
	case "clear":
		e := os.Remove(data + "/" + resultFile(value))
		if !os.IsNotExist(e) {
			check(e)
		}
		return testStatus(c)
	case "auto_clear":
		save("history.json", "[]")
		return testStatus(c)
	case "auto_set":
		v := strings.Split(value, "|")
		require(len(v) >= 2 && slices.Contains([]string{"youtube", "v", "flowseal", "v_flowseal"}, v[1]), "Проверьте режим")
		if v[0] == "off" {
			v[0] = ""
		} else {
			_, e := time.Parse("15:04", v[0])
			check(e)
		}
		c["auto_time"] = v[0]
		c["auto_mode"] = v[1]
		if len(v) > 2 {
			c["auto_yt"] = v[2]
		}
	case "apply":
		key, name, _ := strings.Cut(value, "|")
		resultFile(key)
		require(strings.HasPrefix(key, "youtube") || strings.HasPrefix(key, "custom_yt"), "Проверьте результат YouTube")
		c = candidate(c, key, name, "")
	default:
		panic("Неизвестное действие теста")
	}
	s.commit(c)
	return testStatus(c)
}
func (s Store) maintenance() {
	if s.Pending != nil {
		return
	}
	c := s.current()
	now := time.Now()
	h, _ := strconv.Atoi(strings.TrimPrefix(c["interval"], "h"))
	at, _ := strconv.ParseInt(c["updated"], 10, 64)
	if h > 0 && !protected(c["exclude"]) && now.Unix()-at >= int64(h*3600) {
		s.editLists("restore", "exclude", "")
	}
	day := now.Format("2006-01-02")
	if c["auto_time"] != "" && now.Format("15:04") >= c["auto_time"] && c["manual"] == "" && c["uids_mode"] != "only" && optional(data+"/last") != day {
		launch("auto")
		save("last", day)
	}
}
func targets(mode, extra string) Config {
	t := Config{}
	if mode == "domain" || mode == "custom_dom" {
		for _, host := range strings.Fields(extra) {
			host = strings.ToLower(host)
			_, err := netip.ParseAddr(host)
			require(domain.MatchString(host) && strings.Contains(host, ".") && err != nil && !strings.Contains(host, ".."), "Проверьте домен %s", host)
			t[host] = "https://" + host + "/"
		}
		require(len(t) > 0 && len(t) <= 30, "Введите от 1 до 30 доменов")
		return t
	}
	add := func(label string) {
		for l := range strings.SplitSeq(read("resources/"+label+".tsv"), "\n") {
			name, url, ok := strings.Cut(strings.TrimSpace(l), "|")
			if !ok {
				continue
			}
			if !strings.HasPrefix(url, "https://") {
				if strings.Contains(url, "://") {
					continue
				}
				url = "https://" + url
			}
			t[name] = url
		}
	}
	if mode == "current" || mode == "youtube" || mode == "gvonly" || mode == "custom_yt" {
		add("youtube")
	}
	if mode != "youtube" && mode != "gvonly" && mode != "custom_yt" {
		add("general")
	}
	return t
}
func launch(spec string) {
	mode, extra, _ := strings.Cut(spec, ":")
	require(slices.Contains([]string{"current", "domain", "v", "flowseal", "v_flowseal", "youtube", "gvonly", "custom", "custom_dom", "custom_yt", "auto"}, mode), "Неизвестный режим теста")
	require(own(), "Сначала запустите Zapret. Тест вернёт работающую стратегию.")
	require(len(spec) < 8192, "Слишком длинные параметры")
	if mode == "domain" || mode == "custom_dom" {
		targets(mode, extra)
	}
	require(settings().current()["uids_mode"] != "only", "UID теста не входит в профиль")
	if mode != "current" {
		require(!protected(settings().current()["manual"]), "Снимите отметку «Не изменять» перед перебором стратегий")
		unlock := legacyGuard()
		unlock()
	}
	f := acquire()
	require(f != nil, "Идёт тест")
	defer f.Close()
	os.Remove(data + "/cancel")
	save("job", spec)
	save("outcome", "running")
	save("job.log", "")
	file, e := os.OpenFile(data+"/job.log", os.O_APPEND|os.O_WRONLY, 0600)
	check(e)
	defer file.Close()
	exe, e := os.Executable()
	check(e)
	cmd := exec.Command(exe, "worker")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = []*os.File{f}
	cmd.Stdout = file
	cmd.Stderr = file
	check(cmd.Start())
	check(cmd.Process.Release())
}
func cancelled() bool { return optional(data+"/cancel") != "" }
func probe(url string) bool {
	client := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Get(url)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	_, e = io.Copy(io.Discard, io.LimitReader(res.Body, 32768))
	return e == nil && res.StatusCode >= 200 && res.StatusCode < 400
}
func measure(t Config, names []string) (int, string) {
	var failed []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	limit := make(chan struct{}, 8)
	for _, n := range names {
		if cancelled() {
			break
		}
		limit <- struct{}{}
		wg.Go(func() {
			defer func() { <-limit }()
			if !probe(t[n]) {
				mu.Lock()
				failed = append(failed, n)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	require(!cancelled(), "Тест остановлен пользователем")
	slices.Sort(failed)
	return len(names) - len(failed), strings.Join(failed, " ")
}
func candidate(c Config, key, name, extra string) Config {
	next := maps.Clone(c)
	next["manual"] = ""
	switch {
	case key == "gvonly":
		next = next.selectID("gv", name)
		base := strings.TrimPrefix(extra, "ipid,")
		if base == "none" {
			base = "off"
		}
		next = next.selectID("youtube", base)
		next["ipid"] = "off"
		if strings.HasPrefix(extra, "ipid,") {
			next["ipid"] = "on"
		}
	case strings.HasPrefix(key, "youtube") || strings.HasPrefix(key, "custom_yt"):
		next["ipid"] = "off"
		if strings.Contains(key, "_ipid") {
			next["ipid"] = "on"
		}
		next["gv"] = ""
		if _, id, has := strings.Cut(key, "_gv"); has {
			next = next.selectID("gv", "gVideo"+id)
		}
		if strings.HasPrefix(key, "custom_yt") {
			_, blocks := custom(c["custom"])
			body := blocks[name]
			require(body != "", "Нет своей стратегии")
			if next.on("ipid") {
				body += "--ip-id=zero\n"
			}
			if next["gv"] != "" {
				body = catalog[next["gv"]] + "\n--new\n" + body
			}
			next.edit(body)
		} else {
			next = next.selectID("youtube", name)
		}
	case strings.HasPrefix(key, "custom"):
		_, blocks := custom(c["custom"])
		require(blocks[name] != "", "Нет своей стратегии")
		next.edit(blocks[name])
	default:
		next = next.selectID("main", name)
	}
	return next
}
func evaluate(c Config, spec string, auto bool) Config {
	mode, extra, _ := strings.Cut(spec, ":")
	key := mode
	var ids []string
	switch mode {
	case "v":
		ids = choices("v")
	case "flowseal":
		ids = choices("general")
	case "v_flowseal", "domain":
		ids = append(choices("v"), choices("general")...)
	case "youtube":
		ids = choices("Yv")
	case "gvonly":
		ids = choices("gVideo")
	case "custom", "custom_dom", "custom_yt":
		ids, _ = custom(c["custom"])
	case "current":
		ids = []string{"Текущая"}
	}
	require(len(ids) > 0, "Нет стратегий для проверки")
	if mode == "youtube" || mode == "custom_yt" {
		if extra != "" {
			key += "_" + strings.ReplaceAll(extra, ",", "_")
		}
	}
	path := resultFile(key)
	save("key", key)
	t := targets(mode, extra)
	names := slices.Sorted(maps.Keys(t))
	require(len(names) > 0, "Нет адресов для проверки")
	detail := "T|" + time.Now().Format("02.01.2006 15:04") + "\nD|" + strings.Join(names, " ") + "\n"
	if mode == "gvonly" {
		detail += "G|" + strings.TrimPrefix(extra, "ipid,") + "|" + strings.ReplaceAll(extra, ",", " ") + "\n"
	}
	if mode == "youtube" || mode == "custom_yt" {
		detail += "O|" + strings.ReplaceAll(extra, ",", " ") + "\n"
	}
	initial := network()
	score := func(name string) int {
		ok, failed := measure(t, names)
		require(initial == network(), "Сеть изменилась во время теста")
		detail += fmt.Sprintf("S|%s|%d|%d|%s\n", name, ok, len(names), failed)
		fmt.Printf("%s → %d/%d\n", name, ok, len(names))
		save(path, detail)
		return ok
	}
	best, top, original, baseline := "", -1, 0, 0
	if mode == "current" {
		require(own(), "Процесс остановлен")
		fmt.Println("==> Проверяем текущую стратегию")
		score(ids[0])
		require(own(), "Процесс завершился во время проверки")
		return c
	}
	if auto {
		original, _ = measure(t, names)
	}
	fmt.Println("==> Контрольный тест без Zapret")
	stop()
	baseline = score("Контрольный тест без Zapret")
	for i, name := range ids {
		require(!cancelled(), "Тест остановлен пользователем")
		fmt.Printf("==> [%d/%d] %s\n", i+1, len(ids), name)
		var next Config
		err := attempt(func() { next = candidate(c, key, name, extra); next.compile() })
		if err != nil {
			fmt.Println("Пропуск:", err)
			continue
		}
		stop()
		if err = attempt(func() { start(next) }); err != nil {
			fmt.Println("Ошибка запуска:", err)
			stop()
			continue
		}
		require(own(), "Процесс завершился во время проверки")
		ok := score(name)
		require(own(), "Процесс завершился во время проверки")
		if ok > top {
			best = name
			top = ok
		}
	}
	require(top >= 0, "Нет успешно запущенных вариантов")
	if auto {
		verdict := "kept"
		if top > original+1 && top > baseline {
			verdict = "applied"
			c = candidate(c, key, best, extra)
		}
		var history []Object
		load("history.json", &history)
		history = append([]Object{{"mode": mode, "at": time.Now().Unix(), "result": verdict, "best": best, "best_ok": top, "cur_ok": original, "total": len(names)}}, history...)
		save("history.json", encode(history[:min(len(history), 20)]))
	}
	return c
}
func worker(s Store) {
	spec := read(data + "/job")
	c := s.current()
	err := attempt(func() {
		require(own(), "Процесс остановлен")
		if spec == "auto" {
			require(c["manual"] == "", "Автоподбор не меняет ручную стратегию")
			mode := fallback(c["auto_mode"], "v_flowseal")
			require(mode == "youtube" || c["main"] != "", "Основная стратегия выключена")
			next := evaluate(c, mode, true)
			if c.on("auto_yt") && mode != "youtube" && c["youtube"] != "" {
				stop()
				start(next)
				next = evaluate(next, "youtube", true)
			}
			require(!cancelled(), "Автоподбор отменён")
			c = next
		} else if spec == "youtube:gvall" || spec == "youtube:ipid,gvall" || spec == "custom_yt:gvall" || spec == "custom_yt:ipid,gvall" {
			ids := append([]string{""}, choices("gVideo")...)
			for i, id := range ids {
				require(!cancelled(), "Тест отменён")
				fmt.Printf("==> Тест %d из %d: %s\n", i+1, len(ids), fallback(id, "без gVideo"))
				x := strings.Replace(spec, "gvall", strings.Replace(id, "gVideo", "gv", 1), 1)
				evaluate(c, strings.TrimRight(x, ",:"), false)
			}
		} else {
			evaluate(c, spec, false)
		}
	})
	if spec != "current" {
		fmt.Println("==> Тест завершён. Восстанавливаем настройки")
		if e := attempt(func() { stop(); start(c); s.Profiles[s.Profile] = c; s.persist() }); e != nil {
			err = fmt.Errorf("Восстановление: %v", e)
			if re := attempt(func() { stop(); start(s.current()) }); re != nil {
				fmt.Println("Повторный запуск:", re)
			}
		}
	}
	if err != nil {
		fmt.Println(err)
		save("outcome", "error")
		return
	}
	save("outcome", "ok")
}
