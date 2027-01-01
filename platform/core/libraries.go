package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Libraries contain data only. Remote content is never checked out, installed,
// evaluated, or used to derive a local path. Keep two revisions in one commit.
type strategyData struct {
	Engine string
	Args   []string
}
type libraryData struct {
	Schema     int
	Strategies map[string]strategyData
	Lists      map[string][]string
}
type libraryVersion struct {
	Revision string
	Data     libraryData
}
type libraryInfo struct {
	URL, Ref, Kind, Folder  string
	Enabled, Selected, Auto bool
	Last                    int64
	Error                   string
}
type library struct {
	libraryInfo
	Active, Previous libraryVersion
}
type libraries map[string]*library

var repoName = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9][a-zA-Z0-9-]{0,38})/([a-zA-Z0-9_][a-zA-Z0-9._-]{0,99})$`)
var revisionID = regexp.MustCompile(`^[a-f0-9]{40}$`)
var listDomain = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]{0,62}\.)+[A-Za-z0-9-]{2,63}$`)
var argValue = regexp.MustCompile(`^[A-Za-z0-9_+.,:-]{1,192}$`)

func pathParts(value string) string {
	require(value != "" && len(value) <= 150, "Укажите ветку, тег или каталог")
	for _, s := range strings.Split(value, "/") {
		require(filePattern.MatchString(s) && !strings.HasPrefix(s, ".") && !strings.Contains(s, "..") && !strings.HasSuffix(s, ".lock") && !strings.HasSuffix(s, "."), "Недопустимый путь Git")
	}
	return value
}
func (l *library) source() string {
	match := repoName.FindStringSubmatch(l.URL)
	require(match != nil, "Нужен HTTPS-адрес публичного репозитория GitHub")
	pathParts(l.Ref)
	if l.Folder != "" {
		pathParts(l.Folder)
	}
	require(l.Kind == "heads" || l.Kind == "tags", "Выберите ветку или тег")
	return match[1] + "/" + match[2]
}

func (d libraryData) validate() {
	require(d.Schema == 1 && len(d.Strategies) > 0 && len(d.Strategies) <= 128 && len(d.Lists) <= 32, "Неверный формат библиотеки")
	for name, entries := range d.Lists {
		require(idPattern.MatchString(name) && len(entries) > 0 && len(entries) <= 8192, "Некорректный список")
		for _, v := range entries {
			_, errIP := netip.ParseAddr(v)
			_, errNet := netip.ParsePrefix(v)
			require(len(v) <= 253 && !strings.Contains(v, "%") && (listDomain.MatchString(v) || errIP == nil || errNet == nil), "Неверный адрес в списке %s", name)
		}
	}
	for name, item := range d.Strategies {
		require(idPattern.MatchString(name) && len(item.Args) > 0 && len(item.Args) <= 256, "Неверная запись стратегии")
		require(item.Engine == "zapret" || item.Engine == "zapret2", "Стратегия %s требует неизвестное ядро", name)
		filter, action := false, false
		for _, arg := range item.Args {
			k, v, ok := strings.Cut(arg, "=")
			require(ok && argValue.MatchString(v), "Недопустимый параметр в %s", name)
			switch k {
			case "--filter-tcp", "--filter-udp":
				for _, pair := range strings.Split(v, ",") {
					a, b, rangePort := strings.Cut(pair, "-")
					x, e := strconv.ParseUint(a, 10, 16)
					require(e == nil && x > 0, "Неверный порт в %s", name)
					if rangePort {
						y, e := strconv.ParseUint(b, 10, 16)
						require(e == nil && y >= x, "Неверный диапазон в %s", name)
					}
				}
				filter = true
			case "--hostlist", "--hostlist-exclude", "--ipset", "--ipset-exclude":
				list := d.Lists[v]
				require(len(list) > 0, "В %s отсутствует список %s", name, v)
				for _, entry := range list {
					_, ip := netip.ParseAddr(entry)
					_, subnet := netip.ParsePrefix(entry)
					require(strings.HasPrefix(k, "--ipset") == (ip == nil || subnet == nil), "Список %s не подходит для %s", v, name)
				}
			case "--filter-l7", "--hostlist-domains":
			case "--dpi-desync", "--dpi-desync-repeats", "--dpi-desync-ttl", "--dpi-desync-split-pos", "--dpi-desync-fooling":
				require(item.Engine == "zapret", "Параметр %s не поддерживается ядром %s", k, item.Engine)
				action = action || k == "--dpi-desync"
			case "--lua-desync":
				require(item.Engine == "zapret2" && slices.Contains([]string{"fake", "multisplit", "multidisorder", "fakedsplit", "fakeddisorder", "hostfakesplit"}, v), "Допустимы только встроенные функции Zapret2")
				action = true
			default:
				panic("Библиотека содержит неподдерживаемый параметр")
			}
		}
		require(filter && action, "В %s нужны фильтр портов и действие", name)
	}
}

type fetchLibrary func(context.Context, string) []byte

func downloadLibrary(ctx context.Context, address string) []byte {
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	check(err)
	req.Header.Set("User-Agent", "Zapret-Manager-Android")
	resp, err := client.Do(req)
	if err != nil {
		require(ctx.Err() == nil, "Истекло время проверки GitHub")
		panic("Не удалось подключиться к GitHub")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		if req.URL.Hostname() == "raw.githubusercontent.com" {
			panic("В выбранном каталоге нет strategies.json")
		}
		panic("Репозиторий, ветка или тег не найдены")
	case http.StatusTooManyRequests:
		panic("Превышен лимит запросов GitHub. Повторите проверку позже")
	case http.StatusForbidden:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			panic("Превышен лимит запросов GitHub. Повторите проверку позже")
		}
		panic("GitHub отказал в доступе. Проверьте, что репозиторий открыт")
	default:
		require(resp.StatusCode < 300 || resp.StatusCode >= 400, "GitHub перенаправил запрос. Проверьте адрес репозитория")
		require(resp.StatusCode < 500, "GitHub временно недоступен. Повторите проверку позже")
		panic(fmt.Sprintf("GitHub вернул HTTP %d", resp.StatusCode))
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (512<<10)+1))
	require(err == nil, "Не удалось прочитать ответ GitHub")
	require(len(b) <= 512<<10, "Ответ GitHub превышает 512 КиБ")
	return b
}
func (l *library) update(fetch fetchLibrary) {
	repo := l.source()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	type object struct{ SHA, Type string }
	var response struct{ Object object }
	base := "https://api.github.com/repos/" + repo + "/git/"
	readRef := func(path string) object {
		response.Object = object{}
		body := fetch(ctx, base+path)
		require(json.Unmarshal(body, &response) == nil && revisionID.MatchString(response.Object.SHA), "Не удалось определить ревизию")
		return response.Object
	}
	commit := readRef("ref/" + l.Kind + "/" + l.Ref)
	if commit.Type == "tag" {
		commit = readRef("tags/" + commit.SHA)
	}
	require(commit.Type == "commit", "Ссылка не указывает на коммит")
	if commit.SHA != l.Active.Revision {
		folder := ""
		if l.Folder != "" {
			folder = l.Folder + "/"
		}
		raw := fetch(ctx, "https://raw.githubusercontent.com/"+repo+"/"+commit.SHA+"/"+folder+"strategies.json")
		var next libraryData
		if attempt(func() { decode(raw, &next) }) != nil {
			panic("Некорректный strategies.json")
		}
		next.validate()
		l.Previous = l.Active
		l.Active = libraryVersion{commit.SHA, next}
	}
	l.Error = ""
	l.Last = time.Now().Unix()
}
func (l *library) changes() []string {
	var changes []string
	compare := func(kind string, current, old map[string]string) {
		for _, k := range sorted(current) {
			if old[k] == "" {
				changes = append(changes, "+ "+kind+k)
			} else if current[k] != old[k] {
				changes = append(changes, "~ "+kind+k)
			}
		}
		for _, k := range sorted(old) {
			if current[k] == "" {
				changes = append(changes, "− "+kind+k)
			}
		}
	}
	index := func(d libraryData) (Fields, Fields) {
		strategies, lists := Fields{}, Fields{}
		for k, v := range d.Strategies {
			strategies[k] = digest(encode(v))
		}
		for k, v := range d.Lists {
			lists[k] = digest(encode(v))
		}
		return strategies, lists
	}
	a, b := index(l.Active.Data)
	c, d := index(l.Previous.Data)
	compare("стратегия ", a, c)
	compare("список ", b, d)
	return changes
}
func (m *Manager) libraries() libraries {
	l := libraries{}
	b, e := os.ReadFile(m.Root + "/git-libraries.json")
	if !os.IsNotExist(e) {
		check(e)
		decode(b, &l)
	}
	return l
}

const libraryCacheLimit = 8 << 20

// Measure the revision cache separately from transient error messages.
// This permits reporting a failed scheduled update even when the cache is full.
func libraryCache(store libraries) []byte {
	raw := encode(store)
	size := len(raw)
	for _, l := range store {
		if l.Error != "" {
			size -= len(encode(l.Error)) - 2
		}
	}
	require(size <= libraryCacheLimit, "Кеш библиотек превышает 8 МиБ")
	return raw
}
func (m *Manager) saveLibraries(l libraries) {
	atomic(m.Root+"/git-libraries.json", libraryCache(l))
}
func (m *Manager) libraryRequest(q Request, fetch fetchLibrary) any {
	store := m.libraries()
	if q.Method == "list" {
		rows := []any{}
		for _, id := range sorted(store) {
			l := store[id]
			rows = append(rows, struct {
				libraryInfo
				ID, Revision string
				Rollback     bool
				Count        int
			}{l.libraryInfo, id, l.Active.Revision, l.Previous.Revision != "", len(l.Active.Data.Strategies)})
		}
		return rows
	}
	if q.Method == "check" {
		return m.checkStrategy(store[q.ID], q)
	}
	if q.Method == "selected" {
		require(q.Mode == "zapret" || q.Mode == "zapret2", "Неверное ядро")
		var found []string
		for _, id := range sorted(store) {
			l := store[id]
			if l.Enabled && l.Selected {
				for _, name := range sorted(l.Active.Data.Strategies) {
					if l.Active.Data.Strategies[name].Engine == q.Mode {
						found = append(found, id+"/"+name)
					}
				}
			}
		}
		return found
	}
	id := q.ID
	require(idPattern.MatchString(id), "Недопустимое имя библиотеки")
	l := store[id]
	if q.Method == "add" {
		require(l == nil && len(store) < 16, "Имя занято или достигнут лимит 16 библиотек")
		l = &library{libraryInfo: libraryInfo{URL: strings.TrimSuffix(strings.TrimSuffix(q.Text, "/"), ".git"), Kind: q.Mode, Ref: q.Values["ref"], Folder: q.Values["folder"], Enabled: true}}
		l.update(fetch)
		store[id] = l
	} else {
		require(l != nil, "Библиотека не найдена")
		switch q.Method {
		case "changes":
			return l.changes()
		case "update":
			l.update(fetch)
		case "enable":
			l.Enabled = q.Auto
		case "auto":
			l.Auto = q.Auto
		case "select":
			l.Selected = q.Auto
		case "rollback":
			require(l.Previous.Revision != "", "Нет предыдущей ревизии")
			l.Previous, l.Active = l.Active, l.Previous
			l.Auto = false
			l.Error = ""
		case "remove":
			delete(store, id)
		default:
			panic("Неизвестная операция библиотеки")
		}
	}
	m.saveLibraries(store)
	return true
}

func (m *Manager) updateDueLibrary(fetch fetchLibrary) {
	store := m.libraries()
	for _, id := range sorted(store) {
		l := store[id]
		if !l.Enabled || !l.Auto || time.Since(time.Unix(l.Last, 0)) < 24*time.Hour {
			continue
		}
		// Do not let an oversized revision block later libraries every tick.
		previous := *l
		var raw []byte
		if err := attempt(func() {
			l.update(fetch)
			raw = libraryCache(store)
		}); err != nil {
			*l = previous
			l.Last = time.Now().Unix()
			l.Error = fmt.Sprint(err)
			raw = libraryCache(store)
		}
		atomic(m.Root+"/git-libraries.json", raw)
		return // Bound the time spent by a single scheduler tick.
	}
}

// A slow Git host must not hold the service registry lock.
func (m *Manager) libraryTransaction(q Request, fetch fetchLibrary) any {
	if q.Op == "tick" {
		if _, err := os.Stat(m.Root + "/git-libraries.json"); os.IsNotExist(err) {
			return nil
		}
	}
	lock, err := os.OpenFile(m.Root+"/git-libraries.lock", os.O_CREATE|os.O_RDWR, 0600)
	check(err)
	defer lock.Close()
	flags := syscall.LOCK_EX
	if q.Op == "tick" {
		flags |= syscall.LOCK_NB
	}
	check(syscall.Flock(int(lock.Fd()), flags))
	if q.Op == "tick" {
		m.updateDueLibrary(fetch)
		return nil
	}
	return m.libraryRequest(q, fetch)
}
