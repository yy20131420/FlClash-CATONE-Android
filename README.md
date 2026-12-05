# FlClash CATONE Android

An independent open-source derivative of [FlClash](https://github.com/chen08209/FlClash), based on the FlClash **v0.9.5** source baseline. Downstream Android version: **v0.9.7** (build `2026120506`), display name `FlClash CATONE`, Android package `com.follow.clash.dev`. Desktop test builds (Linux x64, Windows) are versioned **0.1.0**.

**This is not an official FlClash release and is not endorsed by the original FlClash authors or maintainers. All current builds are unofficial test builds — not stable or formal releases.**

## Download

All release assets (APKs, desktop bundles, source archives, test reports, build logs, and checksums) are on this repository's [Releases page](https://github.com/yy20131420/FlClash-CATONE-Android/releases).

## What this adds

CATONE protocol integration, added by this project: a CATONE proxy type with Keystore (AES-GCM) credential storage, GoMobile binding, `VpnService.protect(fd)` and TUN bridge wiring, and Keystore-based configuration storage. Ordinary profiles still run on Mihomo, which **was not modified in this cycle**.

The protocol itself is a separate project: [CATONE-Protocol](https://github.com/yy20131420/CATONE-Protocol). The two projects are developed, versioned, and released separately; neither replaces the other, and a release of one is not a release of the other.

## Relationship to Upstream

> This project is an independent open-source derivative of FlClash, based on the FlClash v0.9.5 source baseline. It is maintained and released independently and is not an official FlClash distribution. FlClash source code, trademarks, copyright notices, and licenses remain subject to their respective rights and terms. Nothing in this repository implies sponsorship, endorsement, or affiliation with the original FlClash authors or maintainers.

## Downstream Development Principles

> This downstream development preserves upstream attribution and licensing, discloses material modifications, keeps CATONE-specific changes identifiable, avoids implying official affiliation, maintains third-party notices, and documents the upstream baseline used for each release.

In practice: preserve FlClash attribution, copyright, and GPL-3.0 notices; disclose downstream modifications (branding/display name, About page, CATONE integration, GoMobile, `VpnService`/TUN bridge, Keystore storage); never present this as an official FlClash release or imply endorsement; preserve all upstream and third-party license obligations; keep CATONE changes identifiable in the tree, docs, or history; record the exact upstream baseline per release; and do not claim ownership of unmodified upstream components — Mihomo remains an upstream component under its own licensing and attribution.

**Downstream modifications:** display name changed to `FlClash CATONE`; About page updated (upstream attribution, GPL-3.0 notice, CATONE status, unofficial-test-build wording, links to these repositories, copyright contact); CATONE integration as described above; CATONE Go module in-tree; Linux and Windows runners carried for the desktop test builds; bilingual legal/disclaimer/privacy documents added. Full details: `CATONE-ABOUT-CHANGELOG.md` and `CATONE-TEST-REPORT.md`.

## Upstream baseline

| Component | Baseline |
|---|---|
| FlClash | v0.9.5, `deba70d80d2af509171f9c6465de9d14719f0399` |
| Mihomo (`core/Clash.Meta` submodule) | `fea29264f541cba170bb8b7dda84697aa1dbcc3b`, unmodified |
| prism_ui (`plugins/prism_ui` submodule) | `cae9a43572bddb9b20b9350ef7fde3f434a758c7` |

History is preserved in full: tag `v0.9.5` marks the upstream baseline, branch `catone-v0.9.5` carries the earlier CATONE work, and downstream releases land as identifiable commits on `main` (tags `android-v0.9.6`, `android-v0.9.7`, `desktop-v0.1.0`).

## Build and test

Clone with submodules (`git clone --recurse-submodules`), then follow `docs/building.md`. Android release build: `flutter build apk --debug --target-platform android-arm64 --no-pub`.

Status: Go tests/race/vet and `go mod verify` passed; `flutter analyze` clean; About/display-name tests (24) passed; the full Flutter suite run was stopped before completion and is not recorded as passed. See `CATONE-TEST-REPORT.md`.

## Known limitations

- All current builds are **unofficial test builds**, not stable or formal releases.
- The Android APK is an ARM64 **Debug** build; it is **not production-signed**. The v0.9.7 APK was build- and signature-verified; it was not installed on a device or emulator by the build team this round. Device acceptance for this client was established with v0.9.6: tested on a **real Android 16 device** (IPv4 and IPv6 traffic fully proxied) and on Android Studio emulators running **Android 13–17**.
- Linux 0.1.0 is a Debug GUI bundle: dynamic dependencies check clean and it starts under Xvfb, but that is a short smoke test, not full desktop acceptance.
- Windows 0.1.0 is **source only** this round; no Windows binary was produced (the build host is Linux, and Flutter builds Windows targets only on Windows hosts).
- The CATONE protocol is `0.1-draft`: not frozen, not independently security-audited.

## Security and license

Report vulnerabilities via GitHub's private vulnerability reporting; see `SECURITY.md`. License: GPL-3.0 (`LICENSE`, `LICENSE-STATUS.md`); third-party notices in `THIRD_PARTY_NOTICES.md`.

Copyright and infringement notices: gcdwscn@gmail.com
