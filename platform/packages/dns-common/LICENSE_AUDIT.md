# DNS components redistribution audit · 2027-01-01

The unmodified official Android ARM64 dnscrypt-proxy **2.1.22** binary is pinned to SHA256 `9cf93a97ed1e1131996ccc7a8c27cb254e2765bf6a478fce1fa98493078268b7`.
The official release ZIP SHA256 is `fd1a69c0f25ed7318a9791de446930133e3ca498e9453707e5bb33950f01ffe1`.
Both were compared with the asset from https://github.com/DNSCrypt/dnscrypt-proxy/releases/tag/2.1.22 .
Tag commit: `83bf82e4bbf65394ebb69cd0d1342d0714ce1842`; Go 1.27.0.
The official binary itself reports `vcs.modified=true`; it has not been rebuilt or modified here.

All **29 linked modules**, their exact versions and direct/indirect declarations match the tag's `vendor/modules.txt` and `go.mod`. The inventory and individual copyright/license/NOTICE files are under `redist/`. Android system libraries are not bundled.

| Material | Distribution requirement | Supplied material |
|---|---|---|
| dnscrypt-proxy ISC; MIT/ISC/BSD/Zlib/Unlicense dependencies | Preserve copyright, permissions and disclaimers; identify changes | Original notices; unchanged official binary; source provenance |
| HashiCorp go-immutable-radix/v2 v2.1.0 and golang-lru/v2 v2.0.7, MPL-2.0 | Preserve notices, make covered source available and identify its location | Complete tagged vendor sources, licenses and source-location notice in each companion source archive |
| Android adapter/launcher, GPL-3.0-only | Corresponding source and license | Adapter with its own vendored dependencies, launcher C source and build instructions |
| StressOzz, Apache-2.0 | LICENSE/NOTICE, mark Android adaptations | Original LICENSE/NOTICE and exact generated shell/Web resources |
| Resolver data, CC-BY-4.0 | Attribution, license link, mark adaptations | DNSCrypt resolver-list attribution, full license text, filtering notice; original signed caches remain unchanged |

No incompatible distribution requirement was found. Release is conditional on uploading the companion source archive beside each binary package and retaining these notices. MPL-covered source remains MPL-2.0; aggregation with the separate GPL Android controller does not replace third-party licenses. The companion archive also includes the full official engine source and vendor tree, including dependencies not linked into Android.

The CC-BY-4.0 legal text is copied verbatim from the SPDX license-list-data text corresponding to the canonical Creative Commons license. Manual DNS stamps are unaffected by preset filtering. Source authentication still happens in the native engine before filtering.
