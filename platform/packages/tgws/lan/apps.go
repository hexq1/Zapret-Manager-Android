package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"zm/androidapps"
)

type appsState = androidapps.StoredSelection
type appResult map[string]any

const maxAppsFile = androidapps.MaxSelectionFile

func decodeApps(raw []byte, out any) error {
	if len(raw) > maxAppsFile {
		return os.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return os.ErrInvalid
	}
	return nil
}

func readApps(root *os.Root) (appsState, error)     { return androidapps.ReadSelection(root) }
func saveApps(root *os.Root, state appsState) error { return androidapps.WriteSelection(root, state) }

func appRequest(ctx context.Context, data, method string, args []string, list func(context.Context) ([]androidapps.ID, error)) appResult {
	fail := func(s string) appResult { return appResult{"error": s} }
	if (method == "apps_save" && len(args) != 1) || (method != "apps_save" && len(args) != 0) {
		return fail("Некорректный запрос приложений")
	}
	if method != "apps" && method != "apps_save" && method != "apps_clear" {
		return fail("Неизвестный запрос приложений")
	}
	if ctx.Err() != nil {
		return fail("Операция отменена")
	}
	root, e := os.OpenRoot(data)
	if e != nil {
		return fail("Хранилище приложений недоступно")
	}
	defer root.Close()
	lock, e := root.OpenFile(".apps.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return fail("Хранилище приложений недоступно")
	}
	defer lock.Close()
	st, e := lock.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return fail("Хранилище приложений недоступно")
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 || st.Mode().Perm()&0077 != 0 {
		return fail("Хранилище приложений недоступно")
	}
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return fail("Выбор приложений занят. Повторите запрос")
	}
	state, e := readApps(root)
	if e != nil && method != "apps_clear" {
		return fail("Сохранённый выбор повреждён. Сбросьте выбор явно")
	}
	if method == "apps_clear" {
		e = saveApps(root, appsState{1, []androidapps.ID{}})
	} else {
		if list == nil {
			return fail("Не удалось проверить приложения основного профиля")
		}
		catalog, err := list(ctx)
		if err != nil || ctx.Err() != nil {
			return fail("Не удалось проверить приложения основного профиля")
		}
		if method == "apps" {
			_, err = androidapps.Selection(catalog, state.Apps)
			return appResult{"apps": catalog, "selected": state.Apps, "stale": len(state.Apps) > 0 && err != nil}
		}
		var chosen []androidapps.ID
		if decodeApps([]byte(args[0]), &chosen) != nil {
			return fail("Некорректный выбор приложений")
		}
		if _, err = androidapps.Selection(catalog, chosen); err != nil {
			return fail(err.Error())
		}
		if ctx.Err() != nil {
			return fail("Операция отменена")
		}
		e = saveApps(root, appsState{1, chosen})
	}
	if e != nil {
		return fail("Не удалось подтвердить сохранение. Обновите список приложений")
	}
	return appResult{"ok": true}
}

func parseAppsRequest(r io.Reader) ([]string, error) {
	raw, e := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return nil, os.ErrInvalid
	}
	var q struct{ Args []string }
	d := json.NewDecoder(bytes.NewReader(raw))
	if e = d.Decode(&q); e != nil {
		return nil, e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, os.ErrInvalid
	}
	return q.Args, nil
}

func serveApps(method string) {
	syscall.Umask(0077)
	result := appResult{"error": "Некорректный запрос приложений"}
	data := os.Getenv("ZM_DATA")
	args, e := parseAppsRequest(os.Stdin)
	if filepath.IsAbs(data) && e == nil {
		ctx := context.Background()
		if method == "apps_add" {
			result = addTelegramApp(ctx, data, args, androidapps.List)
		} else {
			result = appRequest(ctx, data, method, args, androidapps.List)
			if method == "apps" && result["error"] == nil {
				filtered, err := telegramCatalog(ctx, data, result["apps"].([]androidapps.ID), result["selected"].([]androidapps.ID), nativeActivities)
				if err != nil {
					result = appResult{"error": "Не удалось проверить клиентов Telegram и браузеры"}
				} else {
					result["apps"] = filtered
				}
			}
		}
	}
	json.NewEncoder(os.Stdout).Encode(result)
}
