# Совместимость и подтверждённые границы

Требования манифестов: Android API 30+ (Android 11), ARM64. Проверено на OnePlus 15 с APatch, Android API 37 и SELinux Enforcing. Наличие совместимого ядра и root-инструментов обязательно. Magisk, KernelSU и другие устройства не проверены. Изолированные профили не поддерживаются тестовой матрицей.

Проверены установка/обновление APK прежним сертификатом, установка APatch ZIP, атомарное обновление backend и сохранение настроек. Проверки core с race detector, Android lifecycle пяти компонентов и интерфейса в светлой/тёмной теме пройдены до публикации. Финальная сборка не проходила повторную перезагрузку. Успех на Wi-Fi с роутером, выполняющим обход, не доказывает операторский обход.

| Компонент | Проверено | Граница |
|---|---|---|
| ByeTube | Шесть пресетов, реальный SOCKS5 HTTP 204, запуск/остановка в Android netns | Только явный SOCKS5; локальный 1088 без аутентификации. До изоляции доступа других UID — только изолированное тестовое окружение. Нет прозрачного перехвата/QUIC/фильтра доменов |
| Zapret | Обновление прежним издателем, остановка/запуск и сохранение настроек | Нужен NFQUEUE ядра; второго nfqws не запускает; IPv6 не заявлен |
| Telegram WS Proxy | Мобильный resPQ, соединения AyuGram без встроенного прокси, очистка worker; ручной запуск | IPv4 выбранных Telegram-клиентов основного профиля; Telegram Web, IPv6 и прозрачная раздача не готовы; сообщения/медиа клиента раздачи не подтверждены |
| DNSCrypt Proxy | Подписанный resolver cache, автоматический пул, реальные IPv4 UDP/TCP ответы | Локальный DNS, не общесистемный перехват; IPv6 не включён в подтверждённую сетевую матрицу |
| DNS over HTTPS | Реальные IPv4 UDP/TCP ответы, конфликт DNS и интерфейс | Локальный DNS; конфликт установки с Forkozz и рядом других пакетов |

Яндекс исключён из DNS-пресетов и автоматического пула после штатной проверки подписанных исходных списков. Ручные DNS stamps сохранены. Перехват IPv6, Steer и BindHosts в выпуск не входят. Forkozz остаётся отдельной последующей задачей.

## English

Manifest requirements: Android API 30+ (Android 11), ARM64. Tested on OnePlus 15, APatch, Android API 37, SELinux Enforcing. Kernel features and compatible root utilities are required. Magisk, KernelSU, other devices and isolated Android profiles are outside the verified matrix.

APK updates with the existing certificate, APatch ZIP installation, atomic backend replacement and settings retention passed. Core race tests, Android lifecycle checks for all five components and light/dark UI checks passed before publication. A reboot of the final build was not repeated. Wi-Fi behind a router that already circumvents restrictions is not evidence of carrier-level circumvention.

| Component | Verified | Limits |
|---|---|---|
| ByeTube | Six presets, real SOCKS5 HTTP 204, Android netns start/stop | Explicit SOCKS5 only; unauthenticated localhost port 1088. Use an isolated test environment until access from other UIDs is isolated. No transparent routing, QUIC or domain filter |
| Zapret | Same-publisher update, start/stop and settings retention | Requires kernel NFQUEUE; rejects a second nfqws; IPv6 not claimed |
| Telegram WS Proxy | Mobile resPQ, AyuGram connections without client proxy, worker cleanup; manual startup | Selected primary-profile Telegram clients over IPv4; no Telegram Web, IPv6 or transparent tethering; tethered message/media transfer unverified |
| DNSCrypt Proxy | Signed resolver cache, automatic pool, real IPv4 UDP/TCP DNS answers | Local DNS, no automatic system DNS interception; IPv6 outside verified network matrix |
| DNS over HTTPS | Real IPv4 UDP/TCP DNS answers, conflict enforcement and UI | Local DNS; install conflicts include Forkozz |

Yandex presets and automatic selections are filtered after native source signature verification; manual stamps remain available. IPv6 capture, Steer and BindHosts are outside this preview. Forkozz remains a separate later task.
