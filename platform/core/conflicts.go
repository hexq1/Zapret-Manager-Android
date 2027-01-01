package main

import "slices"

// StressOzz 5.153. Use stable platform IDs, including packages signed before
// InstallConflicts existed. The embedded NetShift library has no package ID.
type blocker struct {
	first, second []string
	reason        string
}

var blockers = []blocker{
	{[]string{"zapret"}, []string{"zapret2"}, "Обе версии управляют обходом DPI. Выберите одну версию."},
	{[]string{"forkozz"}, []string{"netshift"}, "Отдельный NetShift управляет собственной конфигурацией. Forkozz её не меняет."},
	{[]string{"forkozz", "netshift"}, []string{"steer", "mixomo", "podkoplite"}, "Оба инструмента направляют трафик сервисов в туннель."},
	{[]string{"forkozz", "netshift"}, []string{"doh"}, "NetShift внутри Forkozz и самостоятельный NetShift шифруют DNS сами."},
	{[]string{"forkozz"}, []string{"podkop", "podkop-plus", "passwall", "passwall2"}, "Оба инструмента перехватывают трафик."},
	{[]string{"forkozz"}, []string{"nextdns"}, "Оба инструмента перехватывают DNS."},
	{[]string{"steer"}, []string{"podkoplite"}, "Оба инструмента направляют трафик в туннель."},
	{[]string{"steer"}, []string{"splify2", "luci-app-steer"}, "Ядром Steer уже управляет другая панель."},
	{[]string{"podkoplite"}, []string{"podkop"}, "Обычный Podkop несовместим с podkop-exp."},
	{[]string{"podkoplite"}, []string{"doh"}, "Оба инструмента перехватывают DNS."},
	{[]string{"mixomo"}, []string{"bytetube"}, "Оба инструмента используют hev-socks5-tunnel."},
	{[]string{"forkozz", "steer", "mixomo", "doh"}, []string{"tachyon", "forkop", "forkop-x"}, "Оба инструмента перехватывают трафик и DNS."},
}

func installReason(a, b Manifest) string {
	for _, rule := range blockers {
		if slices.Contains(rule.first, a.ID) && slices.Contains(rule.second, b.ID) ||
			slices.Contains(rule.first, b.ID) && slices.Contains(rule.second, a.ID) {
			return rule.reason
		}
	}
	if slices.Contains(a.InstallConflicts, b.ID) || slices.Contains(b.InstallConflicts, a.ID) {
		return "Совместная установка запрещена в подписанном манифесте."
	}
	return ""
}

func (m *Manager) checkInstallConflicts() {
	ids := sorted(m.Active)
	for i, id := range ids {
		a := m.Active[id].Meta
		for _, other := range ids[i+1:] {
			b := m.Active[other].Meta
			reason := installReason(a, b)
			require(reason == "", "Конфликт установки «%s» (%s) и «%s» (%s). %s Оставьте один пакет. Удаление выполняется вручную.", a.Name, id, b.Name, other, reason)
		}
	}
}

func (m *Manager) warnings(status Fields) Fields {
	out := Fields{}
	for _, id := range []string{"forkozz", "steer"} {
		if _, ok := m.Active[id]; !ok {
			continue
		}
		if status["bytetube"] == "running" || (m.Settings["bytetube"] != nil && m.Settings["bytetube"].Auto && status["bytetube"] != "") {
			out[id] = "ByeTube включён. YouTube пускайте только через что-то одно."
		}
	}
	if status["steer"] != "" && status["doh"] != "" {
		out["doh"] = "Для совместной работы со Steer выберите режим перехвата DNS «Авто»."
	}
	return out
}
