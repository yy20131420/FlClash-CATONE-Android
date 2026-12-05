# CATONE 构建指南

本指南针对 FlClash v0.9.5 衍生工作树和 CATONE Protocol `0.1-draft` 原型。项目尚未公开发布；客户端源码归档是工作树快照，Git 历史另有独立中文命名归档。请保留上游版权、许可证和子模块来源。

## 所需工具

需要 Git 与已检出的子模块、Go `1.27.0` 或更新版本（见根目录 `go.mod`）、Flutter `3.50.0` 或更新版本（Dart `3.10.0` 或更新版本）、Android SDK/构建工具，以及 Flutter 项目 hooks 所需的 Rust 和平台工具链。Android SDK 还需支持 ARM64 Android Debug APK 构建。具体平台依赖以 Flutter、Gradle 和相应 native hook 的诊断为准。

确认子模块与基线：

```bash
git submodule update --init --recursive
git submodule status
```

预期 FlClash 基线为 `deba70d80d2af509171f9c6465de9d14719f0399`；Mihomo 子模块为 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`，且本项目不修改其源码。

## Go 客户端与服务端

从仓库根目录执行：

```bash
go mod verify
go test ./...
go test -race ./... -count=1
go vet ./...
```

本机编译：

```bash
mkdir -p dist/local
go build -trimpath -o dist/local/catonec ./client/cmd/catonec
go build -trimpath -o dist/local/catoned ./server/cmd/catoned
```

示例交叉编译（纯 Go CLI 二进制；Android CLI 不是 APK，也不覆盖 VPN/TUN app 的运行期验收）：

```bash
mkdir -p dist/local
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -o dist/local/catonec-linux-amd64 ./client/cmd/catonec
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o dist/local/catonec-windows-amd64.exe ./client/cmd/catonec
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -o dist/local/catonec-android-arm64 ./client/cmd/catonec
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -o dist/local/catoned-linux-amd64 ./server/cmd/catoned
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o dist/local/catoned-windows-amd64.exe ./server/cmd/catoned
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -o dist/local/catoned-android-arm64 ./server/cmd/catoned
```

Android Go CLI 交叉编译产物不含 VPNService/TUN 生命周期；FlClash Android App 的 CATONE client 则由 Android Core build 的 GoMobile binding 提供。

## Android ARM64 Debug APK

从仓库根目录运行：

```bash
flutter pub get
flutter analyze --no-pub
flutter test --no-pub
export ANDROID_HOME=/path/to/android-sdk
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/28.2.13676358"
flutter build apk --debug --target-platform android-arm64
```

本项目 `pubspec.yaml` 版本为 `0.9.6+2026120504`。本轮 ARM64 Debug APK 已构建为 `dist/FlClash-CATONE-v0.9.6-安卓ARM64调试版-20261205-04.apk`，包名 `com.follow.clash.dev`，显示名 `FlClash CATONE`，版本 `0.9.6`，构建号 `2026120504`。V2 签名与 manifest 元数据验证通过，SHA-256 为 `705971cd69dea8e35c6028333f97b42d80bab77190c8e2dfa756284aa9c52dc4`。APK 单独交付，不放进源码/文档总 ZIP；使用 Android Debug 证书，不适合作为正式生产签名发布。

该构建目标为 ARM64，CATONE GoMobile 核心 `libclash.so` 为 ARM aarch64。源码已接入 `VpnService.protect(fd)`、现有 TUN FD bridge 和 Keystore AES-GCM 配置存储；普通 FlClash 配置仍走 Mihomo。没有真机/模拟器或真实服务器连接验收，因此未验证 VPN/TUN 实际流量、远端认证、DNS 或网络切换。

## 服务端部署

服务器配置生成、Ubuntu systemd 安装和卸载见 [`服务端部署指南`](server-deployment.md)。配置生成器已做本机权限、TLS 主机名和服务启动/停止冒烟测试；安装与卸载脚本只通过 Bash 语法检查，未在真实 Ubuntu 24.04 主机运行。脚本不自动修改防火墙；部署者须自行设置 UDP 防火墙规则、目标 ACL、凭据分发与轮换。

## 测试与限制

本轮 `go mod verify`、`go test ./...`、`go test -race ./... -count=1` 和 `go vet ./...` 均通过；`flutter analyze --no-pub` 无问题，CATONE/About 专项测试 24 项通过。Flutter 全量测试为了优先完成交付，在执行中由用户要求中断；只有部分进度日志，没有有效最终汇总，不视为全量测试通过。详细结果见 [`测试报告`](../dist/FlClash-CATONE-v0.9.6-测试报告-20261205.md)。

Go 测试包含本机 QUIC + echo TCP/UDP 与 SOCKS5 回环端到端流程，不代表公网性能、安全审计、IPv6、弱网或生产部署已验收。桌面显示名配置已更新，但本轮未构建桌面包；设备/真实服务器连接验收未完成。CATONE 协议仍为 `0.1-draft`，未冻结、未独立审计。
