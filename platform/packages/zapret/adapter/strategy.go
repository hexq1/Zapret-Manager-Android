package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Config map[string]string
type Object map[string]any

var catalog Config
var lists = map[string]string{"exclude": "zapret-hosts-user-exclude.txt", "google": "zapret-hosts-google.txt", "user": "zapret-hosts-user.txt", "ips": "ip-exclude.txt", "discord": "discord.txt"}
var fakeName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*\.bin$`)

const fakeRoot = "/opt/zapret/files/fake/"
const listRoot = "/opt/zapret/ipset/"
const mainExclude = "--hostlist-exclude=" + listRoot + "zapret-hosts-user-exclude.txt"
const googleList = "--hostlist=" + listRoot + "zapret-hosts-google.txt"
const userList = "--hostlist=" + listRoot + "zapret-hosts-user.txt"
const ipExclude = "--ipset-exclude=" + listRoot + "ip-exclude.txt"

func defaults() Config {
	c := Config{"main": "v1", "gfake": "stun.bin", "dfake": "stun.bin", "mode": "sync", "script": "off", "rkn_src": "z4r"}
	for id := range lists {
		c[id] = read("resources/lists/" + id)
	}
	return c
}
func choices(prefix string) []string {
	var ids []string
	for k := range catalog {
		if strings.HasPrefix(k, prefix) {
			ids = append(ids, k)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		if len(a) != len(b) && prefix != "general" {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return ids
}
func (c Config) on(key string) bool { return c[key] == "on" }
func (c Config) label() string {
	if c["manual"] != "" {
		return "Своя стратегия"
	}
	var names []string
	for _, k := range []string{"main", "youtube", "gv", "discord_id", "game"} {
		if v := c[k]; v != "" {
			names = append(names, v)
		}
	}
	if len(names) == 0 {
		return "—"
	}
	return strings.Join(names, " ")
}
func (c Config) list(id string) string {
	_, ok := lists[id]
	require(ok, "Неизвестный список")
	return c[id]
}
func (c Config) strategy() string {
	if c["manual"] != "" {
		return c["manual"]
	}
	var blocks []string
	if c["custom_block"] != "" {
		blocks = append(blocks, c["custom_block"])
	}
	add := func(id, body string) {
		if body != "" {
			blocks = append(blocks, "#"+id+"\n"+body)
		}
	}
	if c.on("masque") {
		add("MASQUE", catalog["MASQUE"])
		if c.on("masqueonly") {
			return strings.Join(blocks, "\n--new\n")
		}
	}
	if c.on("doh") {
		add("DoH", catalog["DoH"])
	}
	if v := c["gv"]; v != "" {
		add(v, catalog[v])
	}
	if c.on("quic") {
		add("udp443", "--filter-udp=443\n"+googleList+"\n--dpi-desync=fake\n--dpi-desync-repeats=11\n--dpi-desync-fake-quic="+fakeRoot+"quic_initial_www_google_com.bin")
	}
	if v := c["youtube"]; v != "" {
		body := catalog[v]
		if c.on("ipid") && !strings.Contains(body, "--ip-id=") {
			body = strings.ReplaceAll(body, googleList, googleList+"\n--ip-id=zero")
		}
		add(v, body)
	}
	if v := c["discord_id"]; v != "" {
		f := fakeRoot + c["dfake"]
		add(v, catalog[v]+"\n--new\n--filter-udp=19294-19344,50000-50100\n--filter-l7=discord,stun\n--dpi-desync=fake\n--dpi-desync-fake-discord="+f+"\n--dpi-desync-fake-stun="+f+"\n--dpi-desync-repeats=6")
	}
	switch c["script"] {
	case "stun4all", "quic4all":
		proto := strings.TrimSuffix(c["script"], "4all")
		add(c["script"], "--filter-udp=1-65535\n--filter-l7="+proto+"\n--dpi-desync=fake")
	case "discord", "discord-media":
		sel := "--hostlist-domains=discord.media"
		if c["script"] == "discord" {
			sel = "--ipset=" + listRoot + "discord.txt"
		}
		add(c["script"], "--filter-udp=19294-19344,50000-50100\n"+sel+"\n--dpi-desync=fake\n--dpi-desync-repeats=6")
	}
	if v := fallback(c["main"], c["remaining"]); v != "" {
		var parts []string
		for _, part := range strings.Split(catalog[v], "\n--new\n") {
			// StressOzz groups Flowseal profiles by host lists and port signatures.
			if c["main"] == "" && strings.Contains(part, mainExclude) && !strings.Contains(part, googleList) {
				continue
			}
			if (c["youtube"] != "" || c.on("youtube_off")) && strings.Contains(part, googleList) ||
				(c["discord_id"] != "" || c.on("discord_id_off")) && (strings.Contains(part, "discord.media") || strings.Contains(part, "--filter-l7=discord") || strings.Contains(part, "19294-19344")) ||
				(c["game"] != "" || c.on("game_off")) && (strings.Contains(part, "--filter-udp=88,") || strings.Contains(part, "--filter-tcp=2099,")) ||
				c.on("quic") && strings.HasPrefix(part, "--filter-udp=443\n") {
				continue
			}
			if strings.Contains(part, mainExclude) {
				if c.on("userlist") || c.on("rkn") {
					part += "\n" + userList
				}
				if c.on("rkn") {
					part += "\n--hostlist=" + listRoot + "rkn.txt"
				}
				if c.on("hdrezka") {
					part += "\n--hostlist-exclude-domains=rezka.ag,hdrezka.ag,hdrezka.ac,hdrezka.la,hdrezka.me,hdrezka.org,flypink.org"
				}
			}
			parts = append(parts, part)
		}
		add(v, strings.Join(parts, "\n--new\n"))
	}
	if v := c["game"]; v != "" {
		body := strings.Replace(catalog[v], "unknown-udp="+fakeRoot+"stun.bin", "unknown-udp="+fakeRoot+c["gfake"], 1)
		if c.on("xtreme") {
			body = regexp.MustCompile(`(--filter-(tcp|udp)=)[^\n]+`).ReplaceAllString(body, "${1}80,88,444-65535")
		}
		add(v, body)
	}
	if c.on("wssize") {
		add("wssize", "--filter-tcp=443\n--wssize=1:6")
	}
	if len(blocks) == 0 {
		return ""
	}
	body := strings.Join(blocks, "\n--new\n")
	if strings.TrimSpace(c["ips"]) != "" {
		body += "\n" + ipExclude
		body = strings.ReplaceAll(body, "\n--new\n", "\n"+ipExclude+"\n--new\n")
	}
	return body
}

func ports(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p == "" && raw == "" {
			continue
		}
		l, r, has := strings.Cut(p, "-")
		if !has {
			r = l
		}
		a, e := strconv.ParseUint(l, 10, 16)
		b, f := strconv.ParseUint(r, 10, 16)
		require(e == nil && f == nil && a > 0 && b >= a, "Недопустимый порт %q", p)
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	require(len(out) <= 96, "Не больше 96 портов и диапазонов")
	return out
}

var simple = regexp.MustCompile(`^[a-zA-Z0-9_,.:+!@%=-]+$`)
var hexPattern = regexp.MustCompile(`^0x([a-fA-F0-9]{2})+$`)
var simpleKeys = strings.Fields("filter-tcp filter-udp filter-l3 filter-l7 hostlist-domains hostlist-exclude-domains ipset-ip ip-id dpi-desync dpi-desync-any-protocol dpi-desync-autottl dpi-desync-badack-increment dpi-desync-badseq-increment dpi-desync-cutoff dpi-desync-fake-tls-mod dpi-desync-fooling dpi-desync-hostfakesplit-midhost dpi-desync-hostfakesplit-mod dpi-desync-repeats dpi-desync-split-pos dpi-desync-split-seqovl dup dup-cutoff dup-fooling wssize wssize-cutoff")
var fileKeys = strings.Fields("dpi-desync-fake-discord dpi-desync-fake-http dpi-desync-fake-quic dpi-desync-fake-stun dpi-desync-fake-tls dpi-desync-fake-unknown dpi-desync-fake-unknown-udp dpi-desync-fakedsplit-pattern dpi-desync-split-seqovl-pattern")

func (c Config) compile() ([]string, Object) {
	var args []string
	filters := map[string][]string{}
	base, _ := os.Getwd()
	paths := map[string]string{}
	for _, name := range lists {
		paths[listRoot+name] = data + "/run/" + name
	}
	paths[listRoot+"rkn.txt"] = data + "/rkn-" + c["rkn_src"]
	for line := range strings.SplitSeq(c.strategy(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line == "--new" {
			args = append(args, line)
			continue
		}
		flag, v, _ := strings.Cut(line, "=")
		key := strings.TrimPrefix(flag, "--")
		require(key != flag && v != "" && len(v) <= 4096, "Ожидался параметр --имя=значение: %s", line)
		switch {
		case slices.Contains(simpleKeys, key):
			require(simple.MatchString(v), "Недопустимое значение %s", flag)
			if key == "filter-tcp" || key == "filter-udp" {
				proto := key[7:]
				filters[proto] = append(filters[proto], ports(v)...)
			}
		case slices.Contains(fileKeys, key):
			if !hexPattern.MatchString(v) && !(v == "!" && key == "dpi-desync-fake-tls") {
				name := strings.TrimPrefix(v, fakeRoot)
				require(v != name && fakeName.MatchString(name), "Недопустимый ресурс %s", v)
				v = filepath.Join(base, "resources/fake", name)
				fiStat, err := os.Stat(v)
				require(err == nil && fiStat.Size() > 0, "Нет ресурса %s. Выберите другую стратегию или установите подписанное обновление ZIP с этим файлом.", name)
			}
		case key == "hostlist" || key == "hostlist-exclude" || key == "ipset" || key == "ipset-exclude":
			require(paths[v] != "", "Список не входит в пакет: %s", v)
			v = paths[v]
		default:
			panic("Недопустимый параметр nfqws: " + flag)
		}
		args = append(args, flag+"="+v)
	}
	info := Object{"installed": true, "opt": len(args) > 0, "sync": c["mode"] != "manual", "testing": busy()}
	for _, p := range []string{"tcp", "udp"} {
		from := strings.Join(ports(strings.Join(filters[p], ",")), ",")
		info["s_"+p] = from
		own := strings.Join(ports(c[p]), ",")
		effective := own
		if c["mode"] != "manual" {
			info["own_"+p] = own
			effective = strings.Join(ports(strings.Trim(from+","+own, ",")), ",")
		}
		info[p] = effective
	}
	return args, info
}
func (c Config) prepare() {
	args, p := c.compile()
	require(len(args) > 0 && (p["tcp"] != "" || p["udp"] != ""), "Выберите стратегию и порты для запуска")
	for k, name := range lists {
		save("run/"+name, c[k])
	}
	if c.on("rkn") {
		require(len(read(data+"/rkn-"+c["rkn_src"])) > 0, "Обновите список РКН")
	}
	for _, proto := range []string{"tcp", "udp"} {
		save("run/"+proto, strings.ReplaceAll(p[proto].(string), "-", ":"))
	}
	if c.on("vpnskip") {
		save("run/vpnskip", "on")
	} else {
		os.Remove(data + "/run/vpnskip")
	}
	save("run/strategies/traffic-policy", fmt.Sprintf("%s\n%s\n%s", fallback(c["uids_mode"], "all"), fallback(c["block"], "0"), c["uids"]))
	save("run/zapret.args", strings.Join(args, "\n")+"\n")
}
func (c Config) selectID(key, v string) Config {
	next := maps.Clone(c)
	require(!protected(c["manual"]), "Сначала отключите «Не изменять» в редакторе стратегии")
	if v == "off" {
		v = ""
	}
	prefixes := map[string][]string{"main": {"v", "general"}, "youtube": {"Yv"}, "gv": {"gVideo"}, "game": {"Gv"}, "discord_id": {"Dv"}}
	valid := false
	for _, prefix := range prefixes[key] {
		valid = valid || v == "" || strings.HasPrefix(v, prefix) && catalog[v] != ""
	}
	require(valid, "Нет такой стратегии: %s", v)
	if key == "main" {
		next["remaining"] = ""
		if v == "" && strings.HasPrefix(c["main"], "general") {
			next["remaining"] = c["main"]
		}
	} else {
		next[key+"_off"] = "off"
		if v == "" {
			next[key+"_off"] = "on"
		}
	}
	next[key] = v
	next["manual"] = ""
	if key == "game" && v == "" {
		next["xtreme"] = ""
	}
	require(next.strategy() != "", "Нельзя выключить последний блок стратегии. Чтобы отключить обход, остановите Zapret.")
	return next
}

// Preserve the explicitly delimited part of an edited strategy when a
// catalog selection replaces the rest of the manual NFQWS_OPT block.
func (c Config) edit(body string) {
	c["custom_block"] = ""
	if strings.Contains(body, "#CustomStart") || strings.Contains(body, "#CustomEnd") {
		_, after, has := strings.Cut(body, "#CustomStart")
		part, _, end := strings.Cut(after, "#CustomEnd")
		require(has && end && strings.Count(body, "#CustomStart") == 1 && strings.Count(body, "#CustomEnd") == 1, "Укажите одну пару #CustomStart и #CustomEnd")
		part = strings.TrimSpace(part)
		part = strings.TrimSpace(strings.TrimSuffix(part, "--new"))
		require(strings.Contains(part, "--filter-"), "В пользовательском блоке нет фильтра")
		c["custom_block"] = "#CustomStart\n" + part + "\n#CustomEnd"
	}
	c["manual"] = body
}
