# Установка · v0.1.0-dev.1

1. Требуются ARM64, Android 11+ и root. Проверен APatch; другие root-менеджеры не подтверждены. Сначала сохраните резервную копию настроек.
2. Скачайте `zm-platform.apk`, `zm-platform-apatch.zip`, `SHA256SUMS`, `SHA256SUMS.sig` и `publisher.hex` из [релиза](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/v0.1.0-dev.1). Сверьте ключ с `publisher.hex` в репозитории пакетов. Проверка: `sha256sum --ignore-missing -c SHA256SUMS`. Внешняя подпись — raw Ed25519 над точными байтами SHA256SUMS; инструкция и проверяющий скрипт находятся в [SOURCE_AUDIT.md](SOURCE_AUDIT.md).
3. Установите APK и установите ZIP через APatch. Предоставьте менеджеру root-доступ. Для новой установки требуется перезагрузка для автоматического запуска модуля; повторная проверка перезагрузки финальной сборки в эту матрицу не входила.
4. Откройте раздел пакетов, выберите канал Dev и обновите каталог. Устанавливайте нужные компоненты независимо. Ручная установка подписанного ZIP также доступна. При первом доверии сверьте издателя и подтверждайте только ожидаемый ключ.
5. Настройте и запускайте компоненты по одному, соблюдая конфликты из [COMPONENTS.md](COMPONENTS.md). DNSCrypt и DoH не запускаются одновременно. DoH нельзя устанавливать рядом с указанными конфликтующими пакетами, включая Forkozz. Не удаляйте рабочие пакеты ради проверки конфликта.

Для обновления используйте тот же сертификат APK и прежнего издателя каждого компонента. Настройки компонентов сохраняются. При ошибке восстановления доступны резервная копия и явная остановка; не удаляйте pending-журнал вручную. Перед удалением компонента остановите его через менеджер. Перед удалением APatch-модуля остановите все компоненты; затем удалите модуль штатными средствами APatch и APK средствами Android. Автоматическое удаление пользовательских данных не заявляется.

Компоненты не являются VPN-профилями. DNS-службы слушают локальные порты и не меняют системный DNS автоматически. ByeTube требует явного SOCKS5-подключения приложения. Не переносите тестовые конфигурации поверх своих рабочих данных.

## English

1. Use ARM64, Android 11+ and root. APatch is tested; compatibility with other root managers is unverified. Back up your settings first.
2. Download the APK, APatch ZIP, `SHA256SUMS`, `SHA256SUMS.sig` and `publisher.hex` from the [release](https://github.com/hexq1/Zapret-Manager-Android-Packages/releases/tag/v0.1.0-dev.1). Compare the public key with the package repository. Run `sha256sum --ignore-missing -c SHA256SUMS`; see [SOURCE_AUDIT.md](SOURCE_AUDIT.md#english) for raw Ed25519 signature verification.
3. Install the APK and install the ZIP using APatch; grant the application root access. A fresh installation needs a reboot for module autostart. The final-build reboot was not repeated in this release's test matrix.
4. Open Packages, select Dev and refresh the catalog. Install components independently, or import a signed ZIP manually. Verify the publisher fingerprint before granting first-time trust.
5. Configure and start components individually, observing [conflicts](COMPONENTS.md#english). DNSCrypt and DoH cannot run together. DoH cannot be installed alongside listed conflicting packages, including Forkozz. Preserve existing working components.

Updates require the same APK certificate and each component's existing publisher. Component settings persist. Recovery errors retain a backup and pending journal; use explicit Stop instead of deleting the journal manually. Stop components before removal. Stop all components before removing the APatch module through APatch and uninstalling the APK through Android. Automatic removal of user data is not promised.

DNS services bind local ports without automatically changing system DNS. ByeTube requires explicit SOCKS5 client configuration. Keep test configurations separate from working data.
