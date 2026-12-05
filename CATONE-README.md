# CATONE（开发构建）

CATONE 是基于官方 FlClash v0.9.5 源码进行的独立开源衍生项目。本交付按当前范围仅更新客户端「关于」页项目资料和构建标识；保留 FlClash 原有界面结构、GPL-3.0 许可证及版权声明。它不是 FlClash 官方版本，也不代表原作者背书。

## 当前状态

- 上游基线：FlClash v0.9.5，提交 `deba70d80d2af509171f9c6465de9d14719f0399`。
- Mihomo 内核：1.10.0，源码子模块固定于 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`；本次未修改 Mihomo 源码。
- CATONE Protocol：尚未实现或集成，不应当作可用传输协议。
- CATONE 项目主页/公开仓库：尚未发布。
- Android 包：本次构建目标为 ARM64。Debug APK 使用测试签名及 `.dev` 应用 ID，不是正式发布签名。

## Android ARM64 构建

需要 Flutter 3.50.0 / Dart 3.14、JDK 21 和 Android SDK。设置 SDK 路径并构建：

```bash
export ANDROID_HOME="$HOME/Android/Sdk"
export ANDROID_SDK_ROOT="$ANDROID_HOME"
flutter pub get
flutter build apk --debug --target-platform android-arm64
```

输出通常位于 `build/app/outputs/flutter-apk/app-debug.apk`。本项目继承上游的 Debug 配置，应用 ID 为 `com.follow.clash.dev`。若需正式发布或覆盖由不同密钥签名的既有安装，必须先由项目方提供正确的正式签名密钥与凭据，再按上游 `android/app/build.gradle.kts` 的签名配置构建；不要把 Debug 签名当作正式身份。

## 测试报告

本次完整测试结果、唯一失败用例、APK 校验信息及设备测试限制，见 [CATONE-TEST-REPORT.md](CATONE-TEST-REPORT.md)。

## 许可证

项目依据 GPL-3.0 分发。请一并保留仓库中的 `LICENSE`、FlClash 原始版权信息及本项目修改说明；分发修改版本时履行 GPL-3.0 的适用义务。
