package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func prepare() error {
	if owned() != 0 {
		return fmt.Errorf("Остановите Forkozz перед применением конфигурации")
	}

	source := filepath.Join(data, "sections.json")

	tmp, err := os.MkdirTemp(data, ".prepare-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	importer, err := filepath.Abs("bin/zm-import")
	if err != nil {
		return err
	}

	composed := filepath.Join(tmp, "composition.json")

	out, err := exec.Command(
		importer,
		"-format", "sections",
		"-index", "1",
		"-input", source,
		"-output", composed,
		"-profile-root", data,
	).CombinedOutput()

	if err != nil {
		return fmt.Errorf("Ошибка секций: %s", out)
	}

	raw, err := os.ReadFile(composed)
	if err != nil {
		return err
	}

	config, err := buildConfig(raw, "gvisor")
	if err != nil {
		return err
	}

	candidate := filepath.Join(tmp, "config.json")

	if err := os.WriteFile(candidate, config, 0600); err != nil {
		return err
	}

	out, err = exec.Command(
		engine(), "check", "-c", candidate,
	).CombinedOutput()

	if err != nil {
		return fmt.Errorf("Ошибка проверки sing-box: %s", out)
	}

	return os.Rename(candidate, filepath.Join(data, "config.json"))
}
