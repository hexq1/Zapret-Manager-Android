package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func getSections() (any, error) {
	b, err := os.ReadFile(filepath.Join(data, "sections.json"))

	if os.IsNotExist(err) {
		return map[string]any{
			"transports": []any{},
			"sections":   []any{},
			"groups":     []any{},
			"final":      "direct",
		}, nil
	}

	if err != nil {
		return nil, err
	}

	var result map[string]any
	if err := json.Unmarshal(b, &result); err != nil {
		return nil, err
	}

	return result, nil
}

func setSections(args []string) (any, error) {
	if owned() != 0 {
		return nil, fmt.Errorf("Остановите Forkozz перед изменением секций")
	}

	if len(args) != 1 || len(args[0]) > 1<<20 {
		return nil, fmt.Errorf("Некорректная конфигурация секций")
	}

	var candidate map[string]any
	if err := json.Unmarshal([]byte(args[0]), &candidate); err != nil {
		return nil, err
	}
	if candidate == nil {
		return nil, fmt.Errorf("Пустая конфигурация")
	}

	path := filepath.Join(data, "sections.json")

	old, err := os.ReadFile(path)
	existed := err == nil

	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	if err := writePrivateJSON(path, candidate); err != nil {
		return nil, err
	}

	if err := prepare(); err != nil {
		var restoreErr error

		if existed {
			restoreErr = writePrivateBytes(path, old)
		} else {
			restoreErr = os.Remove(path)
		}

		if restoreErr != nil {
			return nil, fmt.Errorf("%v; восстановление: %v", err, restoreErr)
		}

		return nil, err
	}

	return map[string]any{"ok": true}, nil
}
