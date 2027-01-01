package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const profilePrefix = "# zm-catalog-profile: "

type resolverProfile struct {
	Servers  []string `json:"servers"`
	Relays   []string `json:"relays"`
	Protocol string   `json:"protocol"`
	Strategy string   `json:"strategy"`
	IPv6     bool     `json:"ipv6"`
	NoLog    bool     `json:"nolog"`
	NoFilter bool     `json:"nofilter"`
	DNSSEC   bool     `json:"dnssec"`
}

func quotedList(values []string) string {
	out := make([]string, len(values))
	for i, s := range values {
		out[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(out, ",") + "]"
}
func decodeProfile(raw []byte) (resolverProfile, error) {
	var p resolverProfile
	if len(raw) > 65536 {
		return p, os.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&p); e != nil {
		return p, e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return p, os.ErrInvalid
	}
	return p, nil
}
func profileMetadata(raw []byte) (resolverProfile, bool) {
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, profilePrefix) {
			p, e := decodeProfile([]byte(strings.TrimPrefix(line, profilePrefix)))
			return p, e == nil
		}
	}
	return resolverProfile{}, false
}
func profileTOML(p resolverProfile, records []resolverRecord, template, resources string) ([]byte, error) {
	records = filteredCatalog(records)
	if len(p.Servers) > 64 || len(p.Relays) > 8 || !filepath.IsAbs(resources) {
		return nil, os.ErrInvalid
	}
	switch p.Protocol {
	case "all", "DNSCrypt", "DoH", "oDoH target":
	default:
		return nil, errors.New("Выберите протокол")
	}
	switch p.Strategy {
	case "p2", "first", "fastest", "random":
	default:
		return nil, errors.New("Выберите штатный алгоритм dnscrypt-proxy")
	}
	byName := map[string]resolverRecord{}
	for _, r := range records {
		if _, ok := byName[r.Name]; ok {
			return nil, os.ErrInvalid
		}
		byName[r.Name] = r
	}
	seen := map[string]bool{}
	for _, name := range append(slices.Clone(p.Servers), p.Relays...) {
		if name == "" || seen[name] {
			return nil, errors.New("Повторяющийся сервер или ретранслятор")
		}
		seen[name] = true
		if _, ok := byName[name]; !ok {
			return nil, errors.New("Сервер отсутствует в проверенной библиотеке")
		}
	}
	relays := map[string][]string{}
	for _, name := range p.Relays {
		r := byName[name]
		switch r.Proto {
		case "DNSCrypt relay":
			relays["DNSCrypt"] = append(relays["DNSCrypt"], name)
		case "oDoH relay":
			relays["oDoH target"] = append(relays["oDoH target"], name)
		default:
			return nil, errors.New("Выберите ретранслятор соответствующего протокола")
		}
	}
	targets := []resolverRecord{}
	for _, r := range records {
		if len(p.Servers) > 0 && !slices.Contains(p.Servers, r.Name) {
			continue
		}
		if r.Proto != "DNSCrypt" && r.Proto != "DoH" && r.Proto != "oDoH target" {
			if slices.Contains(p.Servers, r.Name) {
				return nil, errors.New("Ретранслятор не может быть сервером DNS")
			}
			continue
		}
		if p.Protocol != "all" && r.Proto != p.Protocol {
			if slices.Contains(p.Servers, r.Name) {
				return nil, errors.New("Выбранный сервер не соответствует протоколу")
			}
			continue
		}
		if r.Proto == "oDoH target" && len(relays[r.Proto]) == 0 {
			if len(p.Servers) > 0 || p.Protocol == "oDoH target" {
				return nil, errors.New("Для ODoH выберите ODoH-ретранслятор")
			}
			continue
		}
		targets = append(targets, r)
	}
	if len(targets) == 0 {
		return nil, errors.New("Нет серверов для выбранного профиля")
	}
	meta, _ := json.Marshal(p)
	names := p.Servers
	if len(names) == 0 {
		// An empty native server_names would include excluded presets again.
		// Recompute the allowed automatic pool from each verified catalogue.
		for _, target := range targets {
			names = append(names, target.Name)
		}
	}
	config := profilePrefix + string(meta) + "\nserver_names = " + quotedList(names) + "\nlb_strategy = " + strconv.Quote(p.Strategy) + "\n" + template
	replacements := map[string]string{"listen_addresses = []": "listen_addresses = ['127.0.0.1:5354', '[::1]:5354']", "ipv6_servers = true": "ipv6_servers = " + strconv.FormatBool(p.IPv6), "dnscrypt_servers = true": "dnscrypt_servers = " + strconv.FormatBool(p.Protocol == "all" || p.Protocol == "DNSCrypt"), "doh_servers = true": "doh_servers = " + strconv.FormatBool(p.Protocol == "all" || p.Protocol == "DoH"), "odoh_servers = true": "odoh_servers = " + strconv.FormatBool(len(relays["oDoH target"]) > 0 && (p.Protocol == "all" || p.Protocol == "oDoH target")), "require_dnssec = false": "require_dnssec = " + strconv.FormatBool(p.DNSSEC), "require_nolog = false": "require_nolog = " + strconv.FormatBool(p.NoLog), "require_nofilter = false": "require_nofilter = " + strconv.FormatBool(p.NoFilter)}
	for old, next := range replacements {
		if strings.Count(config, "\n"+old+"\n") != 1 {
			return nil, os.ErrInvalid
		}
		config = strings.Replace(config, "\n"+old+"\n", "\n"+next+"\n", 1)
	}
	// The signed package's source cache is immutable, independent of engine CWD.
	config = strings.ReplaceAll(config, "cache_file = 'catalog/", "cache_file = '"+resources+"/catalog/")
	if len(p.Relays) > 0 {
		config += "\n[anonymized_dns]\nskip_incompatible = true\nroutes = [\n"
		for _, r := range targets {
			if via := relays[r.Proto]; len(via) > 0 {
				config += "{ server_name = " + strconv.Quote(r.Name) + ", via = " + quotedList(via) + " },\n"
			}
		}
		config += "]\n"
	}
	return []byte(config), nil
}

// A single TOML file carries its own non-secret profile metadata. There is no
// second mutable selection file which could disagree with the running config.
func saveResolverConfig(dir string, raw []byte, validate func(string) error) error {
	if len(raw) == 0 || len(raw) > 2<<20 {
		return os.ErrInvalid
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, name := range []string{"config.toml", "config.toml.previous"} {
		st, e := root.Lstat(name)
		if e == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
			return os.ErrInvalid
		}
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	// Direct adapters may also be invoked outside the manager. Serialize recovery
	// and writes before removing private remnants left by SIGKILL.
	lock, e := root.OpenFile(".profile.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	st, e := lock.Stat()
	if e != nil {
		return e
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || owner.Uid != uint32(os.Geteuid()) || owner.Nlink != 1 {
		return os.ErrInvalid
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return e
	}
	for _, name := range []string{"config.next", "previous.next"} {
		st, e := root.Lstat(name)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		owner, ok := st.Sys().(*syscall.Stat_t)
		if !ok || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || owner.Uid != uint32(os.Geteuid()) || owner.Nlink != 1 {
			return os.ErrInvalid
		}
		if e = root.Remove(name); e != nil {
			return e
		}
	}
	// The current config is replaced only after native validation. A recovered
	// temporary file is discarded, never treated as an approved configuration.
	f, e := root.OpenFile("config.next", os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	defer root.Remove("config.next")
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	if e = validate(filepath.Join(dir, "config.next")); e != nil {
		return e
	}
	old, e := root.Open("config.toml")
	if e == nil {
		defer old.Close()
		b, err := io.ReadAll(io.LimitReader(old, 2<<20+1))
		if err != nil || len(b) > 2<<20 {
			return os.ErrInvalid
		}
		prev, err := root.OpenFile("previous.next", os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return err
		}
		defer root.Remove("previous.next")
		_, err = prev.Write(b)
		if err == nil {
			err = prev.Sync()
		}
		err = errors.Join(err, prev.Close())
		if err != nil {
			return err
		}
		if err = root.Rename("previous.next", "config.toml.previous"); err != nil {
			return err
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	if e = root.Rename("config.next", "config.toml"); e != nil {
		return e
	}
	d, e := root.Open(".")
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func profileRPC(method string, args []string) result {
	if tool != "dnscrypt" {
		return fail("Недоступно для этого пакета")
	}
	dir := filepath.Join(os.Getenv("ZM_DATA"), "config/dnscrypt")
	if method == "profile" {
		if len(args) != 0 {
			return fail("Неверный запрос")
		}
		raw, e := os.ReadFile(filepath.Join(dir, "config.toml"))
		if errors.Is(e, os.ErrNotExist) {
			return result{"configured": false}
		}
		if e != nil {
			return fail("Не удалось прочитать профиль")
		}
		if p, ok := profileMetadata(raw); ok {
			return result{"configured": true, "profile": p}
		}
		return result{"configured": true, "custom": true}
	}
	if run("status", "") != 3 {
		return fail("Для изменения профиля остановите пакет")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	validate := func(path string) error {
		c := exec.CommandContext(ctx, "bin/dnscrypt-proxy", "-config", path, "-check")
		return c.Run()
	}
	var raw []byte
	if method == "profile_rollback" {
		if len(args) != 0 {
			return fail("Неверный запрос")
		}
		var e error
		raw, e = os.ReadFile(filepath.Join(dir, "config.toml.previous"))
		if e != nil {
			return fail("Предыдущий профиль отсутствует")
		}
	} else {
		if len(args) != 1 {
			return fail("Неверный запрос")
		}
		p, e := decodeProfile([]byte(args[0]))
		if e != nil {
			return fail("Неверный профиль")
		}
		records, e := nativeCatalog(ctx)
		if e != nil {
			return fail("Не удалось проверить библиотеки")
		}
		template, e := os.ReadFile("resources/catalog.toml")
		if e != nil {
			return fail("Шаблон каталога недоступен")
		}
		resources, e := filepath.Abs("resources")
		if e != nil {
			return fail("Ресурсы недоступны")
		}
		raw, e = profileTOML(p, records, string(template), resources)
		if e != nil {
			return fail(e.Error())
		}
	}
	if e := saveResolverConfig(dir, raw, validate); e != nil {
		return fail("Профиль не применён: ошибка проверки движка или записи. Текущий конфиг сохранён")
	}
	return profileRPC("profile", nil)
}
