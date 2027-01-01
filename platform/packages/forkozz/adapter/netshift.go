package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type object = map[string]any

// Android's executable search path and UCI delta directory are private to the
// signed release and this transaction. Never source user or subscription data.
func native(dir, program string, input []byte, args ...string) ([]byte, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(root+"/bin/"+program, args...)
	cmd.Env = []string{"PATH=" + root + "/bin:/system/bin:/system/xbin", "LD_LIBRARY_PATH=" + root + "/lib", "ZM_DATA=" + data,
		"ZM_FK_CONFDIR=" + dir, "ZM_FK_STATE=" + data, "ZM_FK_LIB=" + root + "/resources", "ZM_FK_BIN=" + root + "/bin/netshift",
		"ZM_FK_SBCONF=" + data + "/config.json", "ZM_FK_RBCONF=" + root + "/resources/services.conf", "ZM_FK_STDIR=" + data,
		"ZM_ENGINE_PID=" + fmt.Sprint(owned()), "TMPDIR=" + data + "/tmp", "HOME=" + data}
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if err != nil || !json.Valid(out) {
		// Upstream errors can echo subscription URLs, user input and keys.
		var result struct{ Error string }
		if json.Unmarshal(out, &result) == nil && result.Error != "" {
			// Keep the original warning, dropping quoted input and URLs.
			msg, _, _ := strings.Cut(result.Error, "«")
			if !strings.ContainsAny(msg, "/@\\") && len(msg) < 380 {
				return nil, errors.New(strings.TrimSpace(msg))
			}
		}
		return nil, fmt.Errorf("Forkozz: не удалось выполнить %s", args[0])
	}
	return out, nil
}

func upstream(dir string, input []byte, args ...string) (json.RawMessage, error) {
	return native(dir, "forkozz", input, args...)
}

func initUCI() error {
	for _, d := range []string{"tmp", "delta", "subscriptions"} {
		if err := os.MkdirAll(filepath.Join(data, d), 0700); err != nil {
			return err
		}
	}
	_, err := os.Stat(data + "/netshift")
	if !os.IsNotExist(err) {
		return err
	}
	b, err := os.ReadFile("resources/netshift")
	if err != nil {
		return err
	}
	return writePrivateBytes(data+"/netshift", b)
}

func changeUCI(method, arg string) (any, error) {
	dir, err := os.MkdirTemp(data, ".uci-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err = os.Mkdir(dir+"/delta", 0700); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(data + "/netshift")
	if err != nil {
		return nil, err
	}
	if err = writePrivateBytes(dir+"/netshift", b); err != nil {
		return nil, err
	}
	var result json.RawMessage
	if method == "set" || method == "hide" {
		var payload struct{ Sec string }
		if json.Unmarshal([]byte(arg), &payload) != nil {
			return nil, errors.New("Укажите настройки секции")
		}
		if method == "set" {
			result, err = upstream(dir, []byte(arg), method)
		} else {
			result, err = upstream(dir, []byte(arg), method, payload.Sec)
		}
	} else {
		result, err = upstream(dir, nil, method, arg)
	}
	if err != nil {
		return nil, err
	}
	if _, err = compileUCI(dir, false); err != nil {
		return nil, err
	}
	b, err = os.ReadFile(dir + "/netshift")
	if err != nil {
		return nil, err
	}
	return result, writePrivateBytes(data+"/netshift", b)
}

func forkRPC(method string, args []string) (any, error) {
	if err := initUCI(); err != nil {
		return nil, err
	}
	arg := ""
	if len(args) > 0 {
		arg = args[0]
	}
	sec, value, _ := strings.Cut(arg, "|")
	switch method {
	case "dns_test":
		return testDNS(sec, value)
	case "cfg":
		return upstream(data, nil, "get", arg)
	case "set", "secdel", "hide":
		return changeUCI(method, arg)
	case "route":
		return upstream(data, nil, "route", sec, "", value)
	case "select", "probe":
		return upstream(data, nil, method, sec, value)
	case "home_forget":
		if !profileID.MatchString(sec) {
			return nil, errors.New("Неверная секция")
		}
		return upstream(data, nil, "forget", sec)
	case "servers", "latency", "stats", "conns", "secstate", "latmode", "nodepol":
		return upstream(data, nil, method, arg)
	case "update_subs":
		_, err := compileUCI(data, true)
		return object{"ok": err == nil}, err
	}
	return nil, errors.New("Неизвестная команда Forkozz")
}

// StressOzz _fk_heal_sec waits for two consecutive failures and then retries
// every 15 checks. NetShift owns probing, switching and return to the home node.
func maintenance() error {
	if err := tunnelFilters(false); err != nil {
		return err
	}
	main, err := readSection(data, "")
	if err != nil {
		return err
	}
	if err = refreshDue(main); err != nil {
		return err
	}
	if _, err = upstream(data, nil, "guard"); err != nil {
		return err
	}
	for _, sec := range main.Sections {
		if !sec.Enabled || !profileID.MatchString(sec.Name) {
			continue
		}
		if _, err = upstream(data, nil, "fallwatch", sec.Name); err != nil {
			return err
		}
		if _, err = upstream(data, nil, "home", sec.Name); err != nil {
			return err
		}
		state, err := upstream(data, nil, "heal", sec.Name)
		if err != nil {
			return err
		}
		var r struct{ Dead, Hold bool }
		if err = json.Unmarshal(state, &r); err != nil {
			return err
		}
		path := data + "/tmp/heal-" + sec.Name
		if !r.Dead || r.Hold {
			os.Remove(path)
			continue
		}
		var count int
		prev, _ := os.ReadFile(path)
		json.Unmarshal(prev, &count)
		count++
		if err = writePrivateJSON(path, count); err != nil {
			return err
		}
		if count == 2 || count%15 == 0 {
			if _, err = upstream(data, nil, "heal", sec.Name, "switch"); err != nil {
				return err
			}
		}
	}
	return nil
}
