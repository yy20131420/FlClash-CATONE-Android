# FlClash CATONE v0.9.6 源码与交付包说明

本文是本次交付文件的中文范围说明。APK 二进制单独交付，不放进总 ZIP；Android 客户端源码包与 CATONE Protocol 源码包彼此独立。总 ZIP 仅汇总源码包、许可证、法律文本、测试报告、交付清单和校验资料。

| 文件 | 内容与用途 |
|---|---|
| `FlClash-CATONE-v0.9.6-安卓ARM64调试版-20261205-04.apk` | 独立交付的 ARM64 Android Debug 测试 APK；不是生产签名版本。 |
| `FlClash-CATONE-v0.9.6-Android客户端源码-20261205.tar.gz` | 完整 Flutter/Android/桌面客户端工作树快照，含 CATONE Android 接入源码、构建与项目文档、上游/第三方许可证；排除 `.git`、`dist/`、编译输出、缓存和机器专属 `android/local.properties`。 |
| `FlClash-CATONE-v0.1-draft-协议源码-20261205.zip` | 独立的 CATONE Protocol 草案 Go wire/client/server 源码、测试、服务端部署/安全文档与所需许可证；不含 FlClash Flutter UI/客户端工程。 |
| `FlClash-CATONE-v0.9.6-许可证与致谢-20261205.zip` | GPL-3.0 正文、CATONE 许可状态、FlClash/Mihomo/插件版权与致谢、仓库现有第三方许可证文本。 |
| `FlClash-CATONE-v0.9.6-Git历史归档-20261205.zip` | 既有主仓库及 Mihomo、prism_ui Git bundles；记录的主仓库头为 `43eb78cbe6f20eb2adc9bd19dbf3019d114a7cb2`，所以不包含本次 v0.9.6 工作树改动。源码快照才是本轮准确代码状态。 |
| `FlClash-CATONE-v0.9.6-源码协议与文档交付包-20261205.zip` | 汇总上述两个独立源码包、许可证/历史归档和法律/测试/校验文档；**明确不含 APK 文件本身**。 |

总 ZIP 中每份独立法律文件、报告和索引都使用带中文内容说明的文件名。具体构建信息、测试结果和 SHA-256 值见同包中的测试报告、交付清单和校验清单。客户端及协议源码仅按归档组织分包，不另行授予许可证：本分发快照中的 CATONE 自有代码与 FlClash 衍生代码按根目录 GPL-3.0 提供，第三方组件依其各自许可证。

Mihomo 源码未修改。CATONE Protocol 仍为 `0.1-draft`，未冻结且未独立审计。源码测试和 APK 构建/元数据验证不等于真机/模拟器 VPN/TUN 或真实服务器连接验收。项目未公开发布，也不代表 FlClash 上游作者背书。
