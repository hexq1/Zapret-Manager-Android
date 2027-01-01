# Исходники, лицензии и проверка · v0.1.0-dev.1

Экспорт содержит исходники платформы/адаптеров, ресурсы и тексты лицензий. `PUBLICATION_FILES.json` перечисляет каждый файл экспорта и SHA256 (сам манифест исключён). Публичная история начинается с отдельного чистого экспорта; рабочая история и данные устройства не публикуются. Source-архив платформы соответствует опубликованному коммиту исходников. Сборка не обещает побайтовое совпадение бинарников разных toolchain.

| Материал | Ревизия/версия | Лицензия и соответствующие исходники |
|---|---|---|
| Платформа, Android adapters/launcher | v0.1.0-dev.1 | GPL-3.0; LICENSE, platform source и source каждого компонента |
| StressOzz Web/LuCI | 5.153, `40d5936d08ad9efbd8708775a632dfe49b1167fc` | Apache-2.0; LICENSE/NOTICE, изменённые Android resources; reviewed HEAD 5.157 не меняет build pin |
| ByeDPI | `306b65d4acb3d9b1bb253974867287fb677b13be` | MIT; полный source в ByeTube source |
| nfqws / Zapret | `5fa754d03113d290e6ce30dc9d0d08aa9d481612` | MIT; source, Android build scripts и архивы libmnl/libnfnetlink/libnetfilter_queue с их LGPL/GPL notices в Zapret source |
| Flowseal resources | `88eb5d4a216c6d68ca3acd23a331038b52d3b889` | MIT; оригинальные notices и точные generated payload resources |
| TG Rust transport / Go worker | См. SOURCE.json и DEPENDENCIES.json в TG source | MIT/GPL adapter, полные native sources, vendored Go modules и Rust dependency notices; отдельные лицензии сохраняются |
| dnscrypt-proxy | 2.1.22, `83bf82e4bbf65394ebb69cd0d1342d0714ce1842` | ISC; неизменённый официальный Android binary, полный tagged source/vendor в обоих DNS source |
| 29 linked DNS engine modules | redist/DEPENDENCIES.json | 39 notices, включая MPL-2.0 sources HashiCorp, MIT/ISC/BSD/Zlib/Unlicense; LICENSE_AUDIT.md |
| Resolver data | Включённый подписанный snapshot | CC-BY-4.0, полная лицензия, атрибуция DNSCrypt/dnscrypt-resolvers, описание фильтрации; native signed cache неизменён |

Source каждого компонента лежит рядом с ZIP в его GitHub Release: ссылки в [COMPONENTS.md](COMPONENTS.md). В source включены рецепты, исходники launcher/adapter/engine и точные generated payload resources. Исходный DNS example localhost.pem с закрытым тестовым ключом не распространяется; при необходимости он генерируется локально по рецепту. Новые подписи не требуют раскрытия ключей сборщику.

Аудит проверяет текущий экспорт и исходную чистую Git-историю, состав и безопасные пути архивов, private-key/token/device/URI patterns, наличие notices. Разрешены только закреплённые тестовые `.example` URI в importer tests и один буквальный upstream-пример Shadowsocks. Это проверка по заданным шаблонам и инвентарю, а не гарантия обнаружения любых возможных данных.

Сборка платформы: Go 1.26 (core, androidapps, procowner, tethering), Android NDK с ARM64 API 30 compiler; `NDK_ROOT=... sh platform/tools/build-module.sh`. APK: Gradle 9.9.3, AGP 9.4.0, SDK 37 и совместимый JDK (Java source/target 17): `cd platform && gradle :app:assembleRelease`. Требуется установленный Gradle; wrapper не включён. Release signing выполняется отдельно существующим сертификатом. Для сборки компонентов используйте companion source archives: некоторые старые prepare.py в общем snapshot ссылаются на внутренние build paths/историю и не являются автономными recipes.

Для проверки внешней подписи набора SHA256 используйте Python 3 и пакет `cryptography`:

```sh
python3 tools/verify_release.py /path/to/downloaded/release
```

Скрипт проверяет raw Ed25519 `SHA256SUMS.sig` над точными байтами `SHA256SUMS`, затем каждый перечисленный файл. Сначала независимо сверьте `publisher.hex` с ключом репозитория пакетов. Подпись ZIP-компонента дополнительно проверяется менеджером с его собственным издателем; Zapret сохраняет отдельный прежний ключ. APK имеет собственный сертификат; его можно проверить Android SDK `apksigner verify --print-certs zm-platform.apk`. APatch-модуль не является APK и не имеет APK-сертификата.

## English

The export contains platform and adapter sources, resources and license texts. `PUBLICATION_FILES.json` inventories every exported file and its SHA256, excluding itself. The public history starts from a separate clean export; working history and device data are not included. The platform source archive is generated from the published source commit. Byte-for-byte reproducibility across toolchains is not claimed.

The table above records exact revisions and license locations. Each component's companion source archive is published beside its ZIP; see [COMPONENTS.md](COMPONENTS.md#english). Archives include build recipes, launcher/adapter/engine sources and exact generated runtime resources. Third-party licenses remain intact, including MPL-covered HashiCorp source, netfilter LGPL/GPL source archives and DNS resolver CC-BY-4.0 attribution. DNS redistribution details are in `platform/packages/dns-common/LICENSE_AUDIT.md` and `redist/DEPENDENCIES.json` in the source repository and DNS source archives. No signing key is needed to compile.

The audit covers the current export and its initial clean Git history, archive entries, notices and private-key/token/device/URI patterns. Reviewed exceptions are pinned synthetic `.example` importer fixtures and one literal upstream Shadowsocks example. Pattern scanning does not guarantee detection of every possible kind of private data. The upstream localhost.pem sample containing a test private key is excluded; a local generation recipe is supplied.

Platform build: Go 1.26 and Android NDK ARM64 API 30 compiler; run `NDK_ROOT=... sh platform/tools/build-module.sh`. APK build: Gradle 9.9.3, AGP 9.4.0, Android SDK 37 and a compatible JDK (Java source/target 17); run `gradle :app:assembleRelease` inside `platform`. Gradle is installed separately; no wrapper is included. Release APK signing is external. For component builds use companion source archives; some historical prepare.py scripts in the common snapshot depend on internal build paths/history and are not standalone recipes.

To verify the release checksum signature and every listed file, install Python 3 and `cryptography`, then run `python3 tools/verify_release.py /path/to/downloaded/release`. First independently compare `publisher.hex` with the package repository's key. `SHA256SUMS.sig` is raw Ed25519 over the exact checksum-file bytes. Component ZIP signatures use their own publishers, including Zapret's separate existing publisher. Verify the APK certificate separately with Android SDK `apksigner verify --print-certs zm-platform.apk`. The APatch module has internal hashes and the external checksum signature, not an APK certificate.
