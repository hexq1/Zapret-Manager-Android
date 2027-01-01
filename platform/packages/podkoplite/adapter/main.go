// Package main binds the original StressOzz PodKapot UCI handlers to podkop-exp.
// No router services, firewall or interfaces are started by this build.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/podkop-net/podkop-experimental/src/backend/engine"
	"github.com/podkop-net/podkop-experimental/src/backend/model"
	"github.com/podkop-net/podkop-experimental/src/backend/plan"
	"github.com/podkop-net/podkop-experimental/src/backend/render"
	"github.com/podkop-net/podkop-experimental/src/backend/subscription"
	"github.com/podkop-net/podkop-experimental/src/backend/uci"
)

type object = map[string]any
type state struct {
	Apps      []appID `json:"Apps,omitempty"`
	UCI, Feed []byte
	Pin       string
	Updated   time.Time
}
type session struct {
	dir, home, root string
	saved           state
}

func openSession(home string) (*session, error) {
	if !filepath.IsAbs(home) || home == "/" {
		return nil, errors.New("data directory required")
	}
	root, e := os.Getwd()
	if e != nil {
		return nil, e
	}
	if e = os.MkdirAll(home, 0700); e != nil {
		return nil, e
	}
	s := &session{home: home, root: root}
	b, e := os.ReadFile(filepath.Join(home, "state.json"))
	if e == nil {
		if e = json.Unmarshal(b, &s.saved); e != nil {
			return nil, e
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if s.dir, e = os.MkdirTemp(home, ".txn-"); e != nil {
		return nil, e
	}
	for _, name := range []string{"delta", "override"} {
		if e = os.Mkdir(filepath.Join(s.dir, name), 0700); e != nil {
			os.RemoveAll(s.dir)
			return nil, e
		}
	}
	if e = os.WriteFile(s.dir+"/podkop", s.saved.UCI, 0600); e != nil {
		os.RemoveAll(s.dir)
		return nil, e
	}
	return s, nil
}

func (s *session) handler(method string, payload []byte) (json.RawMessage, error) {
	sh := "/bin/sh"
	if runtime.GOOS == "android" {
		sh = "/system/bin/sh"
	}
	cmd := exec.Command(sh, s.root+"/resources/core.sh", method)
	cmd.Dir = s.dir
	cmd.Env = []string{"PATH=/system/bin:/usr/bin:/bin", "ZM_STAGE=" + s.dir, "ZM_UCI=" + s.root + "/bin/uci", "TMPDIR=" + s.dir}
	cmd.Stdin = bytes.NewReader(payload)
	b, e := cmd.Output()
	var resp struct{ Error string }
	if e != nil || json.Unmarshal(b, &resp) != nil || resp.Error != "" {
		return nil, errors.New("Некорректные данные PodKapot")
	}
	return b, nil
}

func (s *session) commit() error {
	b, e := json.Marshal(s.saved)
	if e != nil {
		return e
	}
	if e = os.WriteFile(s.dir+"/next", b, 0600); e != nil {
		return e
	}
	return os.Rename(s.dir+"/next", s.home+"/state.json")
}

func parseFeed(ctx context.Context, b []byte) ([]subscription.Server, error) {
	list, e := subscription.ParseList(ctx, b, subscription.Codec{Decode: engine.DecodeLink, Normalize: engine.NormalizeOutbound})
	if e != nil || len(list.Servers) == 0 || len(list.Servers) > 1500 {
		return nil, errors.New("Не удалось прочитать список серверов")
	}
	return list.Servers, nil
}

func download(ctx context.Context, address, preset string) ([]byte, error) {
	u, e := url.Parse(address)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("Требуется HTTPS")
	}
	custom, problems := subscription.ParseRequest(preset, "", nil, "1.14.11")
	if len(problems) != 0 {
		return nil, errors.New("Неподдерживаемый User-Agent")
	}
	h := make(http.Header)
	if custom.UserAgent != "" {
		h.Set("User-Agent", custom.UserAgent)
	}
	// Podkop DirectRoute sets the OpenWrt firewall mark. This app has no such mark.
	route := subscription.Route{Name: "direct", Direct: true, Dial: (&net.Dialer{}).DialContext}
	answer, _, e := subscription.Download(ctx, address, h, []subscription.Route{route}, subscription.DefaultPlan, nil)
	if e != nil {
		return nil, errors.New("Не удалось загрузить подписку")
	}
	return answer.Body, nil
}

func (s *session) compile(servers []subscription.Server) (*plan.Result, error) {
	return s.compileFor(servers, plan.Facts{})
}

func (s *session) compileFor(servers []subscription.Server, facts plan.Facts) (*plan.Result, error) {
	u, e := uci.Parse(s.saved.UCI)
	if e != nil {
		return nil, e
	}
	c, e := model.Load(u)
	if e != nil {
		return nil, e
	}
	if len(c.Sources) != 1 || c.Sources[0].Name != "src1" {
		return nil, errors.New("Нет источника подписки")
	}
	var nodes []plan.SubscriptionServer
	for _, n := range servers {
		if !n.Usable() {
			continue
		}
		nodes = append(nodes, plan.SubscriptionServer{Name: n.Name, Link: n.Link})
	}
	if len(nodes) == 0 {
		return nil, errors.New("Нет поддерживаемых серверов")
	}
	root := s.dir + "/rules"
	// render.Run does not take a provider list. Use its own build/check path
	// with the parsed subscription passed as plan.Options.Servers.
	result, e := plan.Build(c, facts, plan.Options{
		RuleSetDir: root, CheckList: engine.CheckRuleSet, DecodeLink: engine.DecodeLink,
		TorRestricted: engine.TorRestricted, NoExternalUI: true, CommunityLists: plan.CommunityLists(),
		Servers:  map[string][]plan.SubscriptionServer{"src1": nodes},
		ReadFile: func(string) ([]byte, error) { return nil, os.ErrNotExist },
	})
	if e != nil {
		return nil, e
	}
	for _, path := range result.FileOrder {
		if !strings.HasPrefix(filepath.Clean(path), root+"/") {
			return nil, errors.New("Путь вне каталога транзакции")
		}
		if e = render.WriteFile(path, result.Files[path]); e != nil {
			return nil, e
		}
	}
	if _, e = render.Check(result.Config, result.Links); e != nil {
		return nil, e
	}
	return result, nil
}

func (s *session) save(ctx context.Context, arg string, feed []byte) (any, error) {
	var in struct{ URL, Mode, Pin, Load, Preset, Services, Nodes string }
	if json.Unmarshal([]byte(arg), &in) != nil || !slices.Contains([]string{"fastest", "failover", "manual", "balance"}, in.Mode) {
		return nil, errors.New("Проверьте режим выбора серверов")
	}
	u, e := url.Parse(in.URL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(in.URL, "\r\n\t ") {
		return nil, errors.New("Укажите HTTPS-адрес подписки")
	}
	for _, name := range strings.Fields(in.Services) {
		if !slices.Contains(plan.CommunityLists(), name) {
			return nil, errors.New("Неизвестный сервис")
		}
	}
	previous, e := s.handler("pl_get", nil)
	if e != nil {
		return nil, e
	}
	var old struct{ Sub struct{ URL string } }
	if e = json.Unmarshal(previous, &old); e != nil {
		return nil, e
	}
	result, e := s.handler("pl_save", []byte(arg))
	if e != nil {
		return nil, e
	}
	if s.saved.UCI, e = os.ReadFile(s.dir + "/podkop"); e != nil {
		return nil, e
	}
	if feed == nil && (in.Load == "1" || old.Sub.URL != in.URL || len(s.saved.Feed) == 0) {
		feed, e = download(ctx, in.URL, in.Preset)
		if e != nil {
			return nil, e
		}
	}
	if feed != nil {
		s.saved.Feed = feed
		s.saved.Updated = time.Now().UTC()
	}
	servers, e := parseFeed(ctx, s.saved.Feed)
	if e != nil {
		return nil, e
	}
	if in.Mode == "manual" {
		if in.Pin == "" && old.Sub.URL == in.URL {
			in.Pin = s.saved.Pin
		}
		if in.Pin != "" && !slices.ContainsFunc(servers, func(n subscription.Server) bool { return n.Name == in.Pin && n.Usable() }) {
			return nil, errors.New("Выбранный сервер недоступен в подписке")
		}
	} else {
		in.Pin = ""
	}
	s.saved.Pin = in.Pin
	if _, e = s.compile(servers); e != nil {
		return nil, fmt.Errorf("Проверка конфигурации PodKapot не прошла: %w", e)
	}
	return result, s.commit()
}

func (s *session) rpc(ctx context.Context, method string, args []string) (any, error) {
	switch method {
	case "pl_apps", "pl_apps_save", "pl_apps_check":
		catalog, e := ownerApps(ctx)
		if e != nil {
			return object{"error": badCatalog.Error()}, nil
		}
		result := s.appRPC(ctx, method, args, catalog)
		if method == "pl_apps_check" && result["ok"] == true {
			if err := previewPolicy(ctx, s.saved.Apps, result["ipv6"] == true, ownerApps); err != nil {
				return object{"error": err.Error()}, nil
			}
		}
		return result, nil
	case "pl_apps_clear":
		return s.appRPC(ctx, method, args, nil), nil
	case "pl_get", "pl_services":
		return s.handler(method, nil)
	case "pl_save":
		if len(args) != 1 {
			break
		}
		return s.save(ctx, args[0], nil)
	case "pl_action":
		if len(args) != 1 {
			break
		}
		var a struct{ Action string }
		if json.Unmarshal([]byte(args[0]), &a) != nil || a.Action != "sub_update" {
			break
		}
		u, e := uci.Parse(s.saved.UCI)
		if e != nil {
			return nil, e
		}
		c, e := model.Load(u)
		if e != nil || len(c.Sources) != 1 {
			return nil, errors.New("Сначала запишите подписку")
		}
		source := c.Sources[0]
		b, e := download(ctx, source.URL, source.UserAgentPreset)
		if e != nil {
			return nil, e
		}
		servers, e := parseFeed(ctx, b)
		if e != nil {
			return nil, e
		}
		if _, e = s.compile(servers); e != nil {
			return nil, e
		}
		if s.saved.Pin != "" && !slices.ContainsFunc(servers, func(n subscription.Server) bool { return n.Name == s.saved.Pin && n.Usable() }) {
			return nil, errors.New("Закреплённый сервер отсутствует")
		}
		s.saved.Feed = b
		s.saved.Updated = time.Now().UTC()
		return object{"ok": true}, s.commit()
	case "pl_ping":
		if len(args) != 1 {
			break
		}
		return s.ping(ctx, args[0])
	case "pl_srv":
		if len(s.saved.Feed) == 0 {
			return object{}, nil
		}
		servers, e := parseFeed(ctx, s.saved.Feed)
		if e != nil {
			return nil, e
		}
		var rows []object
		usable := 0
		for i, n := range servers {
			row := object{"name": n.Name, "tag": nodeTag(i)}
			if n.Usable() {
				if node, e := decode(n); e == nil {
					row["protocol"] = node["type"]
				}
			}
			if n.Usable() {
				usable++
			} else {
				row["reason"] = "Формат сервера не поддерживается"
			}
			rows = append(rows, row)
		}
		u, e := uci.Parse(s.saved.UCI)
		if e != nil {
			return nil, e
		}
		c, e := model.Load(u)
		if e != nil || len(c.Sources) != 1 {
			return nil, errors.New("Нет источника")
		}
		proxies := object{}
		if result, err := s.compile(servers); err == nil {
			rule := result.Tags.Rules["main"]
			if rule.Test != "" && rule.Selector != "" {
				proxies["podkop_tags"] = object{"rules": object{"main": object{"selector": rule.Selector}}}
			}
		}
		return object{"proxies": proxies, "src": "src1", "sec": "main", "pin": s.saved.Pin, "interval": c.Sources[0].UpdateInterval,
			"subraw": object{"servers": rows}, "subs": []object{{"servers": len(rows), "usable": usable, "updated": s.saved.Updated}}}, nil
	}
	return nil, errors.New("Неизвестная операция")
}

func run() (any, error) {
	if len(os.Args) != 3 || os.Args[1] != "rpc" {
		return nil, errors.New("RPC required")
	}
	var input struct{ Args []string }
	if e := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&input); e != nil {
		return nil, e
	}
	s, e := openSession(os.Getenv("ZM_DATA"))
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(s.dir)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return s.rpc(ctx, os.Args[2], input.Args)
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
			fmt.Fprintln(os.Stderr, "Эта сборка поддерживает только подготовку конфигурации PodKapot")
			os.Exit(1)
		}
	}
	r, e := run()
	if e != nil {
		r = object{"error": publicError(e)}
	}
	json.NewEncoder(os.Stdout).Encode(r)
}
