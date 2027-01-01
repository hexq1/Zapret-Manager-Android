package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

const catalogBase = "https://raw.githubusercontent.com/hexq1/Zapret-Manager-Android-Packages/main/channels/"

type catalogItem struct {
	ID, Name, Version, Description, URL, SHA256 string
	SourceURL, SourceSHA256                     string `json:",omitempty"`
	Revision                                    int
	Dependencies                                map[string]int
	InstallConflicts                            []string `json:",omitempty"`
}
type catalogPayload struct {
	Schema                     int
	Channel                    string
	Sequence, Created, Expires int64
	Items                      []catalogItem
}
type catalogEnvelope struct {
	Schema                  int
	Key, Payload, Signature string
}
type catalogSource struct{ Key, Channel string }
type catalogCache struct {
	Sequence       int64
	Hash, Envelope string
}
type catalogRegistry struct {
	Sources map[string]catalogSource
	Cache   map[string]catalogCache
}

func httpsCatalog(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && len(raw) <= 2048
}
func sourceFor(reg catalogRegistry, address string) (catalogSource, bool) {
	for _, channel := range []string{"dev", "beta", "stable"} {
		if address == catalogBase+channel+".json" {
			return catalogSource{catalogPublisher, channel}, true
		}
	}
	s, ok := reg.Sources[address]
	return s, ok
}
func verifyCatalog(raw string, source catalogSource, now time.Time, allowExpired bool) catalogPayload {
	require(len(raw) > 0 && len(raw) <= 512<<10, "Некорректный размер каталога")
	var env catalogEnvelope
	decode([]byte(raw), &env)
	require(env.Schema == 1 && env.Key == source.Key, "Неизвестный ключ каталога")
	key, e := hex.DecodeString(source.Key)
	require(e == nil && len(key) == ed25519.PublicKeySize, "Некорректный доверенный ключ")
	payload, e := base64.StdEncoding.Strict().DecodeString(env.Payload)
	require(e == nil && len(payload) <= 256<<10, "Некорректные данные каталога")
	sig, e := base64.StdEncoding.Strict().DecodeString(env.Signature)
	require(e == nil && ed25519.Verify(key, payload, sig), "Подпись каталога не прошла проверку")
	var p catalogPayload
	decode(payload, &p)
	require(p.Schema == 1 && p.Channel == source.Channel && p.Sequence > 0, "Канал или ревизия каталога не совпадают")
	require(p.Created > 0 && p.Created <= now.Add(24*time.Hour).Unix() && p.Expires > p.Created && p.Expires-p.Created <= 366*86400, "Проверьте срок действия каталога и дату устройства")
	require(allowExpired || p.Expires > now.Unix(), "Срок действия каталога истёк. Обновите каталог")
	require(len(p.Items) <= 512, "Слишком много компонентов")
	ids := map[string]bool{}
	for _, i := range p.Items {
		require(idPattern.MatchString(i.ID) && !ids[i.ID] && i.Revision > 0 && i.Revision <= 2147483647 && i.Name != "" && len(i.Name) <= 256 && i.Version != "" && len(i.Version) <= 128 && len(i.Description) <= 4096 && httpsCatalog(i.URL), "Некорректная запись каталога")
		b, e := hex.DecodeString(i.SHA256)
		require(e == nil && len(b) == 32 && strings.ToLower(i.SHA256) == i.SHA256, "Некорректный SHA-256 компонента")
		if i.SourceURL != "" || i.SourceSHA256 != "" {
			b, e := hex.DecodeString(i.SourceSHA256)
			require(httpsCatalog(i.SourceURL) && e == nil && len(b) == 32, "Некорректные данные исходников")
		}
		for id, rev := range i.Dependencies {
			require(idPattern.MatchString(id) && id != i.ID && rev > 0, "Некорректная зависимость каталога")
		}
		for _, id := range i.InstallConflicts {
			require(idPattern.MatchString(id) && id != i.ID, "Некорректный конфликт каталога")
		}
		ids[i.ID] = true
	}
	return p
}
func (m *Manager) catalogRequest(q Request) any {
	require(httpsCatalog(q.URL), "Укажите HTTPS-адрес источника без данных входа")
	f, e := os.OpenFile(m.Root+"/catalog.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	check(e)
	defer f.Close()
	check(syscall.Flock(int(f.Fd()), syscall.LOCK_EX))
	reg := catalogRegistry{Sources: map[string]catalogSource{}, Cache: map[string]catalogCache{}}
	raw, e := os.ReadFile(m.Root + "/catalog-state.json")
	if e == nil {
		require(len(raw) <= 8<<20, "Слишком большой кеш каталога")
		decode(raw, &reg)
		require(reg.Sources != nil && reg.Cache != nil, "Повреждён реестр источников")
	} else {
		require(errors.Is(e, os.ErrNotExist), "Не удалось прочитать реестр источников")
	}
	source, known := sourceFor(reg, q.URL)
	if q.Op == "catalog_trust" {
		require(slices.Contains([]string{"dev", "beta", "stable"}, q.Mode), "Неизвестный канал")
		key, e := hex.DecodeString(q.Text)
		require(e == nil && len(key) == ed25519.PublicKeySize && strings.ToLower(q.Text) == q.Text, "Требуется открытый ключ Ed25519 из 64 hex-символов")
		if known {
			require(source.Key == q.Text && source.Channel == q.Mode, "Для замены ключа существующего источника нужна отдельная процедура")
		} else {
			require(len(reg.Sources) < 16, "Слишком много источников")
			reg.Sources[q.URL] = catalogSource{q.Text, q.Mode}
			atomic(m.Root+"/catalog-state.json", encode(reg))
		}
		return true
	}
	require(known, "Источник не доверен. Добавьте и проверьте его открытый ключ")
	cached := reg.Cache[q.URL]
	var p catalogPayload
	if q.Op == "catalog_verify" {
		p = verifyCatalog(q.Text, source, time.Now(), false)
		require(p.Sequence >= cached.Sequence, "Обнаружен откат ревизии каталога")
		hash := digest([]byte(q.Text))
		require(p.Sequence != cached.Sequence || cached.Hash == hash, "Каталог с той же ревизией был изменён")
		reg.Cache[q.URL] = catalogCache{p.Sequence, hash, q.Text}
		atomic(m.Root+"/catalog-state.json", encode(reg))
	} else {
		require(cached.Envelope != "", "Проверенный офлайн-каталог ещё не сохранён")
		require(digest([]byte(cached.Envelope)) == cached.Hash, "Повреждён кеш каталога")
		p = verifyCatalog(cached.Envelope, source, time.Now(), q.Op == "catalog_cached")
		require(p.Sequence == cached.Sequence, "Повреждена ревизия кеша")
	}
	if q.Op == "catalog_plan" {
		var requested []catalogItem
		require(len(q.Text) <= 256<<10, "Слишком большой план")
		decode([]byte(q.Text), &requested)
		require(len(requested) > 0 && len(requested) <= 16, "Выберите от 1 до 16 компонентов")
		out := []catalogItem{}
		seen := map[string]bool{}
		for _, want := range requested {
			require(!seen[want.ID], "Компонент выбран дважды")
			seen[want.ID] = true
			found := false
			for _, i := range p.Items {
				if i.ID == want.ID && i.Revision == want.Revision && i.SHA256 == want.SHA256 && i.URL == want.URL {
					out = append(out, i)
					found = true
					break
				}
			}
			require(found, "Компонент изменился. Обновите подписанный каталог")
		}
		return out
	}
	require(q.Op == "catalog_verify" || q.Op == "catalog_cached", "Неизвестный запрос каталога")
	return map[string]any{"Items": p.Items, "Source": q.URL, "Channel": p.Channel, "Sequence": p.Sequence, "Cached": q.Op == "catalog_cached", "Expired": p.Expires <= time.Now().Unix()}
}
