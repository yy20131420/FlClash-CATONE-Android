# TUN-to-flow 栈评估（实现基线）

## 选择

先以 Outline SDK `golang.getoutline.org/sdk` **v0.1.0** 的 `network/lwip2transport` 作为 CATONE Android TUN-to-flow 适配基线。它把 IPv4/IPv6 IP 包转换为 TCP stream 和 UDP packet 回调，允许 CATONE 提供自有转发实现；不是 CATONE 协议的一部分，也不替代 CATONE 的 server-side ACL、鉴权或移动端系统验收。

- SDK 仓库及维护/支持概况：<https://github.com/OutlineFoundation/outline-sdk>。官方 README 标记 Beta，说明支持 Android/mobile gomobile，并将 SDK 描述为在 Outline Client/Server 使用；当前仓库有持续提交。
- 精确版本与模块来源：`v0.1.0`，上游 Git tag 对应 commit `7d80dc7257aaff864bc208bbbfba1ba27c4003fd`；Go module 声明 `go 1.25.0`。
- 许可证：SDK 仓库为 Apache-2.0；其 TUN-to-flow 包依赖 `github.com/eycorsican/go-tun2socks v1.16.11`，该依赖的模块 `LICENSE` 为 MIT。两者均为宽松型许可证；若发行包含此 AAR 的应用，须随分发保留对应许可和归属，并在发行前完成完整依赖树许可证清点。这不是法律意见。
- 包 API：<https://pkg.go.dev/golang.getoutline.org/sdk/network/lwip2transport>。`ConfigureDeviceWithRelay(StreamDialer, PacketRelay)` 返回可读写完整 IP 包的 `network.IPDevice`；用户端负责在 TUN 与该 device 间双向搬运数据。
- TCP、UDP 转发抽象：<https://pkg.go.dev/golang.getoutline.org/sdk/transport> 与 <https://pkg.go.dev/golang.getoutline.org/sdk/network/packetrelay>。TCP 可实现 `StreamDialer` 并复用 CATONE `TCP_OPEN`；UDP 用 `PacketRelay`，但 CATONE v1 association 是固定目标，因此 adapter 必须把流量目的地址映射到每目标的 CATONE association，并严格受 `AUTH_OK.max_udp_associations`、队列和生命周期约束。
- Android TUN FD 参考：<https://github.com/OutlineFoundation/outline-apps/tree/master/client/go/outline/tun2socks>；上游 Unix 示例通过 `dup(fd)` 创建独立引用，应用仍负责管理原始 `VpnService`/TUN 生命周期。CATONE 必须保持唯一 `VpnService`/TUN 协调器，不再创建第二个 VPN。

## 需要验证的边界

`lwip2transport` 明确说明 device 是进程级 singleton；CATONE bridge 用进程级 guard 保证同一时间仅启动一份，并在启动时 `dup(fd)`，原始 descriptor 仍归唯一 `VpnService` 所有。其固定 MTU 为 1500；bridge 拒绝其他 MTU。已完成的代码级验证包括 TCP `StreamDialer`/half-close adapter、UDP 按目的地址拆分固定目标 association、共享 `AUTH_OK.max_udp_associations` 限额、每 flow 64 包有界队列、bridge 生命周期实现，以及 Go race tests/vet 和包含 `arm64-v8a`、`x86_64` 的 Go Mobile AAR 构建。当前没有 Android `VpnService` 调用该 API，也没有真机/模拟器的 TUN FD、IPv4/IPv6/DNS、真实代理流量、撤销和网络变化测试。

该评估不构成许可证法律意见、上游代码审计或 Android 真机兼容性结论；完成 AAR 编译也不等于设备 runtime interop 或实际流量代理成功。
