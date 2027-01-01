# Zapret Manager Android · Developer Preview v0.1.0-dev.1

## Русский

Модульный менеджер сетевых инструментов для Android с root-доступом и интерфейсом StressOzz. Один APK `org.zapret.platform`, модуль APatch `zm-platform` и независимые подписанные ZIP-компоненты с отдельными настройками и обновлениями.

[Скачать Developer Preview](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/v0.1.0-dev.1) · [Установка](INSTALL.md) · [Совместимость](COMPATIBILITY.md) · [Компоненты](COMPONENTS.md) · [Исходники и лицензии](SOURCE_AUDIT.md)

Пять Dev-компонентов: ByeTube, Zapret, Telegram WS Proxy, DNSCrypt Proxy и DNS over HTTPS. Beta и Stable пока пусты. Forkozz в этот выпуск не входит. Это экспериментальная сборка для ARM64/Android 11+; проверенная конфигурация — OnePlus 15 с APatch. Ограничения каждого компонента перечислены отдельно: наличие в каталоге не означает поддержку всех устройств и режимов.

Каталоги Dev/Beta/Stable подписаны Ed25519; менеджер проверяет подпись каталога, SHA256 загрузки, подпись манифеста и хеши файлов ZIP. Издатель Zapret сохранён отдельно от издателя каталога. Не подтверждайте неизвестный ключ без сверки отпечатка. `SHA256SUMS` позволяет проверить файлы релиза, но сам по себе не подтверждает издателя. APK подписан прежним сертификатом приложения; APatch ZIP имеет внутренние SHA256 и внешнюю подпись набора контрольных сумм.

Исходники платформы: GPL-3.0; сторонние материалы сохраняют свои лицензии. StressOzz — Apache-2.0, оригинальный Rust Telegram transport — MIT. Corresponding source каждого компонента опубликован рядом с его ZIP. Персональные конфигурации и ключи подписи в экспорт не включены.

## English

A modular network tools manager for rooted Android, using the StressOzz interface. One `org.zapret.platform` APK, the `zm-platform` APatch module, and independently signed ZIP components with separate settings and updates.

[Download Developer Preview](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/v0.1.0-dev.1) · [Install](INSTALL.md#english) · [Compatibility](COMPATIBILITY.md#english) · [Components](COMPONENTS.md#english) · [Sources and licenses](SOURCE_AUDIT.md#english)

Five Dev components are available: ByeTube, Zapret, Telegram WS Proxy, DNSCrypt Proxy and DNS over HTTPS. Beta and Stable are empty. Forkozz is outside this release. This experimental ARM64/Android 11+ preview was tested on a OnePlus 15 with APatch; consult each component's limits before use.

The manager verifies Ed25519 catalog signatures, download SHA256, manifest signatures and ZIP member hashes. Zapret retains its separate existing publisher. Verify unfamiliar publisher fingerprints before approving them. `SHA256SUMS` checks integrity; the accompanying Ed25519 signature authenticates the checksum set against `publisher.hex`. The APK retains the application's existing signing certificate. The APatch ZIP also contains internal SHA256 checksums.

Platform sources use GPL-3.0; third-party licenses remain intact, including Apache-2.0 for StressOzz and MIT for the original Rust Telegram transport. Each component release includes corresponding sources and redistribution notices. Signing keys and personal settings are excluded.

[Source repository / Репозиторий исходников](https://github.com/hexq1/Zapret-Manager-Android)
