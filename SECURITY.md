# 安全政策

## 当前安全状态

CATONE 协议仍是未冻结草案；代码没有经过独立安全审计。Go race 测试和本机集成测试通过不代表服务端已经适合公网运行，也不证明 Android TUN 流量路径可用。威胁模型与安全边界见 [CATONE 威胁模型](docs/security-threat-model.md)；其他未验收项见 [实施状态](docs/implementation-status.md) 与 [协议草案](protocol/CATONE-Protocol-v1-draft.md)。

## 报告安全问题

请不要在公开 issue、讨论区或 pull request 中披露可利用漏洞、真实凭据、私钥或可复现的用户数据。维护者在 GitHub 仓库启用 **Private vulnerability reporting** 后，请使用该私密入口；若该功能未启用，请先通过维护者的私密联系渠道请求安全报告方式，不要附带敏感细节公开发帖。

报告请尽量包含受影响版本/提交、攻击前提、复现步骤、影响范围和建议缓解措施。不要发送真实用户 token、生产私钥、未经脱敏的目标地址或流量内容。

## 安全配置底线

- 服务端 TLS 私钥、真实 YAML、用户 token 及其哈希必须在仓库外管理；真实配置仅允许服务账户读取（例如 `chmod 600`）。
- 生产客户端必须验证证书链、有效期和目标主机名；不要为“能连上”而关闭验证。
- 服务端公网监听前必须设置明确、最小化的 `allowed_target_cidrs`；审查私网/metadata 阻断、DNS rebinding、并发与速率限制、防火墙及日志保留策略。
- 不要把 token、私钥、完整目标 URL、用户 payload 或订阅 URL 写进日志、issue、测试快照或 crash dump。
- 标准 QUIC/TLS 不提供匿名、流量伪装或抗流量分析能力；不得对此作出安全承诺。

示例配置中的固定 hash 是不可认证占位值，不能用于真实用户或生产部署。
