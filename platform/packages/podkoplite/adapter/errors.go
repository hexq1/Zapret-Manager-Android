package main

const operationError = "Не удалось выполнить операцию. Проверьте адрес подписки, выбор узлов и настройки."

// Return only reviewed literals. Compiler, parser and transport errors may
// embed subscription URLs, credentials or entire outbound configurations.
func publicError(err error) string {
	if err == nil {
		return operationError
	}
	switch err.Error() {
	case "Не удалось загрузить подписку",
		"Не удалось прочитать список серверов",
		"Требуется HTTPS",
		"Укажите HTTPS-адрес подписки",
		"Неподдерживаемый User-Agent",
		"Проверьте режим выбора серверов",
		"Неизвестный сервис",
		"Сначала запишите подписку",
		"Выбранный сервер недоступен в подписке",
		"Закреплённый сервер отсутствует":
		return err.Error()
	default:
		return operationError
	}
}
