package main

import (
	"io"
	"maps"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var domain = regexp.MustCompile(`^[\pL0-9_][\pL0-9_.-]{0,252}$`)

func normalize(id, body string) string {
	require(len(body) <= 12<<20, "Список больше 12 МиБ")
	var lines []string
	seen := map[string]bool{}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			lines = append(lines, line)
			continue
		}
		line = strings.TrimSuffix(strings.ToLower(line), ".")
		if id == "ips" || id == "discord" {
			_, a := netip.ParseAddr(line)
			_, b := netip.ParsePrefix(line)
			require(a == nil || b == nil, "Проверьте IP или подсеть: %.100s", line)
		} else {
			require(domain.MatchString(strings.TrimPrefix(line, "^")) && !strings.Contains(line, ".."), "Проверьте домен: %.100s", line)
		}
		if !seen[line] {
			lines = append(lines, line)
			seen[line] = true
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}
func listInfo(c Config, id string) Object {
	body := c.list(id)
	big := len(body) > 262144
	count := 0
	for line := range strings.SplitSeq(body, "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			count++
		}
	}
	info := Object{"id": id, "exists": true, "used": id != "user" || strings.Contains(c.strategy(), userList), "count": count, "size": len(body), "bytes": len(body), "big": big, "nochange": protected(body), "auto": c["interval"]}
	if big {
		body = ""
	}
	return Object{"info": info, "content": body, "big": big}
}
func getList(url string, minLines int) string {
	client := http.Client{Timeout: 16 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Get(url)
	check(e)
	defer res.Body.Close()
	require(res.StatusCode == 200, "Список недоступен: %s", res.Status)
	b, e := io.ReadAll(io.LimitReader(res.Body, 12<<20+1))
	check(e)
	text := normalize("user", string(b))
	require(strings.Count(text, "\n") >= minLines, "Неполный список, сохранён предыдущий")
	return text
}
func updateRKN(c Config) {
	url := "https://raw.githubusercontent.com/IndeecFOX/zapret4rocket/refs/heads/master/extra_strats/TCP/RKN/List.txt"
	if c["rkn_src"] == "tachyon" {
		url = "https://raw.githubusercontent.com/Dushnilin/tachyon-lists/main/release/domains/ru_blocked.lst"
	}
	body := getList(url, 50000)
	if c["rkn_src"] == "tachyon" {
		omit := strings.Fields(c["google"] + "\nyoutube.com youtu.be googlevideo.com ytimg.com ggpht.com youtube-nocookie.com youtubei.googleapis.com yt.be")
		var out strings.Builder
	loop:
		for line := range strings.SplitSeq(body, "\n") {
			for _, host := range omit {
				if line == host || strings.HasSuffix(line, "."+host) {
					continue loop
				}
			}
			out.WriteString(line + "\n")
		}
		body = out.String()
	}
	save("rkn-"+c["rkn_src"], body)
}
func (s *Store) editLists(method, a, b string) Object {
	c := maps.Clone(s.selected())
	id, op, _ := strings.Cut(a, ":")
	details := Object{}
	if method == "restore" {
		switch {
		case strings.HasPrefix(a, "auto="):
			v := strings.TrimPrefix(a, "auto=")
			require(slices.Contains([]string{"off", "h2", "h4", "h6", "h12"}, v), "Проверьте интервал")
			c["interval"] = v
			c["updated"] = strconv.FormatInt(time.Now().Unix(), 10)
			id = "exclude"
		case strings.HasPrefix(id, "nochange="):
			id = strings.TrimPrefix(id, "nochange=")
			body := c.strategy()
			if id != "strategy" {
				body = c.list(id)
			}
			body = regexp.MustCompile(`(?im)^\s*#\s*nochange[^\n]*\n?`).ReplaceAllString(body, "")
			if op == "on" {
				body = "#nochange\n" + body
			}
			if id == "strategy" {
				c.edit(body)
				s.commit(c)
				return Object{"nochange": protected(body)}
			}
			c[id] = body
		default:
			require(id == "exclude" && !protected(c["exclude"]), "Список защищён от обновления")
			c[id] = getList("https://raw.githubusercontent.com/StressOzz/Zapret-Manager/main/zapret-hosts-user-exclude.txt", 500)
			c["updated"] = strconv.FormatInt(time.Now().Unix(), 10)
		}
	} else {
		body := c.list(id)
		switch op {
		case "":
			c[id] = normalize(id, b)
		case "clear":
			c[id] = ""
		case "find", "add", "del":
			ask := strings.Fields(normalize(id, strings.Join(strings.Fields(b), "\n")))
			require(len(ask) <= 5000, "Не больше 5000 записей")
			all := map[string]bool{}
			for l := range strings.SplitSeq(body, "\n") {
				all[l] = true
			}
			var hits []Object
			added, removed := 0, 0
			for _, q := range ask {
				via := q
				for !all[via] && via != "" {
					_, via, _ = strings.Cut(via, ".")
				}
				hits = append(hits, Object{"q": q, "via": via})
				if op == "add" && !all[q] {
					body += "\n" + q
					all[q] = true
					added++
				}
				if op == "del" && all[q] {
					delete(all, q)
					removed++
				}
			}
			if op == "find" {
				return Object{"found": hits, "info": listInfo(c, id)["info"]}
			}
			if op == "del" {
				var kept []string
				for l := range strings.SplitSeq(body, "\n") {
					if all[l] {
						kept = append(kept, l)
					}
				}
				body = strings.Join(kept, "\n")
			}
			c[id] = normalize(id, body)
			details = Object{"asked": len(ask), "added": added, "removed": removed, "dup": len(ask) - added}
		default:
			panic("Неизвестная операция со списком")
		}
	}
	s.commit(c)
	maps.Copy(details, listInfo(c, id))
	return details
}
