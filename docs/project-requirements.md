# 项目要求与本快照边界

本文摘录 CATONE 协议与 Go 原型要求，避免把尚未完成的 Android 集成或部署能力混入快照。

## 协议与安全要求

- QUIC v1 / UDP、TLS 1.3、`catone/1`，不静默降级。
- 禁用 0-RTT；认证和转发仅在握手完成后发送，客户端验证证书链、有效期和主机名。
- TCP 使用独立 QUIC 双向流；UDP 使用 RFC 9221 DATAGRAM，不重传、不分片，设置最大负载和有界队列。
- 使用高熵 token，服务端保存安全校验值；限制出站 ACL、连接/流/队列/内存/速率；不自创密码学，不承诺匿名或不可检测。

## 本次快照范围

包含 Go wire/client/server、标准 SOCKS5 adapter/CLI、协议草案、schema、共享向量、测试及依赖说明。Android 应用集成、APK/AAR 验收、真机/模拟器测试及 Mihomo 源码不属于本快照。

Android 目前**没有 CATONE 部分接线**：`android/` 不存在 CATONE Service、GoMobile 或生命周期代码，App 仍调用原 Mihomo 路径。没有真机/模拟器 TUN、`protect(fd)`、Keystore、DNS、网络切换或远端端到端验收，不能宣称 Android 客户端可用 CATONE。

## 验收门槛

- 草案字段、错误 scope、IDNA、heartbeat/idle timeout、GOAWAY drain、DATAGRAM MTU/队列策略完成评审前不冻结 v1。
- 完成真实 Linux server/client 的证书、认证、TCP/UDP、异常、资源和 ACL/DNS rebinding 测试。
- Android 集成后在设备/模拟器验证 TUN 生命周期、`protect()`、凭据、DNS、IPv4/IPv6、撤销和网络变化。
- server 配置生成、Ubuntu systemd 安装/卸载脚本已实现；生成配置本机权限/TLS/加载/启动/停止冒烟测试通过，安装/卸载脚本通过 `bash -n`，但未在真实 Ubuntu 24.04 主机执行。默认阻止私网目标，但 `allowed_target_cidrs: []` 仍允许一般公网目标。Windows GUI、性能、公网、移动网络和 IPv6 验证尚未完成。部署使用 QUIC/UDP，脚本不自动修改防火墙，卸载默认保留凭据。

详见 [实施状态](implementation-status.md) 与 [测试报告](../CATONE-TEST-REPORT.md)。
