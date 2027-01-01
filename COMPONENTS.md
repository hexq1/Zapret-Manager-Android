# Dev-компоненты · v0.1.0-dev.1

Каждый релиз содержит подписанный ZIP, corresponding source и SHA256SUMS. APK не включает эти движки. Версии пакетов обновляются независимо от версии платформы.

| Компонент / Component | Версия / Version | Revision | Релиз / Release |
|---|---|---|---|
| ByeTube (`bytetube`) | 0.1.2-dev | 3 | [Download](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/dev-bytetube-0.1.2-dev-r3) |
| Zapret (`zapret`) | 1.0.3-dev | 4 | [Download](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/dev-zapret-1.0.3-dev-r4) |
| Telegram WS Proxy (`tgws`) | 0.1.9-dev | 10 | [Download](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/dev-tgws-0.1.9-r10) |
| DNSCrypt Proxy (`dnscrypt`) | 0.1.5-dev | 6 | [Download](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/dev-dnscrypt-0.1.5-dev-r6) |
| DNS over HTTPS (`doh`) | 0.1.2-dev | 3 | [Download](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/dev-doh-0.1.2-dev-r3) |

- ByeTube: ByeDPI `306b65d`, шесть пресетов StressOzz; установка конфликтует с Mixomo. SOCKS5 `127.0.0.1:1088`, без аутентификации; только изолированное тестовое окружение до изоляции других UID.
- Zapret: nfqws `5fa754d`; конфликт запуска с Zapret2, проверка занятого nfqws. Отдельный прежний издатель сохранён.
- Telegram WS Proxy: основной режим — выбранные Telegram-клиенты Android/IPv4; дополнительные MTProto/SOCKS5/Intent/QR и сеансовый LAN-доступ. Ограничения раздачи — в [COMPATIBILITY.md](COMPATIBILITY.md).
- DNSCrypt Proxy: dnscrypt-proxy 2.1.22, DNSCrypt/DoH/ODoH, серверы/ретрансляторы/автовыбор; localhost TCP/UDP 5354.
- DNS over HTTPS: тот же движок, 28 пресетов, localhost TCP/UDP 5053. Установка конфликтует с `forkozz`, `netshift`, `podkoplite`, `tachyon`, `forkop`, `forkop-x`.

Обе DNS-службы владеют общим ресурсом `dns` и одновременно не запускаются. Менеджер дополнительно проверяет ресурсы, зависимости и конфликты манифестов. Отсутствие другого пакета в таблице не означает его готовности. Forkozz не включён в Dev-каталог.

## English

Every component release includes a signed ZIP, corresponding source archive and SHA256SUMS. Engines are separate from the APK and update independently. Versions and release links are in the table above.

ByeTube provides six StressOzz presets over an explicit, unauthenticated localhost SOCKS5 listener on port 1088; use an isolated test environment until other-UID access is isolated. It conflicts with Mixomo at install time. Zapret uses nfqws `5fa754d`, retains its existing publisher and conflicts with Zapret2 at runtime; duplicate nfqws is rejected. Telegram WS Proxy primarily serves selected primary-profile Telegram clients over IPv4, with supplementary manual links and session LAN access.

DNSCrypt Proxy uses dnscrypt-proxy 2.1.22 for DNSCrypt/DoH/ODoH, relays and automatic selection on localhost TCP/UDP 5354. DNS over HTTPS uses the same engine, 28 presets and localhost TCP/UDP 5053. Its install conflicts are `forkozz`, `netshift`, `podkoplite`, `tachyon`, `forkop`, `forkop-x`. Both DNS components claim the shared `dns` resource and cannot run together. Neither changes system DNS automatically.

The manager also enforces manifest dependencies, resources and conflicts. Forkozz is not in this Dev catalog. See [COMPATIBILITY.md](COMPATIBILITY.md#english) for verified scope and limits.
