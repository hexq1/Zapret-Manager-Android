package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type AdapterInput struct {
	Settings map[string]string `json:"settings"`
	Args     []string          `json:"args"`
	Auto     bool              `json:"auto"`
	Desired  bool              `json:"desired"`
}

type AndroidApp struct {
	Package string `json:"package"`
	UID     int    `json:"uid"`
	User    int    `json:"user"`
}

func readInput() (AdapterInput, error) {
	var input AdapterInput

	b, err := io.ReadAll(io.LimitReader(os.Stdin, 4<<20))
	if err != nil {
		return input, err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return input, nil
	}

	err = json.Unmarshal(b, &input)
	return input, err
}

func appCatalog() ([]AndroidApp, error) {
	out, err := exec.Command(
		"/system/bin/pm", "list", "users",
	).Output()
	if err != nil {
		return nil, err
	}

	userPattern := regexp.MustCompile(`UserInfo\{([0-9]+):`)
	appPattern := regexp.MustCompile(
		`^package:([A-Za-z0-9_.]+)\s+uid:([0-9]+)$`,
	)

	apps := []AndroidApp{}

	for _, match := range userPattern.FindAllStringSubmatch(string(out), -1) {
		user, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, err
		}

		if user != 0 {
			continue
		}

		raw, err := exec.Command(
			"/system/bin/cmd", "package", "list",
			"packages", "-U", "-3",
			"--user", strconv.Itoa(user),
		).Output()
		if err != nil {
			return nil, fmt.Errorf("Ошибка каталога пользователя %d: %w", user, err)
		}

		for _, line := range strings.Split(string(raw), "\n") {
			m := appPattern.FindStringSubmatch(strings.TrimSpace(line))
			if len(m) != 3 {
				continue
			}

			uid, err := strconv.Atoi(m[2])
			if err != nil || uid < 10000 || uid > 19999 || m[1] == "org.zapret.platform" {
				continue
			}

			apps = append(apps, AndroidApp{
				Package: m[1],
				UID:     uid,
				User:    user,
			})
		}
	}

	sort.Slice(apps, func(i, j int) bool {
		if apps[i].User != apps[j].User {
			return apps[i].User < apps[j].User
		}
		return apps[i].Package < apps[j].Package
	})

	return apps, nil
}

func rpc(method string, args []string) (any, error) {
	switch method {
	case "cfg", "set", "secdel", "hide", "route", "select", "probe", "home_forget", "servers", "latency", "stats", "conns", "secstate", "latmode", "nodepol", "update_subs", "dns_test":
		return forkRPC(method, args)
	case "status":
		pid := owned()
		_, journalErr := os.Stat(routeJournalPath())

		return map[string]any{
			"running":             pid != 0,
			"pid":                 pid,
			"route_journal":       journalErr == nil,
			"ipv6_supported":      true,
			"tethering_supported": false,
		}, nil

	case "apps":
		apps, err := appCatalog()
		return map[string]any{"apps": apps}, err

	case "routing_get":
		p, err := loadPolicy()
		if os.IsNotExist(err) {
			return RoutePolicy{UIDs: []int{}}, nil
		}
		return p, err

	case "routing_set":
		if owned() != 0 {
			return nil, fmt.Errorf("Остановите Forkozz перед изменением приложений")
		}
		if len(args) != 1 {
			return nil, fmt.Errorf("Invalid routing arguments")
		}

		var p RoutePolicy
		if err := json.Unmarshal([]byte(args[0]), &p); err != nil {
			return nil, err
		}
		if err := validatePolicy(p); err != nil {
			return nil, err
		}

		if err := verifyApps(p); err != nil {
			return nil, err
		}
		sort.Ints(p.UIDs)
		if err := writePrivateJSON(filepath.Join(data, "routing.json"), p); err != nil {
			return nil, err
		}
		return p, nil

	case "profiles":
		profiles, err := listProfiles()
		return map[string]any{"profiles": profiles}, err
	case "profile_import":
		return importProfile(args)
	case "sections_get":
		return getSections()
	case "sections_set":
		return setSections(args)
	case "prepare":
		if err := prepare(); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "diagnostics":
		rules, err := ip("-4", "rule", "show")
		if err != nil {
			return nil, err
		}

		var selected []string
		for _, line := range strings.Split(rules, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), routePref+":") {
				selected = append(selected, line)
			}
		}

		routes, _ := ip("-4", "route", "show", "table", routeTable)

		return map[string]any{
			"pid":    owned(),
			"rules":  selected,
			"routes": routes,
			"stack":  "gvisor",
		}, nil

	default:
		return nil, fmt.Errorf("Метод пока не реализован: %s", method)
	}
}

func verifyApps(policy RoutePolicy) error {
	if len(policy.UIDs) == 1 && policy.UIDs[0] == 2000 {
		return nil
	}
	apps, err := appCatalog()
	if err != nil {
		return err
	}
	available := map[int]bool{}
	for _, app := range apps {
		available[app.UID] = true
	}
	for _, uid := range policy.UIDs {
		if !available[uid] {
			return fmt.Errorf("UID %d отсутствует в основном профиле. Обновите выбор приложений", uid)
		}
	}
	return nil
}
