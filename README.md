# FlClash CATONE Android

FlClash CATONE is an independent open-source derivative of FlClash, based on the upstream FlClash v0.9.5 source baseline. The current downstream client version is **v0.9.6**. This repository contains the Flutter and Android client source code, including the CATONE integration added by this project for Android.

**This is not an official FlClash release. It is not endorsed by the original FlClash authors or maintainers.**

- Upstream project: FlClash by chen08209 — https://github.com/chen08209/FlClash
- Upstream baseline for this release: FlClash v0.9.5, commit `deba70d80d2af509171f9c6465de9d14719f0399`
- Application display name: `FlClash CATONE`
- Android package: `com.follow.clash.dev`
- Downstream version: `0.9.6` (build `2026120504`)

## CATONE Integration

CATONE-specific Android integration was added by this project:

- A CATONE proxy type in the client core, with credentials stored in the Android Keystore (AES-GCM) vault, plus support for subscription-supplied credentials registered at dial time when no vault credential exists.
- GoMobile integration of the CATONE Go client (`core/mobile/catone.go`).
- Android `VpnService` integration, including `VpnService.protect(fd)` and the TUN file-descriptor bridge.
- Keystore-based CATONE configuration storage (`CatoneConfigStore.kt`).
- The CATONE Go module in-tree (`client/`, `protocol/`, `server/`) used to build the Android client.

Ordinary FlClash profiles continue to be handled by Mihomo. **Mihomo was not modified in this development cycle**; the `core/Clash.Meta` submodule remains pinned to the upstream commit recorded below.

The protocol itself is specified and released separately — see [Relationship to CATONE Protocol](#relationship-to-catone-protocol).

## Relationship to Upstream

> This project is an independent open-source derivative of FlClash, based on the FlClash v0.9.5 source baseline. It is maintained and released independently and is not an official FlClash distribution. FlClash source code, trademarks, copyright notices, and licenses remain subject to their respective rights and terms. Nothing in this repository implies sponsorship, endorsement, or affiliation with the original FlClash authors or maintainers.

## Downstream Development Principles

> This downstream development preserves upstream attribution and licensing, discloses material modifications, keeps CATONE-specific changes identifiable, avoids implying official affiliation, maintains third-party notices, and documents the upstream baseline used for each release.

1. Preserve FlClash attribution, copyright notices, and GPL-3.0 licensing information.
2. Clearly disclose downstream modifications, including application branding and display-name changes, About-page changes, Android CATONE integration, GoMobile integration, Android `VpnService` and TUN bridge integration, Keystore-based configuration storage, and other CATONE-specific changes.
3. Do not present this derivative project as an official FlClash release.
4. Do not imply that FlClash authors or maintainers endorse, support, or are responsible for CATONE features or releases.
5. Preserve all original license obligations and third-party license requirements.
6. Keep CATONE-specific changes identifiable in the source tree, documentation, or commit history.
7. Record the exact upstream FlClash version and commit baseline used for each release.
8. Do not claim ownership of unmodified upstream components. Mihomo continues to be identified as an upstream component and retains its original licensing and attribution.

## Documented Downstream Modifications (v0.9.6)

- Application branding and display name changed to `FlClash CATONE` across Android, Flutter, tray/launcher, and desktop resources (the internal `appName` remains `FlClash` for storage and configuration compatibility). Only the Android build was produced and verified this cycle.
- About page updated to present the upstream author and project attribution, the GPL-3.0 notice, the CATONE version/build, and the Android integration and acceptance status.
- Android CATONE integration added: CATONE proxy type and credential vault in the core, GoMobile binding, `VpnService` and TUN bridge wiring, Keystore-based configuration storage.
- CATONE Go module (client, wire protocol, server prototype) integrated in-tree for the Android build.
- Bilingual legal notice, disclaimer, and privacy policy documents added under `docs/legal/`.
- CATONE documentation added (`CATONE-README.md`, `CATONE-SOURCE-PACKAGE.md`, `CATONE-TEST-REPORT.md`, `CATONE-ABOUT-CHANGELOG.md`).

The full upstream history is preserved in this repository: the `v0.9.5` tag marks the upstream baseline, the `catone-v0.9.5` branch carries the earlier CATONE work, and the v0.9.6 changes land as an identifiable downstream commit on top.

### Upstream baseline recorded for this release

| Component | Baseline |
|---|---|
| FlClash | v0.9.5, commit `deba70d80d2af509171f9c6465de9d14719f0399` |
| Mihomo (`core/Clash.Meta` submodule) | commit `fea29264f541cba170bb8b7dda84697aa1dbcc3b`, unmodified |
| prism_ui (`plugins/prism_ui` submodule) | commit `cae9a43572bddb9b20b9350ef7fde3f434a758c7` |

## Relationship to CATONE Protocol

> The FlClash CATONE Android client and CATONE Protocol are separate open-source projects. The Android client integrates CATONE functionality for Android, while CATONE Protocol provides the independent protocol specification and Go client/server prototypes. They are developed, packaged, versioned, and released separately.

- This client repository does not replace the protocol repository.
- The protocol can be tested and deployed independently of this client.
- A release of one project does not automatically constitute a release of the other.

Protocol repository: https://github.com/yy20131420/CATONE-Protocol

## Build Instructions

This is a Flutter project. Clone with submodules:

```sh
git clone --recurse-submodules https://github.com/yy20131420/FlClash-CATONE-Android.git
```

See `docs/building.md` for the full build guide, toolchain versions, and code-generation steps. The Android ARM64 debug build used for the current release was produced with:

```sh
flutter build apk --debug --target-platform android-arm64 --no-pub
```

## Test Instructions and Status

- Go module: `go test ./...`, `go test -race ./... -count=1`, `go vet ./...`, `go mod verify` — passed.
- Flutter static analysis: `flutter analyze --no-pub` — no issues found.
- About/display-name widget tests (24 tests) — passed.
- Full Flutter test suite: the run was stopped before completion at the publisher's request; no final summary exists, so the full suite is **not** recorded as passed.
- APK: build succeeded; package name, display name, and version verified with `aapt dump badging`; `apksigner verify` reports the V2 signature valid.

See `CATONE-TEST-REPORT.md` for the complete test report.

## Known Limitations

- **The APK is an Android ARM64 Debug build. It is not production-signed.**
- **Real-device, emulator, VPN/TUN, and real-server acceptance testing has not been completed.** A successful build does not demonstrate that VPN traffic flows on a device.
- CATONE import and tunneling are currently Android-only; desktop display-name resources were updated but no desktop packages were built or verified this cycle.
- The CATONE protocol is `0.1-draft`: not frozen and not independently security-audited.
- The TUN path routes IPv4 traffic; IPv6 traffic may bypass the tunnel.

## Security

Please report vulnerabilities through GitHub's private vulnerability reporting for this repository. Do not post exploitable details, real credentials, private keys, or subscription URLs in public issues or pull requests. See `SECURITY.md`.

## License

This project is distributed under the GNU General Public License v3.0; see `LICENSE` and `LICENSE-STATUS.md`. Upstream and third-party components remain under their own licenses; see `THIRD_PARTY_NOTICES.md` and `NOTICE.catone`.

## Changelog

See `CHANGELOG.md`, `CATONE-ABOUT-CHANGELOG.md`, and the GitHub Releases page. The current client release is `android-v0.9.6`.
