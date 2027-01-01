package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

type steerCatalogEntry struct {
	ID     string `json:"id"`
	Name   string `json:"name_ru"`
	File   string `json:"file"`
	Format string `json:"format"`
	URL    string `json:"url"`
}

func steerCatalogParse(data []byte) (map[string]steerCatalogEntry, error) {
	var source struct {
		Version    string              `json:"version"`
		Categories []steerCatalogEntry `json:"categories"`
	}
	if err := json.Unmarshal(data, &source); err != nil || source.Version == "" || len(source.Categories) == 0 || len(source.Categories) > 512 {
		return nil, errors.New("invalid Steer catalog")
	}
	entries := make(map[string]steerCatalogEntry)
	for _, entry := range source.Categories {
		parts := strings.Split(entry.ID, ":")
		if len(parts) != 2 || !safeRuleTag(parts[0]) || !safeRuleTag(parts[1]) ||
			entry.Name == "" || len(entry.Name) > 128 || entry.Format != "srs" ||
			filepath.Ext(entry.File) != ".lst" || strings.Contains(entry.File, "..") ||
			!strings.HasSuffix(entry.URL, ".srs") || entries[entry.ID].ID != "" {
			return nil, errors.New("invalid Steer catalog entry")
		}
		u, err := url.Parse(entry.URL)
		if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			(u.Host != "github.com" && u.Host != "raw.githubusercontent.com") {
			return nil, errors.New("invalid Steer list URL")
		}
		entries[entry.ID] = entry
	}
	return entries, nil
}

func steerCatalogList(entries map[string]steerCatalogEntry) ([]byte, error) {
	items := make([]map[string]string, 0, len(entries))
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		entry := entries[id]
		items = append(items, map[string]string{"id": entry.ID, "name": entry.Name, "source": strings.Split(entry.ID, ":")[0]})
	}
	return json.Marshal(map[string]any{"services": items})
}

func steerCatalogRoute(entry steerCatalogEntry, path, outbound string) ([]byte, error) {
	if !routeDestinationValid(outbound) {
		return nil, errors.New("invalid outbound")
	}
	tag := "st_" + strings.ReplaceAll(entry.ID, ":", "_")
	input := map[string]any{
		"rules":    []any{map[string]any{"rule_set": []string{tag}, "outbound": outbound}},
		"rule_set": []any{map[string]string{"type": "local", "tag": tag, "format": "binary", "path": path}},
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	if _, err := parseRouteFor(encoded, routeDestinationValid); err != nil {
		return nil, err
	}
	return encoded, nil
}
