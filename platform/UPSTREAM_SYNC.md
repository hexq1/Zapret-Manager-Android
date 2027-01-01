# StressOzz synchronization · 2027-01-01

Integrated resource baseline: **5.153**, `40d5936d08ad9efbd8708775a632dfe49b1167fc`.
Reviewed upstream HEAD: **5.157**, `d50dc53c65d863bdb8ec5ca72230b696fe4d172e`, https://github.com/StressOzz/Zapret-Manager . The pinned build input remains 5.153; no original installer was executed or copied over the Android adaptation.

Compared actual installer source and changelog, not only release titles. No changes were found in engine-version constants or the separate main/YouTube strategy documents. Changes concentrate on Steer, WARP probing, router configuration and Web UI.

For this preview:
- Recovery failures remain inspectable and cancellable through explicit stop, with the original pending journal and safety checks retained.
- Android DoH already uses strict netip validation and accepts IPv6 literals; malformed and zero-padded IPv4 addresses are rejected. Upstream's new bracket/explicit-port syntax remains a later compatibility task.
- Android switches already use labelled native switch inputs. Router UCI commits, port forwards, dnsmasq reloads and lease edits do not apply to this platform.
- Forkozz logread timeouts and successful direct GitHub fallback are present in both baseline and reviewed installer content, despite appearing in merged commit history. The Android adapter uses bounded Go HTTP requests and no logread. Do not copy router fallback logic across the Android Kill Switch.

Queue after preview:
1. Review Steer-independent backup UTF-8 naming and transaction cleanup against Android export/import; retain Android's own transaction model.
2. Evaluate accessible switch activation boundaries and mobile tab alignment where shared UI code applies.
3. Add bracketed IPv6/explicit DoH bootstrap-port parsing with focused validation tests if required; do not broaden IPv6 capture scope.
4. Review safe, bounded list-download fallback for Forkozz without bypassing its Kill Switch.
5. Keep VLESS TLS-fragmentation overrides, WARP probe URL/hysteresis, per-egress scan scheduling, .srs torrent rules and Steer workspace changes deferred: Steer is excluded from current scope.

Future comparisons must use the exact reviewed HEAD above, while generated-resource builders continue validating their separate integrated 5.153 blob until an intentional adapter update is tested.
