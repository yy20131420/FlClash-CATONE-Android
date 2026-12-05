# FlClash CATONE v0.9.6 About 与显示名变更记录

- 上游基线：FlClash v0.9.5，提交 `deba70d80d2af509171f9c6465de9d14719f0399`；Mihomo 固定提交 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`，本轮未修改 Mihomo。
- About 保留并明确展示 FlClash 原作者 chen08209、上游项目 FlClash、上游版本 v0.9.5、GPL-3.0 与第三方许可证提示；不暗示 FlClash 或原作者为 CATONE 背书。About 动态显示 CATONE 版本/构建类型与 Android 接入和未验收边界。
- 应用可见名称统一为 `FlClash CATONE`；内部 `appName = 'FlClash'` 保持不变，避免影响现有存储路径、协议与配置兼容。Android label、Flutter 标题、托盘/启动显示名、错误标题及 macOS/Linux/Windows 桌面窗口/打包显示名已更新；本轮仅构建 Android APK，桌面产物未构建验收。
- CATONE Protocol 为独立 Go `0.1-draft` client/server；Android 源码已接入 GoMobile、`VpnService.protect(fd)`、TUN FD bridge 与 Keystore AES-GCM 配置存储。普通 FlClash 配置仍走 Mihomo；CATONE 导入/隧道目前仅支持 Android。协议未冻结、未独立审计。

独立 APK：`dist/FlClash-CATONE-v0.9.6-安卓ARM64调试版-20261205-04.apk`。包名 `com.follow.clash.dev`、显示名 `FlClash CATONE`、版本 `0.9.6`、构建号 `2026120504`；ARM64 Debug 构建与 V2 签名/元数据核验通过。SHA-256：`705971cd69dea8e35c6028333f97b42d80bab77190c8e2dfa756284aa9c52dc4`。此 APK 单独交付，不放进源码/文档 ZIP；不是生产签名版本，也没有真机、模拟器或真实服务端连接验收。

本轮 Go `go test ./...`、`go test -race ./... -count=1`、`go vet ./...`、`go mod verify` 均通过；Flutter analyze 无问题，About 专项 24 项通过。全量 Flutter 测试按用户要求在执行中断开，没有有效最终汇总；详细状态见 `CATONE-TEST-REPORT.md`。
