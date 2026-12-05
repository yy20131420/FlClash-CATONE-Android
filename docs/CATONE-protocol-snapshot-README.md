# CATONE：传输协议与 Go 原型快照

本快照说明 `protocol/`、`client/`、`server/` Go 原型、标准 SOCKS5 adapter/CLI 与测试。

> **状态：** 协议为 `0.1-draft`，尚未冻结、未独立审计。Android 源码已接入 CATONE GoMobile client、`VpnService` TUN bridge、socket protection 和 Keystore 加密配置；普通 FlClash profile 仍使用 Mihomo。没有真机/模拟器或真实 server 连接验收，不能据源码/构建结果声称设备隧道运行已验证。
>
> **许可证：** CATONE 代码在本衍生仓库中遵循根 GPL-3.0；分发时保留上游版权与修改声明。见 [`../LICENSE-STATUS.md`](../LICENSE-STATUS.md) 和 [`../THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md)。

## 快照包含

- `../protocol/`：草案、wire、schema、共享向量。
- `../client/`：Go client、adapter/CLI 与测试。
- `../server/`：Go server、示例配置与测试。

示例配置 token hash 是不可认证占位值，不是凭据。Android CATONE binding 在构建时由 GoMobile 生成；该接线不修改 Mihomo 源码。

## 构建与测试

需要 Go 1.27 兼容版本，在仓库根目录运行：

```sh
go test ./...
go test -race ./... -count=1
go vet ./...
```

三项均 exit 0，包含真实本地 QUIC + echo TCP/UDP SOCKS5 E2E；不证明公网、Android、TUN/`protect(fd)`、Keystore、DNS、IPv4/IPv6、网络切换或性能已验收。

服务端示例仅供阅读。配置生成器已通过本机文件权限、TLS 主机名校验、`catoned` 配置加载/启动/SIGTERM 停止冒烟测试；安装/卸载脚本通过 `bash -n`，但未在真实 Ubuntu 24.04 主机执行。生成配置阻止私网/特殊目标，但 `allowed_target_cidrs: []` 仍允许一般公网目标，不构成白名单。真实配置、私钥和 token 必须在仓库外管理并限制权限。CATONE 走 QUIC/UDP，脚本不自动改防火墙；公网监听前必须自行放行并审查 UDP 端口、ACL、DNS、资源限制、防火墙和日志。详见[服务端部署指南](server-deployment.md)。

## 安全边界

CATONE 使用 QUIC v1、TLS 1.3、`catone/1` 并禁用 0-RTT；客户端应验证证书。QUIC/TLS 不提供匿名、流量伪装或不可检测性。详见 [`../protocol/CATONE-Protocol-v1-draft.md`](../protocol/CATONE-Protocol-v1-draft.md) 与 [`../SECURITY.md`](../SECURITY.md)。

## 文档

- [协议草案](../protocol/CATONE-Protocol-v1-draft.md)
- [项目要求](project-requirements.md)
- [实施状态](implementation-status.md)
- [许可证状态](../LICENSE-STATUS.md)
- [第三方许可证](../THIRD_PARTY_NOTICES.md)
