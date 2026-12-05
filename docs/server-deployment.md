# CATONE 服务端部署指南（开发快照）

本指南适用于 CATONE Protocol `0.1-draft` 的 Go 服务端原型。配置生成器已在本地进行权限、TLS 证书及服务启动冒烟验证；Ubuntu systemd 安装/卸载脚本只通过 shell 语法检查，**尚未在真实 Ubuntu 24.04 主机执行**。请勿视为生产部署认证。

## 生成测试配置

在 Linux 构建服务端，并在私有目录生成配置、TLS 证书和客户端 token：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -o dist/catoned-linux-amd64 ./server/cmd/catoned

umask 077
tools/generate-catone-config.sh "$HOME/catone-server" vpn.example.net catone-user :8443
```

`vpn.example.net` 必须是你控制的 DNS 名称或服务端 IP，且要与客户端用于 TLS 校验的名称一致。脚本在输出目录不存在时创建权限为 `0700` 的目录；原始 token 和服务端私钥权限为 `0600`，证书为公开文件。生成的 `client-token.bin` 是 32 字节原始 token，不是十六进制文本。

不要将整个生成目录提交到 Git、发到公开聊天或放入备份/日志。把 `client-token.bin` 和 `server.crt` 通过受保护渠道送到客户端。客户端须使用 `--ca-file server.crt` 并验证主机名；不要关闭证书校验。

## 安装为 Ubuntu systemd 服务

将服务端二进制与配置目录放在服务器上，然后执行：

```bash
sudo tools/install-ubuntu-server.sh \
  /absolute/path/to/catoned-linux-amd64 \
  /absolute/path/to/catone-server

sudo systemctl status catone.service
sudo journalctl -u catone.service
```

安装器会创建 `catone` 系统用户、将配置放到 `/etc/catone`、安装 `/usr/local/bin/catoned` 并启动 systemd 服务。它不会自动打开 UFW/云防火墙规则。CATONE 使用 QUIC over UDP，须按配置监听端口在主机和云平台防火墙单独放行 UDP；不要只开 TCP。

卸载服务和二进制、保留配置与密钥：

```bash
sudo tools/uninstall-ubuntu-server.sh
```

只有确认不再需要凭据时才显式清除服务配置：

```bash
sudo tools/uninstall-ubuntu-server.sh --purge-config
```

该脚本没有在真实服务器运行过。执行前应审阅脚本，确认系统路径、备份策略和服务状态。

## 公网部署前必须复核

- 生成器创建自签名证书；要确保客户端通过受信渠道获得正确证书，并维护后续轮换流程。
- 示例/生成配置中的 `allowed_target_cidrs: []` 不构成目标白名单。服务端会阻止私网、环回、链路本地及特殊地址，但默认仍允许访问一般公网 IP。若用途需要更严格限制，应编辑 `/etc/catone/server.yaml`，设置最小化 `allowed_target_cidrs`，再重启服务。
- 认证依赖 32 字节随机 token；服务端配置存 SHA-256 哈希。使用不同用户、独立 token，限制共享和轮换；不要把 token 放入命令行参数或日志。
- 复核监听地址、用户数量、并发/资源上限、域名解析和 DNS rebinding 行为、日志保留、UDP 防火墙及系统更新；观察 systemd journal，不要记录真实用户 payload。
- 当前协议未冻结、未独立安全审计。loopback 测试不覆盖公网、性能、IPv6、抗干扰或长期运行能力。

## 客户端命令行

Linux、Windows 和 Android ARM64 的独立 Go client/server 命令行程序通过交叉编译检查，但 Android 二进制没有打包或接入 FlClash。示例：

```bash
./catonec \
  --server vpn.example.net:8443 \
  --server-name vpn.example.net \
  --user catone-user \
  --token-file ./client-token.bin \
  --ca-file ./server.crt
```

客户端默认仅在 `127.0.0.1:1080` 提供 SOCKS5，允许用户显式设置 `[::1]` 回环地址；不支持对外网卡绑定，也不提供 SOCKS 用户认证。仅本机应用可连接此入口；不要通过端口转发或容器映射暴露到局域网。客户端 token 文件必须是权限 `0600` 的 32 字节原始数据。