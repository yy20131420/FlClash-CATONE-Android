# FlClash CATONE android 0.9.7 非正式测试版源码

此归档是 android 平台的独立源码快照，不是稳定版或正式发行版。

- 平台版本/构建号：0.9.7 / 2026120506
- FlClash 上游基线：v0.9.5，commit `deba70d80d2af509171f9c6465de9d14719f0399`
- Mihomo 子模块：`fea29264f541cba170bb8b7dda84697aa1dbcc3b`，源码未修改
- 项目仓库：<https://github.com/yy20131420/FlClash-CATONE-Android>
- Protocol 仓库：<https://github.com/yy20131420/CATONE-Protocol>

## 构建

需安装 Flutter 3.50.0+、Go 1.27.0+ 及当前平台要求的原生工具链。

```sh
flutter pub get
flutter build apk --debug --target-platform android-arm64 --build-name 0.9.7 --build-number 2026120506 --no-pub
```

提供 Android ARM64 Debug 测试 APK 的对应源码；源码包本身不包含 APK。需配置 Android SDK/NDK。

```.git` 历史、机器专属 `android/local.properties`、Flutter/CMake/Gradle/Cargo 构建目录、缓存与可执行二进制均不包含在本源码包中。`docs/legal/`、根目录 GPL-3.0、CATONE notice 与第三方许可清单保留；完整法律/许可证/测试资料另有独立资料包。分包不改变许可证义务。CATONE 是 FlClash 衍生项目，并非 FlClash 官方版，不表示原作者背书。
