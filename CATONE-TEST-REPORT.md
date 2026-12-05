# FlClash CATONE v0.9.6 测试与构建报告

## 结论

CATONE Protocol Go 测试、race、vet 和模块校验通过；Flutter 静态分析无问题，About/客户端显示名专项测试 24 项通过；ARM64 Debug APK 构建、版本/显示名元数据和 V2 签名核验通过。

按用户要求优先交付，Flutter 全量测试在运行中被手动停止，没有取得完整最终摘要；**不将全量测试记为通过**。没有 Android 真机/模拟器或真实 CATONE 服务端连接验收，因此也没有 VPN/TUN 运行、实际流量或远端连通验证。

## 测试记录

| 范围 | 本轮结果 |
|---|---|
| Go 模块完整性 | `go mod verify`：`all modules verified`。 |
| Go 测试 | `go test ./...`：通过。 |
| Go race 测试 | `go test -race ./... -count=1`：通过。 |
| Go 静态检查 | `go vet ./...`：通过，退出码 0。 |
| Flutter 静态分析 | `flutter analyze --no-pub`：`No issues found!`。 |
| About/客户端显示名专项 | `flutter test --no-pub test/widgets/uncovered_views_test.dart`：24 项全部通过，覆盖 CATONE/About、上游原作者/FlClash/GPL-3.0 致谢与 Android 接入说明。 |
| Flutter 全量测试 | 本轮全量重跑在 3:17 运行时被停止；中断前日志显示 3,869 项通过、8 项跳过，随后有测试进程清理错误；未得到有效最终汇总，因此**全量结果未完成/未知**。部分日志见 `FlClash-CATONE-v0.9.6-Flutter全量测试日志-20261205.log`。 |
| Android Gradle 单元测试 | 本轮未重跑 Gradle Core/Service 单元测试。此次 APK 构建成功只验证本构建所需的编译/打包链路，不替代这些单测。 |

## 独立 APK

APK 单独交付，**不包含在源码/文档总 ZIP 中**：`FlClash-CATONE-v0.9.6-安卓ARM64调试版-20261205-04.apk`，约 126 MiB。包名 `com.follow.clash.dev`，显示名 `FlClash CATONE`，版本 `0.9.6`，构建号 `2026120504`。`flutter build apk --debug --target-platform android-arm64 --no-pub` 构建成功；`aapt dump badging` 核验包名、显示名和版本；`apksigner verify --verbose` 显示 **V2 签名通过**。APK SHA-256：`705971cd69dea8e35c6028333f97b42d80bab77190c8e2dfa756284aa9c52dc4`，旁附 `.sha256` 校验文件。

APK 构建目标为 ARM64，内含 CATONE GoMobile 核心 `libclash.so` 为 ARM aarch64；APK 还带有部分 Flutter/插件依赖的其他 ABI 原生库。这是 Debug 签名测试包，不是生产签名版本。未安装到设备。

## 未验收边界

没有 Android 真机/模拟器或真实 CATONE 服务端配置。本轮未验证 VPN 权限弹窗、设备上的 `VpnService.protect(fd)` 运行行为、TUN 实际流量、远端 TLS/认证、DNS、IPv6、移动网络切换、异常断连、后台生命周期或撤销行为。成功构建只说明本次 APK 编译、打包和元数据/签名校验完成，不代表设备 VPN 已连通。

CATONE Protocol 仍为 `0.1-draft`，未冻结且未独立安全审计；未完成公网压力/弱网、安全模糊测试或生产部署验收。桌面平台显示名资源已更新，但本轮没有构建或验证桌面安装包。用户交付总 ZIP 汇总两份独立源码包、许可证和中文命名文档，不含 APK；源码/协议分包不改变 GPL-3.0 或第三方许可证义务。
