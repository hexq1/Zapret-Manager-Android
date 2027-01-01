package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"zm/androidapps"
)

type queryActivities = androidapps.ActivityQuery

var nativeActivities = androidapps.QueryActivities

func activityPackages(raw []byte) (map[string]bool, error) { return androidapps.ParseActivities(raw) }
func manualRoot(data string) (*os.Root, error) {
	root, e := os.OpenRoot(data)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	if e = root.Mkdir("apps-manual", 0700); e != nil && !errors.Is(e, os.ErrExist) {
		return nil, e
	}
	return root.OpenRoot("apps-manual")
}
func telegramCatalog(ctx context.Context, data string, all, selected []androidapps.ID, query queryActivities) ([]androidapps.ID, error) {
	allowed := map[string]bool{}
	for _, args := range [][]string{{"-a", "android.intent.action.VIEW", "-d", "tg://resolve?domain=telegram"}, {"-a", "android.intent.action.MAIN", "-c", "android.intent.category.APP_BROWSER"}} {
		raw, e := query(ctx, args...)
		if e != nil || ctx.Err() != nil {
			return nil, os.ErrInvalid
		}
		names, e := activityPackages(raw)
		if e != nil {
			return nil, e
		}
		for name := range names {
			allowed[name] = true
		}
	}
	manual, e := manualRoot(data)
	if e != nil {
		return nil, e
	}
	defer manual.Close()
	saved, e := androidapps.ReadSelection(manual)
	if e != nil {
		return nil, e
	}
	for _, a := range append(saved.Apps, selected...) {
		if slices.Contains(all, a) {
			allowed[a.Package] = true
		}
	}
	out := []androidapps.ID{}
	for _, a := range all {
		if allowed[a.Package] {
			out = append(out, a)
		}
	}
	return out, nil
}
func addTelegramApp(ctx context.Context, data string, args []string, list func(context.Context) ([]androidapps.ID, error)) appResult {
	fail := func(s string) appResult { return appResult{"error": s} }
	if len(args) != 1 || len(args[0]) > 255 {
		return fail("Введите имя пакета установленного клиента")
	}
	all, e := list(ctx)
	if e != nil || ctx.Err() != nil {
		return fail("Не удалось проверить приложения основного профиля")
	}
	var found *androidapps.ID
	for _, a := range all {
		if a.Package == args[0] {
			a := a
			found = &a
			break
		}
	}
	if found == nil {
		return fail("Приложение не найдено или UID недоступен в основном профиле")
	}
	root, e := manualRoot(data)
	if e != nil {
		return fail("Не удалось открыть список клиентов")
	}
	defer root.Close()
	state, e := androidapps.ReadSelection(root)
	if e != nil {
		return fail("Список добавленных клиентов повреждён")
	}
	if !slices.Contains(state.Apps, *found) {
		state.Apps = append(state.Apps, *found)
	}
	if len(state.Apps) > 1024 || androidapps.WriteSelection(root, state) != nil {
		return fail("Не удалось сохранить клиента")
	}
	return appResult{"ok": true}
}
