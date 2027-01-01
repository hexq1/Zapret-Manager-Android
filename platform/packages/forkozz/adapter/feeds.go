package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Cache as one private generation. A failed parse or sing-box check leaves the
// last usable generation available, including on an offline boot.
type feeds struct {
	Entries map[string][]byte
	Refresh bool
	Changed bool
	Auto    bool
	Updated map[string]int64
	Fetched bool
}

func (f *feeds) load(address, ua, interval string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("Укажите ссылку HTTPS")
	}
	key := feedKey(address, ua)
	due := f.Auto && expired(f.Updated[key], interval, time.Now())
	if !f.Refresh && !due && len(f.Entries[key]) != 0 {
		return f.Entries[key], nil
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 4 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil, errors.New("Неверная ссылка")
	}
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errors.New("Не удалось загрузить список по HTTPS")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Сервер списка вернул HTTP %d", res.StatusCode)
	}
	const limit = 4 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(body) == 0 || len(body) > limit {
		return nil, errors.New("Список пуст или превышает 4 МиБ")
	}
	f.Changed = f.Changed || !bytes.Equal(f.Entries[key], body)
	f.Fetched = true
	f.Updated[key] = time.Now().Unix()
	f.Entries[key] = body
	return body, nil
}

func feedLinks(body []byte) ([]string, error) {
	text := strings.TrimSpace(string(body))
	if !strings.Contains(text, "://") {
		raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.NewReplacer("-", "+", "_", "/").Replace(text), "="))
		if err != nil {
			return nil, errors.New("Нужна подписка со ссылками или Base64")
		}
		text = string(raw)
	}
	var links []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.Contains(line, "://") || strings.ContainsAny(line, "\r\x00") {
			return nil, errors.New("Некорректный формат подписки")
		}
		links = append(links, line)
	}
	if len(links) == 0 {
		return nil, errors.New("Нет серверов в подписке")
	}
	return links, nil
}

func (f *feeds) subscriptionLinks(dir string, s section) ([]string, []object, error) {
	var result []string
	var groups []object
	for i, addr := range s.Subs {
		body, err := f.load(addr, s.X.UserAgent, s.SubInterval)
		if err != nil {
			return nil, nil, err
		}
		links, err := feedLinks(body)
		if err != nil {
			return nil, nil, err
		}
		input, _ := json.Marshal(links)
		filtered, err := upstream(dir, input, "filter", s.Sec)
		if err != nil {
			return nil, nil, err
		}
		if err = json.Unmarshal(filtered, &links); err != nil {
			return nil, nil, err
		}
		var tags []string
		for _, link := range links {
			result = append(result, link)
			tags = append(tags, fmt.Sprintf("%s-%d-out", s.Sec, len(result)))
		}
		groups = append(groups, object{"name": fmt.Sprintf("Подписка %d", i+1), "tags": tags})
	}
	return result, groups, nil
}

func (f *feeds) plainList(address, interval string) (matchList, error) {
	var list matchList
	b, err := f.load(address, "", interval)
	if err != nil {
		return list, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		v := strings.TrimSpace(line)
		if v == "" || strings.HasPrefix(v, "#") {
			continue
		}
		if _, e := netip.ParsePrefix(v); e == nil {
			list.Subnets = append(list.Subnets, v)
		} else if ip, e := netip.ParseAddr(v); e == nil {
			list.Subnets = append(list.Subnets, netip.PrefixFrom(ip, ip.BitLen()).String())
		} else if strings.ContainsAny(v, " /\t:*@#") || !strings.Contains(v, ".") {
			return list, errors.New("Неизвестный формат списка доменов")
		} else {
			list.Domains = append(list.Domains, v)
		}
	}
	if len(list.Domains)+len(list.Subnets) == 0 {
		return list, errors.New("Нет адресов в списке")
	}
	return list, nil
}
func cachedFeeds(refresh bool) *feeds {
	f := &feeds{Refresh: refresh}
	b, _ := os.ReadFile(data + "/subscriptions/cache.json")
	if json.Unmarshal(b, &f.Entries) != nil || f.Entries == nil {
		f.Entries = map[string][]byte{}
	}
	_ = json.Unmarshal(bRead("updated.json"), &f.Updated)
	if f.Updated == nil {
		f.Updated = map[string]int64{}
	}
	return f
}

func feedKey(address, ua string) string {
	if ua != "" {
		address += "\x00" + ua
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(address)))
}

func expired(updated int64, interval string, now time.Time) bool {
	if strings.HasSuffix(interval, "d") {
		interval = map[string]string{"1d": "24h", "3d": "72h"}[interval]
	}
	d, err := time.ParseDuration(interval)
	if err != nil || d < 30*time.Minute {
		d = 3 * time.Hour
	}
	elapsed := now.Sub(time.Unix(updated, 0))
	return elapsed < 0 || elapsed >= d
}

func bRead(name string) []byte {
	b, _ := os.ReadFile(filepath.Join(data, "subscriptions", name))
	return b
}

func (f *feeds) commit() error {
	if !f.Fetched {
		return nil
	}
	if f.Changed {
		if err := writePrivateJSON(data+"/subscriptions/cache.json", f.Entries); err != nil {
			return err
		}
	}
	return writePrivateJSON(data+"/subscriptions/updated.json", f.Updated)
}

func refreshDue(main section) error {
	f := cachedFeeds(false)
	f.Auto = true
	now := time.Now()
	due := false
	for _, entry := range main.Sections {
		if !entry.Enabled {
			continue
		}
		s := main
		if entry.Name != main.Sec {
			var err error
			if s, err = readSection(data, entry.Name); err != nil {
				return err
			}
		}
		for _, u := range s.Subs {
			if s.Mode == "sub" && expired(f.Updated[feedKey(u, s.X.UserAgent)], s.SubInterval, now) {
				due = true
			}
		}
		for _, u := range s.Lists {
			if s.Own && expired(f.Updated[feedKey(u, "")], main.Interval, now) {
				due = true
			}
		}
	}
	if !due {
		return nil
	}
	oldConfig, err := os.ReadFile(data + "/config.json")
	if err != nil {
		return err
	}
	cache, updated := bRead("cache.json"), bRead("updated.json")
	candidate, err := compileWithFeeds(data, f)
	if err != nil || !f.Changed {
		return err
	}
	// Only restart after a full configuration check. Keep the prior files for
	// rollback if the service cannot bind its interface or install the policy.
	stop()
	ok := false
	defer func() {
		if !ok {
			check(writePrivateBytes(data+"/config.json", oldConfig))
			if cache != nil {
				check(writePrivateBytes(data+"/subscriptions/cache.json", cache))
			}
			if updated != nil {
				check(writePrivateBytes(data+"/subscriptions/updated.json", updated))
			}
			start()
		}
	}()
	if err = writePrivateBytes(data+"/config.json", candidate); err != nil {
		return err
	}
	start()
	ok = true
	return nil
}
