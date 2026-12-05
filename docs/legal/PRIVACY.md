# FlClash CATONE v0.9.6 隐私政策（测试快照）/ Privacy Policy (Test Snapshot)

> **当前源码范围的政策草案；不是法律意见或隐私合规认证 / Draft policy for the current source snapshot; not legal advice or a privacy-compliance certification**
>
> 本政策草案根据当前工作树中可检查的源码和项目资料编写，不能替代适用法律要求、第三方服务条款、平台隐私说明或专业法律意见。构建变体、后续提交、打包渠道、操作系统、用户配置和第三方服务可能改变实际行为；分发者和用户应检查所使用版本的完整源码与运行时行为。\
> This draft policy is based on inspectable source and project materials in the current working tree. It does not replace applicable legal requirements, third-party terms, platform privacy notices, or professional legal advice. Build variants, later commits, distribution channels, operating systems, user configuration, and third-party services may change actual behavior; distributors and users should inspect the complete source and runtime behavior of the version they use.

## 中文

### 1. 适用范围与基本结论

FlClash CATONE v0.9.6 是基于 FlClash v0.9.5 的独立开源衍生项目。当前源码包含原 FlClash Flutter/Dart App、普通 FlClash profile 的 Mihomo 路径，以及供 Android 使用的 CATONE GoMobile client。Android CATONE profile 在本机以 Android Keystore AES-GCM 加密存储，启用 CATONE VPN 时相应流量由本机 CATONE TUN 路径转发；该集成尚无真机或真实 server 连接验收。本政策描述可检查的源代码范围，不承诺所有未来版本或第三方重新打包版本具有相同的数据流。

FlClash CATONE v0.9.6 is an independent open-source derivative based on FlClash v0.9.5. The source tree contains the original FlClash Flutter/Dart app, the Mihomo path for ordinary FlClash profiles, and a CATONE GoMobile client for Android. Android CATONE profiles are stored locally with Android Keystore AES-GCM encryption; when CATONE VPN is enabled, applicable traffic is forwarded through the local CATONE TUN path. This integration has not been validated on a real device or against a real server. This policy describes the inspectable source scope and does not promise identical data flows for future or third-party repackaged builds.

**当前源码中未发现 CATONE 客户端自动遥测实现。** 在当前工作树检索到的依赖和源码中，没有发现 Firebase Analytics、Sentry、Bugsnag、Mixpanel、Amplitude 等自动分析/崩溃上报集成；上游 `CHANGELOG.md` 的历史条目还记录 Android “No more Firebase analytics or crash reporting”。这不是“绝不会收集任何数据”的保证，也不是对未知发行版、操作系统、应用商店 SDK、浏览器/网络、系统诊断或用户主动发送内容的保证。请以实际安装包的完整依赖、权限、平台设置、网络行为和源码为准。

**No automatic telemetry implementation for the CATONE client was identified in the current source tree.** The inspected source and dependency declarations did not identify integrations such as Firebase Analytics, Sentry, Bugsnag, Mixpanel, or Amplitude for automatic analytics/crash reporting; the upstream `CHANGELOG.md` also contains a historical entry stating “No more Firebase analytics or crash reporting” for Android. This is not a promise that no data can ever be collected, and it is not a guarantee about unknown repackaged builds, operating systems, app-store SDKs, browsers/networks, system diagnostics, or content a user sends. Check the exact installed build, complete dependencies, permissions, platform settings, network behavior, and source.

### 2. 本地保存、偏好、配置文件与上游继承行为

源码通过 `shared_preferences`、`AtomicFilePreferencesStore`、应用路径和本地数据库保存应用设置、配置状态、当前配置/配置文件及相关运行状态；启动代码会读取和迁移偏好，读取配置文件/配置记录，并恢复或更新状态。用户可以导入配置链接、文件、二维码或订阅；应用代码包含配置/资源自动更新路径（例如启动时和定时任务中更新 profiles/resources/MITM modules）。配置可能包含服务器地址、域名、规则、订阅 URL、用户名、密码、令牌、私钥、证书或用户主动写入的其他内容。

这些 app logging、preferences、profile、subscription 和核心运行行为主要是 FlClash/Mihomo 上游架构或其现有实现的继承部分；本项目不应被理解为重新审计了上游每一个版本、每个平台或每一种打包渠道。用户应查看本仓库对应源码、上游 [FlClash](https://github.com/chen08209/FlClash) / [v0.9.5](https://github.com/chen08209/FlClash/tree/v0.9.5)、[Mihomo/Clash.Meta](https://github.com/chen08209/Clash.Meta) 及实际发行版，确认本地文件位置、权限、日志级别、缓存、备份和订阅更新行为。

The source uses `shared_preferences`, `AtomicFilePreferencesStore`, application paths, and a local database to store application settings, configuration state, current profiles/configurations, and related runtime state. Startup code reads and migrates preferences, reads configuration/profile records, and restores or updates state. Users can import configurations from links, files, QR codes, or subscriptions; application code contains automatic update paths for profiles/resources/MITM modules, including startup and timer-driven updates. Configurations may contain server addresses, domains, rules, subscription URLs, usernames, passwords, tokens, private keys, certificates, or other user-supplied content.

These app-logging, preference, profile, subscription, and core-runtime behaviors are substantially inherited from the FlClash/Mihomo upstream architecture or existing implementation. This project should not be read as a re-audit of every upstream version, platform, or packaging channel. Users should inspect the corresponding source, upstream [FlClash](https://github.com/chen08209/FlClash) / [v0.9.5](https://github.com/chen08209/FlClash/tree/v0.9.5), [Mihomo/Clash.Meta](https://github.com/chen08209/Clash.Meta), and the actual distribution to confirm local file locations, permissions, log levels, caches, backups, and subscription-update behavior.

### 3. 应用内运行数据与日志

当前代码会在应用内维护有限长度的连接/请求、日志、流量和 DNS 查询视图，并从 Mihomo 核心接收请求、失败请求、DNS 查询、测速/延迟、提供方加载和日志事件。源码注释和实现表明，部分事件仅在存在事件监听器时发送给 UI；这表示运行时展示/内存处理路径，不等于自动上传到项目方。应用内日志、核心日志、平台日志、调试标准错误输出（例如 `FLCLASH_CORE_DEBUG`）以及系统崩溃/诊断日志的保存位置和寿命取决于平台、构建和用户设置。

不要把当前“未发现自动遥测”误读为“日志绝不包含敏感信息”：连接、DNS、请求、错误堆栈、URL、配置、凭据或流量检查内容可能因用户配置和功能而出现在内存、界面、文件、系统日志、导出文件或用户主动提交的报告中。分享日志、导出 HTTP 内容或提交 issue 前请脱敏。

The current code maintains bounded in-app views for connections/requests, logs, traffic, and DNS queries, and receives request, failed-request, DNS-query, delay-test, provider-load, and log events from the Mihomo core. The source indicates that some events are sent to the UI only when an event listener exists; this describes an in-app/runtime and memory path, not automatic upload to the project. App logs, core logs, platform logs, debug stderr output (for example, `FLCLASH_CORE_DEBUG`), and operating-system crash/diagnostic logs may have platform-, build-, and user-setting-dependent locations and retention.

Do not interpret “no automatic telemetry was identified” as “logs can never contain sensitive information.” Connections, DNS, requests, error stacks, URLs, configurations, credentials, or traffic-inspection content may appear in memory, the UI, files, system logs, exports, or user-submitted reports depending on configuration and enabled features. Redact data before sharing logs, exporting HTTP content, or filing an issue.

### 4. 网络端点、流量与远端可见性

应用会访问用户配置的订阅/配置、代理节点、DNS、规则和资源地址，也包含服务检测、测速、远程图标或其他功能相关的网络端点。代码中还存在默认延迟测试 URL 和多个服务检测 URL；端点集合可能随版本变化。网络端点以及通过它们传输的流量，对相应的 DNS 提供方、网络接入商、代理/节点运营者、订阅提供方、目标网站、托管方和其他中间方可能可见。代理或加密协议不保证端到端匿名，也不保证节点看不到连接元数据；目标服务仍可能看到来自出口的请求和其自身可识别信息。

CATONE 项目方不控制用户配置的远端，也通常不会代表用户接收这些远端的内容。第三方如何记录、保留、跨境传输或响应法律请求，由其自己的政策和所在地决定。

The application can access user-configured subscription/configuration, proxy-node, DNS, rule, and resource URLs, and includes network endpoints for service checks, delay tests, remote icons, or other features. The source also contains a default delay-test URL and multiple service-detection URLs; the set of endpoints may change by version. Endpoints and traffic sent through them may be visible to the relevant DNS provider, Internet/network access provider, proxy/node operator, subscription provider, destination site, host, and other intermediaries. A proxy or encrypted protocol does not guarantee end-to-end anonymity or prevent a node from seeing connection metadata; destination services may still see requests and identifying information available to them.

The CATONE project does not control user-configured remotes and generally does not receive their content on a user's behalf. How third parties log, retain, transfer across borders, or respond to legal requests is governed by their own policies and location.

### 5. Android VPN、系统 DNS 与本地证书

Android manifest 声明了互联网、网络状态、前台服务、位置/后台位置、查询已安装应用、通知、改变网络状态、本地网络及相关安装/电池优化等权限；实际是否使用、系统是否授予以及不同 Android 版本的行为可能不同。Android VPN 服务和 Go TUN 核心可以接管设备流量、设置路由并处理 DNS 劫持/解析；这意味着启用 VPN/TUN 时，经过该通道的流量会被本机应用和所选代理/节点路径处理。应用不能保证所有应用都遵守 VPN、用户证书或系统网络设置。

代码包含 MITM/HTTPS 解密相关 UI、生成/导出/安装本地证书和可选的服务器证书校验跳过逻辑。安装本地 CA 或启用流量解密会提高敏感信息暴露风险；拥有私钥的人员可能解密相应流量。源码本身提示 Android 上通常只有信任用户证书的应用（多为浏览器）会被解密，具体还受应用证书固定、系统版本、root/模块、浏览器证书库及用户选择影响。`skip-cert-verify` 或类似设置会降低 TLS 身份验证安全性，不应在不理解风险时使用。

On Android, the manifest declares Internet, network-state, foreground-service, location/background-location, installed-app query, notification, network-change, local-network, and related installation/battery-optimization permissions; whether they are used or granted, and their effects, vary by Android version. The Android VPN service and Go TUN core can take over device traffic, set routes, and handle DNS hijacking/resolution. When VPN/TUN is enabled, traffic through that channel is handled by the local app and the selected proxy/node path. The application cannot guarantee that every app honors VPN, user-certificate, or system-network settings.

The source includes MITM/HTTPS inspection UI, generation/export/installation of a local certificate, and optional server-certificate-verification bypass logic. Installing a local CA or enabling traffic decryption increases exposure risk; anyone holding the private key may decrypt applicable traffic. The source notes that on Android, typically only applications trusting user certificates (often browsers) are decrypted; the result also depends on certificate pinning, OS version, root/modules, browser certificate stores, and user choices. `skip-cert-verify` or similar settings reduce TLS identity-verification security and should not be enabled without understanding the risk.

### 6. 崩溃、诊断与平台限制

当前源码有启动失败/恢复提示、错误日志、核心日志订阅和内存中的运行信息，但本文件不声称存在统一的自动崩溃上报、云端诊断或完整崩溃日志收集。操作系统、应用商店、设备厂商、调试构建、用户启用的日志/反馈功能或第三方重新打包者可能另行收集诊断数据。平台 API、权限、证书库、VPN 限制、后台限制、代理协议和远端实现都会影响实际行为；静态源码检查不能证明每台设备上的完整数据流。

The current source has startup-failure/recovery prompts, error logging, core-log subscriptions, and in-memory runtime information, but this notice does not claim a uniform automatic crash-reporting, cloud-diagnostics, or complete-crash-log collection system. Operating systems, app stores, device vendors, debug builds, user-enabled logging/feedback features, or third-party repackagers may collect diagnostics separately. Platform APIs, permissions, certificate stores, VPN restrictions, background limits, proxy protocols, and remote implementations affect actual behavior; static source inspection cannot prove the complete data flow on every device.

### 7. 用户控制与安全建议

用户可以通过不导入不可信配置、关闭不需要的自动更新/远端功能、删除本地配置/偏好/缓存、停止 VPN/TUN、清理日志、撤销/重新生成证书、移除系统/用户证书、保护订阅 URL 与密钥来降低风险。具体菜单、文件位置和删除效果随平台和版本而变；删除本地数据可能导致配置、凭据、日志或恢复信息丢失。使用前请备份并检查第三方服务政策。

Users can reduce risk by not importing untrusted configurations, disabling unneeded automatic-update/remote features, deleting local configurations/preferences/caches, stopping VPN/TUN, clearing logs, revoking or regenerating certificates, removing system/user certificates, and protecting subscription URLs and keys. Exact menus, file locations, and deletion effects vary by platform and version; deleting local data can remove configurations, credentials, logs, or recovery information. Back up first and review third-party service policies.

## 事实来源 / Factual basis

本说明主要基于当前工作树的 `CATONE-README.md`、`CATONE-ABOUT-CHANGELOG.md`、`README.md`/`README_zh_CN.md`、`pubspec.yaml`、`lib/main.dart`、`lib/application.dart`、`lib/bootstrap.dart`、偏好/数据库/配置相关 `lib/` 源码、`core/hooks.go`、`core/log.go`、`core/certificate.go`、`core/tun/tun.go`、`core/go.mod`、`android/app/src/main/AndroidManifest.xml`、Android service 源码及 `CHANGELOG.md`。本说明未进行运行时抓包、未审计操作系统或应用商店行为，也未审计每个第三方依赖的内部实现；“未发现”不等于对所有未来版本或重新打包版本的绝对否定。

This notice is primarily based on `CATONE-README.md`, `CATONE-ABOUT-CHANGELOG.md`, `README.md`/`README_zh_CN.md`, `pubspec.yaml`, `lib/main.dart`, `lib/application.dart`, `lib/bootstrap.dart`, preference/database/configuration-related `lib/` source, `core/hooks.go`, `core/log.go`, `core/certificate.go`, `core/tun/tun.go`, `core/go.mod`, `android/app/src/main/AndroidManifest.xml`, Android service source, and `CHANGELOG.md` in the current working tree. It did not perform runtime packet capture, audit operating-system or app-store behavior, or audit the internals of every dependency. “Not identified” is not an absolute statement about every future or repackaged build.
