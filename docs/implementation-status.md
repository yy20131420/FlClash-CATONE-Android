# CATONE 实施状态

## 当前基线

FlClash 基线为 v0.9.5 提交 `deba70d80d2af509171f9c6465de9d14719f0399`；Mihomo 子模块锁定 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`，本轮未修改 Mihomo。CATONE Protocol 为 `v0.1-draft`，尚未冻结，未独立审计。

## 已存在的 Go 原型

`protocol/`、`client/`、`server/` 含独立 Go wire/client/server、标准 SOCKS5 adapter/CLI 及测试。实现基线包括 QUIC v1、TLS 1.3、ALPN `catone/1`、禁用 0-RTT、token hash authentication、防重放缓存、TCP 转发和 UDP DATAGRAM。测试包含真实本地 QUIC + echo TCP/UDP SOCKS5 E2E。

## Android 接入与边界

Android 已通过 Core 模块的 GoMobile 绑定接入 CATONE client，并在 `VpnService` 中对 QUIC UDP socket 调用 `protect(fd)`，使用系统建立的 TUN FD（MTU 1500）连接 CATONE TUN bridge。CATONE profile link 通过现有导入确认路径接收；令牌不出现在确认文案或应用日志，配置以 Android Keystore AES-GCM 加密后存储。普通 FlClash 配置仍使用原 Mihomo 路径，CATONE profile 导入/隧道仅支持 Android。

Android ARM64 Debug APK 已成功构建，包名、显示名、版本和 V2 签名已核验。GoMobile 核心 `libclash.so` 为 ARM aarch64。没有连接真机或模拟器，也没有用户服务器配置，因此没有设备安装、`VpnService.protect(fd)` 运行期、远端认证/流量、DNS、IPv6、网络切换或撤销验收；不得把构建成功描述成连接已实测可用。

## 测试记录

- `go mod verify`、`go test ./...`、`go test -race ./... -count=1` 与 `go vet ./...`：全部通过。
- `flutter analyze --no-pub`：无问题。About/客户端显示名专项测试 24 项全部通过。
- Flutter 全量测试按用户要求在执行中被停止。中断前部分日志显示 3,869 项通过、8 项跳过，随后出现测试进程清理错误，没有有效最终汇总；全量测试状态记为未完成/未知，不算通过。
- 本轮未重跑 Android Gradle Core/Service 单元测试；没有真机/模拟器、实际 VPN/TUN 流量或真实 CATONE 服务端验收。

详细记录见[测试报告](../dist/FlClash-CATONE-v0.9.6-测试报告-20261205.md)、[Flutter 全量测试部分日志](../dist/FlClash-CATONE-v0.9.6-Flutter全量测试日志-20261205.log)与[Android 构建日志](../dist/FlClash-CATONE-v0.9.6-安卓ARM64构建日志-20261205.log)。

## 当前 APK 与交付结构

当前 APK 为 `dist/FlClash-CATONE-v0.9.6-安卓ARM64调试版-20261205-04.apk`，包名 `com.follow.clash.dev`，显示名 `FlClash CATONE`，版本 `0.9.6`，构建号 `2026120504`。它是 ARM64 Debug 签名测试包，SHA-256 为 `705971cd69dea8e35c6028333f97b42d80bab77190c8e2dfa756284aa9c52dc4`，单独交付且不放进总 ZIP。

Android 客户端源码快照与 CATONE Protocol `0.1-draft` 源码分别打包；另有独立许可证/致谢、法律文件、测试报告、交付清单和校验清单。交付总 ZIP 汇总这些源码与文档，严格排除 APK 二进制。Git 历史归档保留基线历史；本轮准确工作树内容以 Android 客户端源码快照为准。

## 未实现与下一步

- server 配置生成、Ubuntu systemd 安装和卸载脚本已实现：配置生成器通过本机文件权限、TLS 主机名校验、`catoned` 配置加载/启动/SIGTERM 停止冒烟测试；安装/卸载脚本通过 `bash -n`，但尚未在真实 Ubuntu 24.04 主机执行。生成配置阻止私网/特殊目标，但 `allowed_target_cidrs: []` 仍允许一般公网目标，不构成白名单。卸载默认保留配置和凭据。脚本不自动修改防火墙，CATONE 监听使用 QUIC/UDP，部署者须自行放行并复核 UDP 端口；详见[部署指南](server-deployment.md)。
- Windows GUI 客户端未实现。
- 需评审并冻结协议，再进行独立安全审计。
- 需完成真实远端证书、认证、ACL/DNS rebinding、异常断连、资源、公网 IPv4/IPv6、性能和移动网络测试。
- 需在真机/模拟器使用真实服务端配置完成 VPN/TUN、socket protect、凭据、生命周期、网络切换及 TCP/UDP/DNS 验收；当前仅完成源码接线和构建/编译验证。

详见[协议草案](../protocol/CATONE-Protocol-v1-draft.md)、[项目要求](project-requirements.md)和[协议快照说明](CATONE-protocol-snapshot-README.md)。
