# CATONE 关于页重写记录

## 本次构建

- 基线：官方 FlClash `v0.9.5`，提交 `deba70d80d2af509171f9c6465de9d14719f0399`。
- Mihomo 内核：源码常量版本 `1.10.0`；固定子模块提交 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`。
- 本次修改仅涉及 CATONE「关于」页资料、此页的回归测试和应用构建号；其他页面布局、FlClash 上游源代码与 Mihomo 源码均未改。
- CATONE 项目仓库/主页目前尚未发布。GitHub 个人主页按项目提供的账号显示；公开仓库 API 检查未发现 CATONE 仓库，因此客户端不会把个人主页伪称为项目仓库。
- CATONE 自研协议引擎尚未集成，协议版本未定义；「关于」页明确标记为未实现，不将设计目标或名称冒充为可用功能。
- 「关于」页保留 FlClash 的作者/来源/Release 链接、GPL-3.0 声明及原贡献者，并可查看 Flutter 运行时登记的第三方许可证文本。

## 版本与签名

应用源版本仍以 FlClash `0.9.5` 为基线；本次构建号更新为 `2026120501`。当前干净官方源码没有 CATONE 正式发布签名密钥，本次可交付 APK 若构建成功，将采用 Android 测试签名，并且只作为可安装测试构建，不代表正式发行或可覆盖安装旧签名版本。旧目录中的 APK 和测试密钥未复用。

正式发布或覆盖升级需要项目方提供并确认正式签名密钥及相关凭据。未经授权不会发布到公开仓库。

## 许可证

FlClash 的 GPL-3.0 `LICENSE` 与原版权信息保留。分发本修改版本时，应一并提供对应完整源码并履行 GPL-3.0 的适用要求。

## 核验来源

- FlClash 官方 v0.9.5 标签/项目：<https://github.com/chen08209/FlClash/tree/v0.9.5>；本地 Git 标签指向 `deba70d80d2af509171f9c6465de9d14719f0399`。
- Mihomo 版本常量（锁定子模块提交）：<https://github.com/chen08209/Clash.Meta/blob/fea29264f541cba170bb8b7dda84697aa1dbcc3b/constant/version.go>。
- CATONE 项目方提供的 GitHub 账号公开仓库列表：<https://api.github.com/users/yy20131420/repos?per_page=100>；本次核验响应为空列表，因此不声称存在公开 CATONE 仓库。
- GitHub SSH 主机指纹：<https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints>；首次 SSH 提示中的 Ed25519 指纹与该官方文档公布值相符。子模块最终通过 GitHub HTTPS 拉取。
