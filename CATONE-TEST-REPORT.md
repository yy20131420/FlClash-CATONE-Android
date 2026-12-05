# CATONE v0.9.5 About 页构建与测试报告

## 结果摘要

本次按补充要求仅更新「关于」页项目资料和 Android 构建号，未重做其他页面。CATONE Protocol 尚未实现或集成，不应视为可用功能。

- 官方基线：FlClash v0.9.5，提交 `deba70d80d2af509171f9c6465de9d14719f0399`。
- Mihomo 子模块锁定提交 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`，版本 1.10.0；本次未修改 Mihomo 源码。
- `flutter pub get` 成功；`flutter analyze --no-pub` 无问题；About 定向 widget 测试 24 项通过。
- 完整 Flutter 测试：5,469 项通过、9 项跳过、1 项失败。

## 全量测试失败项

唯一失败的是未修改的 `test/plugins/code_forge/caret_scroll_test.dart` 第 139 行用例“a long line far below the first screen widens the content once scrolled to”。断言期望滚动范围至少为 `1257.6`，实际为 `0.0`。展开式全量测试和单独重跑均复现；该文件不在本次变更列表中，失败也不涉及 About 页面。

`test/widgets/connections_view_test.dart` 的“a failed close still refreshes the list and raises nothing”用例会输出模拟关闭异常 `closed already`，但测试汇总并未将它列为失败项。全量测试唯一失败项是上述 CodeForge caret-scroll 用例。

## APK 验证

- 文件：`dist/CATONE-v0.9.5-arm64-debug-20261205.apk`
- 构建命令：`flutter build apk --debug --target-platform android-arm64`
- 应用 ID：`com.follow.clash.dev`
- 版本名：`0.9.5`；构建号：`2026120501`
- 签名：Android Debug 测试证书，`apksigner verify` 校验通过；不是 CATONE 正式发布签名。
- SHA-256：`174f68ff80f56e6f3cee94153d8152c85fef0d2430fd77f4b8758f69f4a15f88`

当前环境的 `adb devices -l` 未发现连接设备，故没有完成实体 Android 设备的安装或启动验证。该 APK 可作为 ARM64 测试构建安装；由于使用 Debug 证书和 `.dev` 包名，不代表正式发布包，也不保证覆盖由其他密钥签名的既有应用。

## 本次未完成的范围

本交付只涵盖 About 页资料、对应回归测试、构建号、源码快照和测试 APK。CATONE Protocol 客户端/服务端、双内核切换、协议安全审计、法律声明/免责声明/隐私政策及公开发布均未在本次实施；未测试或未实现的能力不作已完成声明。
