package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type resolverRecord struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Proto       string `json:"proto"`
	IPv6        bool   `json:"ipv6"`
	NoLog       bool   `json:"nolog"`
	NoFilter    bool   `json:"nofilter"`
}
type catalogBuffer struct {
	bytes.Buffer
	limit int
}

func (b *catalogBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New("catalog limit")
	}
	return b.Buffer.Write(p)
}

// dnscrypt-proxy itself reads and authenticates all four local source files.
// No replacement signature verifier or stamp catalogue parser is used here.
func nativeCatalog(ctx context.Context) ([]resolverRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	binary, e := filepath.Abs("bin/dnscrypt-proxy")
	if e != nil {
		return nil, e
	}
	c := exec.CommandContext(ctx, binary, "-config", "catalog.toml", "-list-all", "-include-relays", "-json")
	c.Dir = filepath.Join(filepath.Dir(filepath.Dir(binary)), "resources")
	out := &catalogBuffer{limit: 4 << 20}
	c.Stdout = out
	if e := c.Run(); e != nil {
		return nil, e
	}
	var records []resolverRecord
	if e := json.Unmarshal(out.Bytes(), &records); e != nil {
		return nil, e
	}
	if len(records) == 0 || len(records) > 20000 {
		return nil, errors.New("empty catalog")
	}
	return records, nil
}

var excludedMention = regexp.MustCompile(`(?i)(?:,?\s+(?:and|or)\s+)?yandex|яндекс(?:а)?`)

// Apply only after the native engine has verified the source signatures.
// Keep the signed caches intact and leave manually supplied stamps alone.
func filteredCatalog(records []resolverRecord) []resolverRecord {
	out := make([]resolverRecord, 0, len(records))
	for _, r := range records {
		name := strings.ToLower(r.Name)
		if strings.Contains(name, "yandex") || strings.Contains(name, "яндекс") {
			continue
		}
		r.Description = excludedMention.ReplaceAllString(r.Description, "")
		out = append(out, r)
	}
	return out
}

func catalogPage(records []resolverRecord, query, proto string, page int) result {
	counts := map[string]int{}
	found := []resolverRecord{}
	query = strings.ToLower(query)
	for _, r := range filteredCatalog(records) {
		counts[r.Proto]++
		if proto != "" && r.Proto != proto {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(r.Name+" "+r.Description), query) {
			continue
		}
		desc := []rune(r.Description)
		if len(desc) > 512 {
			r.Description = string(desc[:512]) + "…"
		}
		found = append(found, r)
	}
	total := len(found)
	start := min(page*40, total)
	end := min(start+40, total)
	return result{"servers": found[start:end], "total": total, "page": page, "pageSize": 40, "protocols": counts, "repository": "https://github.com/DNSCrypt/dnscrypt-resolvers"}
}
func catalogRPC(args []string) result {
	if tool != "dnscrypt" || (len(args) != 0 && len(args) != 3) {
		return fail("Некорректный запрос каталога")
	}
	query, proto, page := "", "", 0
	if len(args) == 3 {
		query, proto = args[0], args[1]
		var e error
		page, e = strconv.Atoi(args[2])
		if e != nil || page < 0 || page > 500 || len(query) > 256 || len(proto) > 32 {
			return fail("Некорректный фильтр каталога")
		}
		switch proto {
		case "", "DNSCrypt", "DoH", "oDoH target", "DNSCrypt relay", "oDoH relay":
		default:
			return fail("Неизвестный протокол")
		}
	}
	records, e := nativeCatalog(context.Background())
	if e != nil {
		return fail("Не удалось загрузить и проверить подписанные библиотеки DNSCrypt")
	}
	return catalogPage(records, query, proto, page)
}
