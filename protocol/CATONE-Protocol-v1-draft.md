# CATONE Protocol v1 — 传输协议规范草案

**状态：** 0.1-draft，供第一阶段评审；已有部分实现与测试向量，但协议未冻结、未审计  
**用途：** CATONE Android 客户端与 CATONE Linux 服务端之间的传输协议。  
**核心原则：** 复用标准 QUIC/TLS；应用层只定义认证、会话控制、TCP 转发和 UDP association，不自创加密机制。

> 文中的 MUST/SHOULD 等关键词表示拟采用的规范性要求；此草案须在确认后冻结为 v1.0 实现规范。

## 1. 范围与传输底座

- **QUIC 版本：** RFC 9000 QUIC v1，UDP 承载。
- **TLS：** RFC 9001 所定义的 TLS 1.3 + QUIC 集成；使用经过审查的 QUIC 库实现。
- **ALPN：** `catone/1`。服务端/客户端都不支持共同 ALPN 时，握手失败；不得静默降级到未声明的协议。
- **UDP 能力：** 必须支持 RFC 9221 QUIC DATAGRAM；若握手没有协商 datagram 能力，v1 会话失败，不伪装支持 UDP。
- **TCP 能力：** 每条被代理 TCP 流映射到一条 QUIC 双向流。
- **0-RTT：** v1 客户端和服务端都禁用早期数据；认证和任何转发请求只可在完整 QUIC/TLS 握手及认证完成后发出。若未来启用 TLS 会话恢复，只允许临时 DHE 的 PSK 模式（`psk_dhe_ke`）；否则不得恢复会话。
- **安全证书：** 客户端验证服务端证书链、有效期和目标主机名。生产版本不得提供“忽略证书错误”选项。

QUIC 的可靠多路流与客户端迁移能力见 [RFC 9000](https://www.rfc-editor.org/rfc/rfc9000.html)；DATAGRAM 扩展不提供重传且不可分片，见 [RFC 9221](https://www.rfc-editor.org/rfc/rfc9221.html)。TLS 1.3 的 0-RTT 不具备与 1-RTT 相同的前向保密与跨连接重放保证，故 v1 关闭 0-RTT，见 [RFC 8446 §8](https://www.rfc-editor.org/rfc/rfc8446.html#section-8) 和 [RFC 9001 §5.6](https://www.rfc-editor.org/rfc/rfc9001.html#section-5.6)。

## 2. 版本与能力协商

### 2.1 主版本

- ALPN `catone/1` 标识 wire major version 1。
- 主版本不兼容变更必须发布新 ALPN（例如 `catone/2`），不能靠“尽量解析”或自动降级兼容。
- v1 `AUTH` 成功后，双方通过 `AUTH_OK` 确认能力位、并发上限、UDP payload 上限与超时参数。
- 未知控制帧属于协议错误；已协商的可选能力在无能力时不得使用。

### 2.2 建议的初始能力

`CAP_TCP=0x01`、`CAP_UDP_DATAGRAM=0x02`、`CAP_IPV6=0x04`。TCP 和 QUIC DATAGRAM 是 v1 必备能力；地址类型 IPv4/IPv6/domain 的具体开关可由服务端策略限制。保留位必须为 0。

## 3. 连接和认证时序

1. 客户端解析 CATONE server 地址并创建 UDP socket；Android 端先用 `VpnService.protect()` 排除该 socket 的 VPN 路由。
2. 客户端与 server 建立 QUIC v1 连接，验证服务器 TLS 1.3 证书和主机名，协商 `catone/1`，确认 RFC 9221 DATAGRAM 已启用。
3. 客户端打开第一个 client-initiated bidirectional stream，作为**控制流**；该流生命周期等于应用会话生命周期。
4. 客户端在控制流发送 `AUTH`。只有已完成 TLS 握手的会话可以发送此帧。
5. 服务端验证用户 ID、随机 token、账户状态及连接/速率限制，返回 `AUTH_OK` 或泛化的 `AUTH_ERR`。
6. `AUTH_OK` 后，客户端可为 TCP 连接打开独立 QUIC 双向流，并通过控制流建立/关闭 UDP association。
7. 底层 QUIC 连接关闭、控制流出错或认证撤销时，服务端关闭该会话下所有 stream、association 和目标 socket。

服务端在认证前必须应用连接数、握手超时和抗放大保护；认证失败错误不得区分“用户不存在”和“token 错误”，避免用户枚举。

## 4. 字节序与地址表示

除特别说明外，多字节整数使用网络字节序（big-endian）。

### 地址 `Address`

| 字段 | 大小 | 说明 |
|---|---:|---|
| `ATYP` | 1 byte | `0x01` IPv4；`0x02` IPv6；`0x03` 域名 |
| `ADDR` | 可变 | IPv4 为 4 字节；IPv6 为 16 字节；域名先 1-byte 长度（1–253），再编码为 IDNA A-label ASCII |
| `PORT` | 2 bytes | 目标端口，网络字节序；不得为 0 |

解析器必须拒绝长度不符、非法地址、未知 ATYP、无效域名、空域名或保留值。wire 层只接受合法 ASCII A-label；是否由上层在写入 wire 前提供 Unicode-to-IDNA 转换仍是 review item，当前 Go wire 实现不声称完成该转换。客户端保留服务端返回的错误码；域名由服务端解析时，必须对解析后的 IP 执行出站 ACL，避免 DNS rebinding 绕过限制。

## 5. 控制流帧格式

控制流和每个 TCP stream 的起始请求都使用以下应用层帧头：

| 字段 | 大小 | 说明 |
|---|---:|---|
| `LEN` | 4 bytes | 无符号 big-endian；后续 `TYPE + FLAGS + PAYLOAD` 总字节数，不包含自身 |
| `TYPE` | 1 byte | 帧类型 |
| `FLAGS` | 1 byte | v1 必须为 0；非零视为协议错误；未知 TYPE 也视为协议错误，不得跳过 |
| `PAYLOAD` | `LEN - 2` | 按帧类型解析 |

`LEN` 必须至少为 2。当前实现基线把控制帧最大值设为 64 KiB（含 `TYPE` 和 `FLAGS`），因此 `LEN=65536` 合法且必须等到完整 body 可用；超过上限或声明长度不匹配时立即终止对应 stream。该上限及其 transport 适配仍是 draft review item，不构成冻结后的性能承诺。不能根据未验证长度先行分配大内存。解析使用有界缓冲。

### 5.1 控制流帧

| TYPE | 名称 | 方向 | PAYLOAD |
|---:|---|---|---|
| `0x01` | `AUTH` | C→S | `auth_version:u16=1`、`user_id_len:u8 (1..64)`、`user_id:ASCII/UTF-8`、`token_len:u8=32`、`token[32]`、`client_nonce[16]` |
| `0x02` | `AUTH_OK` | S→C | `session_id[16]`、`protocol_minor:u16`、`capabilities:u32`、`max_streams:u16`、`max_udp_associations:u16`、`max_udp_payload:u16`、`idle_timeout_seconds:u16`、`heartbeat_seconds:u16` |
| `0x03` | `AUTH_ERR` | S→C | `error_code:u16`（对外只返回泛化认证失败） |
| `0x04` | `PING` | 双向 | `nonce[8]` |
| `0x05` | `PONG` | 双向 | 原样回显 `nonce[8]` |
| `0x06` | `UDP_ASSOC_OPEN` | C→S | `association_id:u32`（每会话唯一、不得重用）+ `Address` |
| `0x07` | `UDP_ASSOC_OK` | S→C | `association_id:u32` + `max_udp_payload:u16` |
| `0x08` | `UDP_ASSOC_CLOSE` | 双向 | `association_id:u32` + `reason:u16` |
| `0x09` | `ERROR` | 双向 | `scope:u8` + `association_id:u32`（无关联时 0）+ `error_code:u16`。本草案临时实现约定：`scope=0` 为 session、`1` 为 stream、`2` 为 UDP association；前两者 association_id 必须为 0，后者必须非 0；其他值拒绝。 |
| `0x0A` | `GOAWAY` | S→C | `reason:u16`；提示不再接收新流，已有流进入限时关闭 |

`AUTH` 必须是客户端控制流的第一个应用帧；重复认证为协议错误。服务端成功认证前不得处理任何转发帧。token 是随机 256-bit 凭据，不是用户密码；只能在 TLS 保护的 1-RTT 应用流发送。客户端 nonce 仅供会话关联/审计，不用作自创密钥材料。

### 5.2 TCP 双向流

客户端每个目标 TCP 连接打开一条新的 QUIC 双向流，并首先发送一个 `TCP_OPEN` 帧：

| TYPE | 名称 | 方向 | PAYLOAD |
|---:|---|---|---|
| `0x20` | `TCP_OPEN` | C→S | `Address` |
| `0x21` | `TCP_OPEN_OK` | S→C | `connect_time_ms:u32`（诊断字段，不作为性能承诺） |
| `0x22` | `TCP_OPEN_ERR` | S→C | `error_code:u16` |

收到 `TCP_OPEN_OK` 后，stream 余下字节直接映射为目标 TCP 连接的双向字节流，不再套应用层 data frame。服务端应先执行目标 ACL，再拨号；只有拨号成功后发送 `TCP_OPEN_OK`。打开失败则回 `TCP_OPEN_ERR` 并关闭该 stream。

QUIC stream FIN 表示对应方向 EOF；接收端应把 FIN 映射为目标 TCP 半关闭（若目标 socket 支持 `CloseWrite`），仍允许反向数据直至另一方向结束。`RESET_STREAM`、`STOP_SENDING` 和会话关闭按流范围取消目标连接，必须释放 socket 与计数器。

### 5.3 UDP association 与 DATAGRAM

一个 `UDP_ASSOC_OPEN` 对应固定的目标地址/端口和一条 UDP flow。服务端在策略允许且 socket 就绪后回复 `UDP_ASSOC_OK`。association ID 在同一 QUIC 连接内唯一；服务端不得跨会话复用状态。

RFC 9221 DATAGRAM 的应用 payload 编码：

```text
kind:u8 = 0x30 | association_id:u32 | udp_payload[0..max_udp_payload]
```

方向由 QUIC 连接方向判定；服务端回包沿用相同 `association_id`。每个 DATAGRAM 的 QUIC 交付是**不可靠、无重传、无分片**；网络丢包可能导致单个 UDP 包丢失，服务端/客户端内存压力时可以丢弃。两端必须协商可用最大值，`max_udp_payload` 不能超过 QUIC transport 参数与路径允许的最大值减去 QUIC/应用帧头。超过上限时不发送、不做 CATONE 自定义分片，并增加可观测丢包/超限计数；实现可在 TUN 栈有能力时向原始 UDP 流反映 `EMSGSIZE`。

DATAGRAM 不提供独立流控，接收队列必须有严格内存上限；拥塞控制由 QUIC transport 实现负责。队列满或内存压力时允许丢弃并计数，不得阻塞控制流或做隐式重传。association 在 CLOSE、连接断开或空闲超时后清理；v1 初始建议空闲 60 秒，最终值由移动网络和真实测试校准。

## 6. 超时、连接状态与恢复

以下是首轮实现建议值，不是性能 SLA：

| 阶段 | 初始建议 | 超时动作 |
|---|---:|---|
| QUIC/TLS 建连 | 10 秒 | 关闭候选会话，状态进入 `ERROR/RECONNECTING` |
| 认证响应 | 5 秒 | 关闭 QUIC 会话，不发任何转发流量 |
| TCP 目标连接 | 10 秒 | `TCP_OPEN_ERR=CONNECT_TIMEOUT` |
| 会话空闲 | 30 秒，定期 PING 可续期 | 关闭会话并清理全部流 |
| UDP association 空闲 | 60 秒 | 释放目标 UDP socket 与关联状态 |
| 优雅关闭 | 3 秒 | 超时后取消剩余流并强制释放 |

Android 网络切换时，优先尝试 QUIC 客户端路径迁移并执行路径验证；QUIC 连接可迁移不保证所有运营商/NAT/设备都允许该路径。若迁移失败，退避重连（建议从 0.5 秒开始、指数退避、加抖动、上限 30 秒）。重连是**新会话**：既有 TCP stream/UDP association 不保证恢复，必须在 UI/日志中真实反映。

`CONNECTED` 必须同时满足：VPN 授权有效、TUN 建立成功、引擎已就绪、QUIC/TLS 认证成功、目标流量处理管线可用。仅有 UDP socket 或本地服务启动不能算连接成功。

## 7. 错误处理

错误码为草案值，由双方以 `u16` 表示：

| 代码 | 名称 | 含义 |
|---:|---|---|
| `0x0001` | `AUTH_FAILED` | 用户 ID/token 无效或已吊销（对外统一） |
| `0x0002` | `VERSION_UNSUPPORTED` | 无共同协议版本/ALPN |
| `0x0003` | `MALFORMED_FRAME` | 长度、保留位或字段编码错误 |
| `0x0004` | `UNSUPPORTED_CAPABILITY` | 使用未协商的功能 |
| `0x0005` | `POLICY_DENIED` | 目标被管理员 ACL 拒绝 |
| `0x0006` | `CONNECT_TIMEOUT` | TCP 目标连接超时 |
| `0x0007` | `CONNECT_FAILED` | TCP/UDP 目标不可达或拒绝 |
| `0x0008` | `RESOURCE_LIMIT` | 并发、配额、速率或内存限制 |
| `0x0009` | `UDP_TOO_LARGE` | DATAGRAM 超过协商/路径上限 |
| `0x000A` | `SERVER_SHUTDOWN` | 服务端正在关闭 |
| `0x000B` | `INTERNAL_ERROR` | 泛化服务端内部错误，不泄露堆栈/密钥 |

协议错误可关闭对应 stream；会话级错误关闭控制流及 QUIC connection。错误文本只用于本地诊断，不应含完整认证数据或目标 payload。不得把服务端拒绝访问误报为客户端断网，也不得把本地 TUN 建立成功误报为远端连接成功。

## 8. 服务端策略与资源安全

- 默认禁止访问 loopback、私网、链路本地、组播、云 metadata 和配置明确排除的内部网段；管理员可显式开白名单。
- 域名在服务端解析时，对 DNS 返回的每个候选地址应用 ACL；连接到通过检查的实际 IP，防止解析时/连接时地址变化绕过策略。
- 每用户限制并发 QUIC 会话、TCP stream、UDP association、带宽/累计字节和目标端口；对未认证连接与握手失败实施速率限制。
- QUIC stream 使用传输层流控；DATAGRAM 使用有界队列与丢弃策略。所有长度先校验再分配内存。
- token 以 CSPRNG 产生的 32 bytes；服务端存不可逆校验值并以恒定时间比较，支持吊销/轮换。禁止写入日志、crash dump、URL 或公开 YAML 样例。
- TLS 私钥与用户配置由管理员通过文件权限/secret mount 配置，不入 Git。客户端本地凭据由 Android Keystore 加密保存。
- 日志记录时间、事件类别、匿名会话 ID、错误类型和实际字节计数；默认不记录完整目的域名/目标 IP，运营上确需记录时必须配置、脱敏并明示保留期。

## 9. 安全边界与不可承诺事项

协议保护：传输内容的机密性/完整性、在证书验证正确时对服务器身份的认证、认证凭据在网络上传输时的机密性、QUIC 传输层的序号/密钥保护。服务端 ACL 保护服务端不成为无约束内网转发入口。

协议不隐藏：客户端/服务端公网 IP、流量时间与体量、QUIC 使用、实现指纹/握手特征、网络阻断事实；服务端可见目标地址，且应用层非 TLS 流量在服务端可读。它不能防御已被攻陷的设备、恶意服务器、根证书被恶意替换、流量关联或操作系统/网络层监控。CATONE 不宣称“不可检测”“匿名”或可绕过封锁。

## 10. 一致性与测试向量要求

冻结 v1 前需评审此文档与 machine-readable schema 的权威关系并确保一致；当前实现和向量只是 draft conformance baseline，不代表规范已冻结。服务端与 Android 客户端共用可验证 test vectors，至少包含：

- 每种帧类型合法/非法编解码；边界长度、超长长度、未知 type、保留 flags。
- IPv4、IPv6、IDNA 域名地址及端口边界。
- ALPN 不匹配、DATAGRAM 未协商、认证失败/吊销、0-RTT 被拒绝。
- TCP OPEN 成功/拒绝/超时、FIN 半关闭、RST 取消。
- UDP 双向关联、丢包语义、association 重用、超 MTU、队列溢出、空闲超时。
- 真实远端服务器的 IPv4/IPv6、DNS、并发、异常断网与 QUIC 路径迁移/新会话恢复。
- SSRF/私网 ACL、DNS rebinding、资源耗尽和敏感日志检查。

只有在真实客户端—服务端网络测试通过后，才能把相应能力标为已实现；单元测试或本机回环不等于真实远端连接证据。
