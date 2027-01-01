package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var profileID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`)

type ProfileInfo struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

func profilesDir() string {
	return filepath.Join(data, "profiles")
}

func profileType(raw []byte) string {
	var cfg map[string]any

	if json.Unmarshal(raw, &cfg) != nil {
		return "invalid"
	}

	for _, key := range []string{"outbounds", "endpoints"} {
		items, _ := cfg[key].([]any)

		for _, item := range items {
			o, _ := item.(map[string]any)
			tag, _ := o["tag"].(string)
			kind, _ := o["type"].(string)

			if tag == "proxy" && kind != "" {
				return kind
			}
		}
	}

	return "unknown"
}

func listProfiles() ([]ProfileInfo, error) {
	if err := os.MkdirAll(profilesDir(), 0700); err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(profilesDir())
	if err != nil {
		return nil, err
	}

	result := []ProfileInfo{}

	for _, entry := range entries {
		if !entry.Type().IsRegular() ||
			!strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		id := strings.TrimSuffix(entry.Name(), ".json")
		if !profileID.MatchString(id) {
			continue
		}

		raw, err := os.ReadFile(filepath.Join(profilesDir(), entry.Name()))
		if err != nil {
			return nil, err
		}

		result = append(result, ProfileInfo{
			ID:   id,
			Type: profileType(raw),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})

	return result, nil
}

func importProfile(args []string) (any, error) {
	if owned() != 0 {
		return nil, fmt.Errorf("Остановите Forkozz перед импортом")
	}

	if len(args) != 3 {
		return nil, fmt.Errorf("Требуются ID, формат и содержимое")
	}

	id, format, content := args[0], args[1], args[2]

	if !profileID.MatchString(id) || len(id) > 15 {
		return nil, fmt.Errorf("Имя профиля должно содержать от 1 до 15 латинских букв, цифр, тире или подчёркиваний")
	}

	if len(content) == 0 || len(content) > 1<<20 {
		return nil, fmt.Errorf("Некорректный размер профиля")
	}

	switch format {
	case "uri", "wg", "json", "warp-wg", "warp-masque":
	default:
		return nil, fmt.Errorf("Неподдерживаемый формат")
	}

	if err := os.MkdirAll(profilesDir(), 0700); err != nil {
		return nil, err
	}

	target := filepath.Join(profilesDir(), id+".json")

	if _, err := os.Lstat(target); err == nil {
		return nil, fmt.Errorf("Профиль уже существует")
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	tmp, err := os.MkdirTemp(data, ".import-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	input := filepath.Join(tmp, "input")
	output := filepath.Join(tmp, "profile.json")

	if err := os.WriteFile(input, []byte(content), 0600); err != nil {
		return nil, err
	}

	if format == "json" {
		if err := os.WriteFile(output, []byte(content), 0600); err != nil {
			return nil, err
		}
	} else {
		importer, err := filepath.Abs("bin/zm-import")
		if err != nil {
			return nil, err
		}

		err = exec.Command(importer,
			"-format", format,
			"-index", "1",
			"-input", input,
			"-output", output,
			"-cache-path", filepath.Join(profilesDir(), id+".db"),
		).Run()

		if err != nil {
			return nil, fmt.Errorf("Некорректный или неподдерживаемый профиль")
		}
	}

	raw, err := os.ReadFile(output)
	if err != nil {
		return nil, err
	}

	kind := profileType(raw)

	if format == "json" && (kind == "warp" || kind == "masque") {
		return nil, fmt.Errorf("Для WARP используйте отдельный формат профиля")
	}
	if kind == "invalid" || kind == "unknown" {
		return nil, fmt.Errorf("Не найден транспорт proxy")
	}

	composition := map[string]any{
		"transports": []any{
			map[string]any{
				"tag":    "imported",
				"config": json.RawMessage(raw),
			},
		},
		"final": "imported",
	}

	composeInput := filepath.Join(tmp, "compose-input.json")
	composeOutput := filepath.Join(tmp, "composed.json")

	if err := writePrivateJSON(composeInput, composition); err != nil {
		return nil, err
	}

	importer, err := filepath.Abs("bin/zm-import")
	if err != nil {
		return nil, err
	}

	err = exec.Command(importer,
		"-format", "compose",
		"-index", "1",
		"-input", composeInput,
		"-output", composeOutput,
	).Run()

	if err != nil {
		return nil, fmt.Errorf("Профиль несовместим с компоновщиком Forkozz")
	}

	composed, err := os.ReadFile(composeOutput)
	if err != nil {
		return nil, err
	}

	config, err := buildConfig(composed, "gvisor")
	if err != nil {
		return nil, err
	}

	checkPath := filepath.Join(tmp, "check.json")

	if err := os.WriteFile(checkPath, config, 0600); err != nil {
		return nil, err
	}

	if err := exec.Command(engine(), "check", "-c", checkPath).Run(); err != nil {
		return nil, fmt.Errorf("Sing-box отклонил конфигурацию")
	}

	if err := writePrivateBytes(target, raw); err != nil {
		return nil, err
	}

	return ProfileInfo{ID: id, Type: kind}, nil
}

// Only importProfile can publish these files. Reuse its validated transport,
// never the imported routing table, listeners or a caller-supplied cache path.
func profileNode(id, tag string, experimental object) (object, bool, error) {
	if !profileID.MatchString(id) || len(id) > 15 {
		return nil, false, fmt.Errorf("Неверное имя профиля")
	}
	raw, err := os.ReadFile(filepath.Join(profilesDir(), id+".json"))
	if err != nil {
		return nil, false, fmt.Errorf("Профиль не найден")
	}
	var p struct{ Outbounds, Endpoints []object }
	if json.Unmarshal(raw, &p) != nil {
		return nil, false, fmt.Errorf("Неверный формат профиля")
	}
	for _, list := range [][]object{p.Outbounds, p.Endpoints} {
		for _, node := range list {
			if node["tag"] != "proxy" {
				continue
			}
			node["tag"] = tag
			kind := node["type"]
			if kind == "wireguard" && node["system"] != false {
				return nil, false, fmt.Errorf("Допускается только пользовательский WireGuard")
			}
			if node["detour"] == "direct" {
				node["detour"] = "direct-out"
			}
			if kind == "warp" || kind == "masque" {
				if experimental["cache_file"] != nil {
					return nil, false, fmt.Errorf("Выберите один профиль WARP для всех секций")
				}
				profile, ok := node["profile"].(map[string]any)
				if !ok {
					return nil, false, fmt.Errorf("Нет параметров WARP")
				}
				profile["detour"] = "direct-out"
				experimental["cache_file"] = object{"enabled": true, "path": filepath.Join(profilesDir(), id+".db"), "store_" + kind.(string) + "_config": true}
			}
			return node, kind == "wireguard" || kind == "warp", nil
		}
	}
	return nil, false, fmt.Errorf("Профиль не содержит транспорт")
}
