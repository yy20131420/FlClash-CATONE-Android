# CATONE 法律与项目说明 / Legal and Project Notice

> **非法律意见 / Not legal advice**
>
> 本文件是项目资料与风险提示，不构成法律意见、律师意见、合规认证、隐私认证或任何司法辖区的正式法律审查。软件、网络服务、加密技术、代理/VPN 使用以及数据处理可能受不同国家或地区的强制性规则约束；使用者应根据所在地和实际用途自行咨询合格的专业人士。\
> This document is project information and a risk notice. It is not legal advice, legal counsel, a compliance certification, a privacy certification, or a formal legal review in any jurisdiction. Software, network services, cryptography, proxy/VPN use, and data processing may be subject to mandatory rules that differ by country or region; users should obtain advice from a qualified professional for their circumstances.

## 1. 项目用途 / Project purpose

本分发快照的客户端显示名为 FlClash CATONE，CATONE 应用版本为 `0.9.6`，上游 FlClash 源码基线为 `v0.9.5`。CATONE 是基于该源码进行二次开发的独立开源衍生项目。仓库保留 FlClash 应用和 Mihomo 路径，并另含 CATONE Protocol `0.1-draft` 的独立 Go 客户端/服务端原型；Android CATONE 接入使用 GoMobile、`VpnService` TUN、受保护的 QUIC socket 与 Keystore 加密配置。普通 FlClash 配置仍使用 Mihomo。CATONE 协议尚未冻结或独立审计，且没有真机或真实服务器连接验收；此说明不构成功能或连接保证。CATONE 不是 FlClash 官方版本，也不代表 FlClash 原作者背书。

This distribution is displayed as FlClash CATONE, CATONE application version `0.9.6`, based on the upstream FlClash source baseline `v0.9.5`. CATONE is an independent open-source derivative of that source. The repository retains the FlClash app and Mihomo path and separately contains an independent Go client/server prototype for CATONE Protocol `0.1-draft`; the Android CATONE path is integrated through GoMobile, `VpnService` TUN, a protected QUIC socket, and Keystore-encrypted profile storage. Ordinary FlClash profiles still use Mihomo. The protocol is not frozen or independently audited, and no real device or server connection has been validated; this notice is not a feature or connectivity guarantee. CATONE is not an official FlClash version and does not imply endorsement by the original FlClash authors.

## 2. 公益开源定位 / Public-interest open-source positioning

项目以公益、开源、无广告的软件工程和研究/个人使用为定位，不承诺提供网络接入、代理节点、订阅、带宽、存储、客服或持续运营服务。代码和构建产物的可用性、来源、签名、更新渠道和第三方服务均可能变化。GPL-3.0 许可授予的权利与项目的公益定位是两件不同的事；GPL-3.0 不等于项目方对任何特定用途、地区或服务作出许可或保证。

The project is positioned as public-interest, open-source, and ad-free software for engineering, research, and personal use. It does not promise to provide Internet access, proxy nodes, subscriptions, bandwidth, storage, customer support, or an ongoing service. Code, builds, signatures, update channels, and third-party services may change. The rights granted by GPL-3.0 are distinct from the project's public-interest positioning; GPL-3.0 is not a permission or guarantee by the project for any particular use, location, or service.

## 3. 适用当地法 / Applicable local law

使用者负责判断下载、安装、修改、分发、运行代理/VPN、绕过网络限制、检查或解密流量、处理第三方数据以及访问特定网站或服务在所在地是否合法。若当地强制性法律不能排除或限制本项目的某项免责声明或责任限制，则以该法律的强制性范围为准；本文件不试图排除不可依法排除的权利。

Users are responsible for determining whether downloading, installing, modifying, distributing, or running a proxy/VPN, bypassing network restrictions, inspecting or decrypting traffic, processing third-party data, or accessing a particular website or service is lawful where they are located. If mandatory local law prevents or limits a disclaimer or limitation in this document, that mandatory law controls to the extent required; this document does not attempt to exclude rights that cannot lawfully be excluded.

## 4. 第三方组件与许可证 / Third-party components and licenses

根目录 `LICENSE` 保留并继续作为本项目的 GPL-3.0 许可证文本；根 FlClash 许可证仍是上游 GPL-3.0 许可，CATONE 不以本文件替代、缩减或重新许可它。项目包含或引用 Flutter/Dart 包、Go 依赖、Rust/Android 平台组件、Mihomo（`core/Clash.Meta`）以及 `prism_ui` 等第三方或上游代码。具体版本、来源、许可证和适用条件应以源代码、各组件目录中的许可文件、`pubspec.yaml`、`core/go.mod`、子模块及发行包附带的许可证清单为准；依赖可能带有不同的 GPL、LGPL、MIT、BSD、Apache、CC0 或其他许可，不能仅凭本文件推定所有组件采用同一许可证。

根目录 `assets/images/services/LICENSE.md` 记载，YouTube、OpenAI、Google、GitHub、Gemini、Netflix、Prime Video、Spotify、TikTok、Discord 和 bilibili 图标来自 Simple Icons 13.0.0，按 CC0 1.0 Universal 说明使用；其中 Claude 图形和 Disney+ 中性播放/加号图形按该文件的说明处理，品牌名称和商标属于各自权利人。第三方商标不表示项目与其存在赞助、授权或背书关系。

The root `LICENSE` remains the GPL-3.0 license text for this project. The root FlClash license remains the upstream GPL-3.0 license; this document does not replace, narrow, or relicense it. The project contains or references third-party and upstream code including Flutter/Dart packages, Go dependencies, Rust/Android platform components, Mihomo (`core/Clash.Meta`), and `prism_ui`. The exact versions, origins, licenses, and conditions must be checked in the source tree, component license files, `pubspec.yaml`, `core/go.mod`, submodules, and license notices distributed with a build. Dependencies may use different GPL, LGPL, MIT, BSD, Apache, CC0, or other licenses; this document does not imply that every component has one common license.

`assets/images/services/LICENSE.md` states that the YouTube, OpenAI, Google, GitHub, Gemini, Netflix, Prime Video, Spotify, TikTok, Discord, and bilibili icons come from Simple Icons 13.0.0 and are identified there as CC0 1.0 Universal; the Claude graphic and the neutral play-plus graphic used for the Disney+ entry are described separately in that notice. Brand names and marks belong to their respective owners. Third-party marks do not imply sponsorship, authorization, or endorsement.

## 5. 数据保护 / Data protection

CATONE 的数据处理取决于用户导入的配置、启用的功能、平台、构建版本以及用户选择的远端。应用会在本地保存应用设置、配置/配置文件和相关状态，并在界面中处理连接、请求、DNS 查询、流量和核心日志等运行数据；这些内容可能包含地址、域名、请求元数据、订阅地址、凭据或用户主动导入的内容。详情见 [PRIVACY.md](PRIVACY.md)。

使用者应在输入、导出、备份、分享或提交问题前检查个人数据、Cookie、令牌、密码、配置密钥和第三方数据；对于自己无权处理的数据，应取得必要授权。数据保护义务可能由当地隐私法、合同、雇佣规则、学校/组织规则、网络运营商或订阅服务条款决定。本项目不在此声明任何正式隐私合规状态。

CATONE's data handling depends on imported configurations, enabled features, platform, build, and user-selected remote services. The application stores application settings, configurations/profiles, and related state locally, and handles runtime connection, request, DNS-query, traffic, and core-log data in the UI; such data may contain addresses, domains, request metadata, subscription URLs, credentials, or user-supplied content. See [PRIVACY.md](PRIVACY.md) for details.

Users should inspect personal data, cookies, tokens, passwords, configuration secrets, and third-party data before entering, exporting, backing up, sharing, or submitting them. Necessary authorization should be obtained for data the user does not have the right to process. Data-protection obligations may arise from local privacy law, contracts, employment or school rules, organizational policies, network operators, or subscription terms. This project makes no formal privacy-compliance claim here.

## 6. 第三方服务 / Third-party services

应用本身不提供节点或订阅。用户输入或配置的订阅地址、代理服务器、DNS、WebDAV、规则/资源地址、测速地址、服务检测地址及其他远端，可能由独立第三方运营；其可用性、日志、隐私政策、保留期限、所在地和法律响应由相应运营者决定。通过代理、VPN、DNS、远程配置或服务检测产生的网络请求，可能被用户的网络提供商、代理/节点运营者、DNS 提供商、目标站点及其他中间方观察、记录或处理。

The application does not provide nodes or subscriptions. Subscription URLs, proxy servers, DNS servers, WebDAV endpoints, rule/resource URLs, delay-test URLs, service-detection URLs, and other remotes entered or configured by a user may be operated by independent third parties. Their availability, logging, retention, location, and legal responses are controlled by those operators. Network requests made through a proxy, VPN, DNS, remote configuration, or service check may be observable, recorded, or processed by the user's network provider, proxy/node operator, DNS provider, destination site, and other intermediaries.

## 7. 版本与变更 / Version changes

版本、构建号、上游基线、子模块提交和功能可能变化。当前项目资料记录的基线为 FlClash v0.9.5（提交 `deba70d80d2af509171f9c6465de9d14719f0399`），Mihomo 子模块为 `fea29264f541cba170bb8b7dda84697aa1dbcc3b`；这些信息不是未来版本承诺。每个版本应结合 `CHANGELOG.md`、项目 README、Git 历史、依赖清单和对应构建包重新核对。本文件也可能随源码和平台行为更新，不构成永久合同承诺。

Versions, build numbers, upstream bases, submodule commits, and features may change. The current project notes identify FlClash v0.9.5 (commit `deba70d80d2af509171f9c6465de9d14719f0399`) and the Mihomo submodule commit `fea29264f541cba170bb8b7dda84697aa1dbcc3b`; these are not promises about future releases. Each release should be checked against `CHANGELOG.md`, project READMEs, Git history, dependency manifests, and the corresponding build. This document may also change with the source and platform behavior and is not a permanent contractual promise.

## 8. 事实来源 / Factual basis

本文件的主要依据包括：根目录 `LICENSE`、`CATONE-README.md`、`CATONE-SOURCE-PACKAGE.md`、`CATONE-ABOUT-CHANGELOG.md`、`README.md`/`README_zh_CN.md`、`pubspec.yaml`、`core/go.mod`、`.gitmodules`、`android/app/src/main/AndroidManifest.xml`、`core/` 与 `lib/` 源码，以及 `assets/images/services/LICENSE.md`。上游公开代码入口包括 [FlClash](https://github.com/chen08209/FlClash)、[FlClash v0.9.5](https://github.com/chen08209/FlClash/tree/v0.9.5)、[Mihomo/Clash.Meta](https://github.com/chen08209/Clash.Meta) 和 [Simple Icons](https://github.com/simple-icons/simple-icons/tree/13.0.0/icons)。平台、构建变体、运行时和第三方服务可能导致实际行为不同；应以实际版本源码和设备行为为准。

The primary factual basis for this document is the root `LICENSE`, `CATONE-README.md`, `CATONE-SOURCE-PACKAGE.md`, `CATONE-ABOUT-CHANGELOG.md`, `README.md`/`README_zh_CN.md`, `pubspec.yaml`, `core/go.mod`, `.gitmodules`, `android/app/src/main/AndroidManifest.xml`, the `core/` and `lib/` source, and `assets/images/services/LICENSE.md`. Upstream public code entry points include [FlClash](https://github.com/chen08209/FlClash), [FlClash v0.9.5](https://github.com/chen08209/FlClash/tree/v0.9.5), [Mihomo/Clash.Meta](https://github.com/chen08209/Clash.Meta), and [Simple Icons](https://github.com/simple-icons/simple-icons/tree/13.0.0/icons). Platform, build, runtime, and third-party-service differences may change actual behavior; the applicable source and device behavior should control.
