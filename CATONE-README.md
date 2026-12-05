# FlClash CATONE v0.9.6

**客户端显示名：** FlClash CATONE　·　**版本：** 0.9.6　·　**构建号：** 2026120504

CATONE 是基于官方 FlClash v0.9.5 源码进行二次开发的独立开源衍生项目。原作者 chen08209 与 FlClash 上游版权、许可证和致谢均予保留；CATONE 并非 FlClash 官方版本，也不代表原作者背书。项目尚未发布到公开仓库。

## 代码范围

- FlClash 客户端与 Mihomo 上游基线：FlClash v0.9.5，提交 `deba70d80d2af509171f9c6465de9d14719f0399`。
- Mihomo 子模块：固定在 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`；本轮未修改 Mihomo 源码。
- CATONE Protocol：独立 Go 客户端/服务端，协议版本 `0.1-draft`；实现 QUIC v1/TLS 1.3、`catone/1` 协商、禁用 0-RTT、token hash 认证、防重放缓存、TCP/UDP 转发和本机 SOCKS5 适配器。
- Android CATONE 路径已接入 GoMobile、`VpnService.protect(fd)`、现有 TUN FD bridge 与 Android Keystore AES-GCM 配置存储。普通 FlClash 配置仍由 Mihomo 处理。

协议仍处于草案阶段，未冻结、未独立安全审计；没有真机/模拟器或真实 CATONE 服务器连接验收。源码接线、编译或本地回环测试不能证明实际 VPN 流量、公网连通、抗干扰或生产安全性。

## 分开的交付包

- [源码、协议与文档汇总 ZIP](dist/FlClash-CATONE-v0.9.6-源码协议与文档交付包-20261205.zip)：包含独立客户端源码包、协议源码包、许可证/致谢、法律文件、报告与校验资料；明确不含 APK。
- [独立 APK 文件](dist/FlClash-CATONE-v0.9.6-安卓ARM64调试版-20261205-04.apk)与[Android 客户端源码包](dist/FlClash-CATONE-v0.9.6-Android客户端源码-20261205.tar.gz)分别交付。
- [CATONE Protocol 协议源码包](dist/FlClash-CATONE-v0.1-draft-协议源码-20261205.zip)单独包含 wire/client/server 原型、测试、部署/安全文档及许可证；它不含 Flutter UI/Android app 工程。
- [许可证与致谢包](dist/FlClash-CATONE-v0.9.6-许可证与致谢-20261205.zip)收录 GPL-3.0 正文、FlClash/Mihomo/插件许可证及第三方声明；[Git 历史归档](dist/FlClash-CATONE-v0.9.6-Git历史归档-20261205.zip)保留既有可验证 bundles。主仓库历史截至 CATONE v0.9.5 工作分支，本轮 v0.9.6 工作树变更不在历史包中。
- 许可证与客户端代码分包只是一种归档组织形式，不是另授许可证：本衍生分发快照中的 CATONE 自有客户端及协议代码同样按根目录 GPL-3.0 提供；上游与第三方组件仍以各自许可证为准。

所有独立交付文件均使用带中文内容说明的文件名。具体文件范围、测试结果和校验方式见[交付清单](dist/FlClash-CATONE-v0.9.6-交付清单-20261205.md)、[测试报告](dist/FlClash-CATONE-v0.9.6-测试报告-20261205.md)、[许可证状态](LICENSE-STATUS.md)与[源码包说明](CATONE-SOURCE-PACKAGE.md)。

## 免责声明、法律与隐私

独立撰写的双语[法律说明](docs/legal/LEGAL.md)、[完整免责声明](docs/legal/DISCLAIMER.md)和[隐私政策草案](docs/legal/PRIVACY.md)随源码与 ZIP 提供，也作为带中文说明的单独文件交付。它们不是法律意见或合规认证；用户仍须遵守所在地法律并保护订阅地址、密钥和配置。免责声明不排除适用法律不允许排除的责任。

## 构建与测试

Go 测试命令：

```bash
go test ./...
go test -race ./... -count=1
go vet ./...
```

Android APK 为 `com.follow.clash.dev` 的 ARM64 Debug 测试构建，使用 Debug 签名，不是生产签名。请查阅[本次测试报告](dist/FlClash-CATONE-v0.9.6-测试报告-20261205.md)，其中标明通过项、未完成的全量 Flutter 测试和设备/真实服务器未验收边界。

## 文档

- [协议草案](protocol/CATONE-Protocol-v1-draft.md) · [威胁模型](docs/security-threat-model.md)
- [构建指南](docs/building.md) · [服务端部署指南](docs/server-deployment.md) · [实施状态](docs/implementation-status.md)
- [第三方许可证清单](THIRD_PARTY_NOTICES.md) · [许可证状态](LICENSE-STATUS.md) · [About 变更记录](CATONE-ABOUT-CHANGELOG.md)
