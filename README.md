# yagp — Yet Another Gost Panel

集中管理多个 Gost v3 节点、转发规则、多跳隧道和流量配额。

基于 **code-gopher** 开发的 [Gost Panel](https://github.com/code-gopher/gostPanel)，沿用 [MIT 许可证](./LICENSE)。项目改造使用了 OpenAI Codex 辅助，详见 [AGENTS.md](./AGENTS.md)。

## 部署面板

### Docker Compose

需要 Traefik 3.4+（启用 Docker provider）和 Authentik Outpost。将面板域名指向 Traefik 并配置 HTTPS。Traefik 须加入指定的 Docker 网络，并能访问 Outpost。

在部署目录创建 `.env`。Outpost 地址末尾省略 `/`。

```dotenv
YAGP_PUBLIC_HOST=panel.example.com
TRAEFIK_PUBLIC_NETWORK=traefik
TRAEFIK_PUBLIC_HTTPS_ENTRYPOINT=websecure
AUTHENTIK_OUTPOST_URL=http://authentik-server:9000
```

```bash
docker compose up -d
```

编辑 `config/config.yaml`，完成 [Authentik 正向认证](#authentik-正向认证) 和[节点接入](#启用节点注册和流量上报)，然后执行 `docker compose restart yagp`。在其他目录用 `-f` 启动时，将 `PWD` 设为部署目录。

默认镜像为 `release.hanzec-overseas.cn/images/yagp:latest`（Linux amd64、arm64）。固定版本可在 [docker-compose.yml](./docker-compose.yml) 中替换标签。配置、数据、SQLite 备份和日志分别保存在部署目录的 `config/`、`data/`、`backups/` 和 `logs/`。

Compose 通过 Traefik 的 `yagp-compress` 中间件启用 gzip，压缩面板页面、静态资源和 API 响应。客户端需支持 gzip，响应达到 Traefik 默认的 1024 字节阈值才会压缩。已有部署需更新 `docker-compose.yml` 后执行 `docker compose up -d yagp`，仅升级镜像不会更新这些标签。

### Linux 二进制

在项目根目录以 root 执行。需要 systemd 和大于 128 MB 的内存。默认监听 `39100`，配置位于 `/etc/gost-panel`，服务为 `gost-panel.service`。安装后配置下文的认证与节点接入。

```bash
bash scripts/install_panel.sh
# 指定端口
bash scripts/install_panel.sh install --port 8080
# 卸载，保留配置和数据库
bash scripts/install_panel.sh uninstall
```

### Authentik 正向认证

1. 创建 Proxy Provider，模式选 **Forward auth (single application)**，External host 填面板的 HTTPS 地址。将应用授权给管理员组（如 `yagp-admins`），并分配给所用的 Outpost。
2. Compose 已配置 ForwardAuth 和 `/outpost.goauthentik.io/` 路由。二进制部署需在反向代理配置这两条路由，保留 `Host` 和 `X-Forwarded-Proto`，用认证响应覆盖 `X-Authentik-Username` 和 `X-Authentik-Groups`。 [Authentik 的 Traefik 配置](https://docs.goauthentik.io/add-secure-apps/providers/proxy/server_traefik/)
3. 在面板配置中填写管理员组和代理连接面板时的源 IP。Compose 部署填写 Traefik 在共享网络上的 IP，保持入口的 `forwardedHeaders.insecure` 关闭。

```yaml
authentik:
  trusted_proxies: ["172.30.0.2"]
  admin_group: "yagp-admins"
```

登录后遇到 401 或 403，可用 `docker compose logs --tail 50 yagp` 查看 `auth_failure`、`remote_addr` 和 `authentik_groups`。

### 数据库

默认使用 SQLite。在 **系统设置 → 数据库备份** 中可立即备份或开启自动备份。默认 Compose 将备份保存在部署目录的 `backups/`。如果旧安装的备份还在容器内，请先在部署目录执行以下命令复制已有备份，再用新版 Compose 重建容器。

```bash
mkdir -p backups
docker cp yagp:/app/backups/. ./backups/
```

使用 MySQL 时，先创建数据库并授予面板账号读写和建表权限，再通过配置文件或 `YAGP_DATABASE_TYPE`、`YAGP_DATABASE_DSN` 设置连接。MySQL 由数据库服务备份。

```yaml
database:
  type: mysql
  dsn: "yagp:<password>@tcp(mysql.internal:3306)/yagp?charset=utf8mb4&loc=Local"
```

节点地区使用独立的 `data/server-country.mmdb` 文件。面板每次启动先加载有效本地库，再在后台重新下载并校验数据库；更新失败时继续使用已有有效库。`geoip.download_url` 可指定 `.mmdb` 文件直链，留空使用默认地址。启动日志会打印本地库状态和下载结果。没有可用库时，节点查询回退到旧版 GeoJS 在线查询并记录 warning；API 请求不会等待或触发数据库下载。

## 节点接入

### 启用节点注册和流量上报

节点通过 HTTPS 和 WebSocket 访问面板的 `443` 端口。配置节点接口的监听地址。留空会停用节点接入。

**Docker Compose** 在 `config/config.yaml` 中设置 `report.listen`。Traefik 将节点接口转发至内部端口 `39101`，节点使用 `.env` 中的 `YAGP_PUBLIC_HOST`。

```yaml
report:
  listen: ":39101"
```

多个节点共用出口 IP 时，可在 `.env` 中调高 `YAGP_REFRESH_RATE_PER_MINUTE`、`YAGP_REFRESH_RATE_BURST`、`YAGP_CONNECT_RATE_PER_MINUTE` 和 `YAGP_CONNECT_RATE_BURST`。若 Traefik 前面还有代理，让前置代理用真实客户端 IP 覆盖 `X-Real-IP`，并将该代理加入 `forwardedHeaders.trustedIPs`。

**二进制直连** 将 `host` 设为节点可访问的面板域名或 IP，开放 `443`，并在入口对注册、刷新和建连限速。

```yaml
host: "panel.internal.example"
report:
  listen: ":443"
  direct_tls: true
```

使用自签证书时，备份自动生成的 `data/report-tls.pem`，避免已有节点失去信任。自备证书时在 `report` 中填写 `cert_file` 和 `key_file`。

**腾讯云 EdgeOne** 开启 HTTP/1.1 WebSocket、HTTPS 回源和源站证书校验，转发 `/api/node/v2/`，保留握手中的 `Authorization`、`X-Yagp-Node-Id` 和 `Sec-WebSocket-Protocol`，将 WebSocket 空闲超时设为 120 秒。节点每 8 秒发送一次心跳，断线后自动重连。若连接失败，节点日志会记录请求方法和地址，并附上响应携带的 `EO-LOG-UUID`，可用它查询 EdgeOne 的请求日志。

### 安装新节点

在 **节点管理 → 添加节点** 创建节点，复制面板生成的命令并以 root 执行。每台 Linux 主机安装一个节点，支持 systemd 和 OpenRC。注册令牌有效期为 15 分钟，注册成功或重新签发后失效。

下列命令中的 `RELEASE_TAG` 使用当前面板的发布标签，域名和令牌使用面板提供的值。

```bash
version='RELEASE_TAG'
curl -fsSL "https://raw.githubusercontent.com/hanzec/yagp/refs/tags/${version}/scripts/install_node.sh" \
  | YAGP_DAEMON_VERSION="$version" bash -s -- --host 'panel.example.com' --token 'TOKEN_FROM_PANEL'
```

私有 CA 签发的面板证书需要在安装前将 CA 放到 `/etc/yagp-daemon/panel-ca.pem`，或用 `YAGP_PANEL_CA_FILE` 指定路径。节点配置和运行文件直接保存在 `/etc/yagp-daemon`。可用 `YAGP_GOST_VERSION` 指定 Gost 稳定版标签。验证 Gost 发布包仍需直连 GitHub API。 [节点安装脚本](./scripts/install_node.sh)

### 升级已安装节点

节点清单显示已安装的 Gost 版本。在节点详情的 **版本与升级** 中可手动将 Gost 升级到最新稳定版，面板在确认升级后查询版本。**配置 → yagp-daemon** 显示守护程序、更新助手和 systemd 的版本。更新助手使用磁盘上的 `yagp-daemon`，它的版本可能与运行中的守护程序不同。

`yagp-daemon` 跟随面板版本。面板会自动尝试升级所有支持在线升级的节点。确认升级失败后，节点清单显示红色 **自动升级失败**，面板暂停对当前目标版本的自动尝试，仍可在节点配置中手动重试。在线升级需要 systemd 和可用的系统 D-Bus。

旧版按节点 ID 存放的配置和运行文件会在 systemd 节点升级或 OpenRC 节点重新注册时迁移到 `/etc/yagp-daemon`。升级任务由节点上正在运行的守护进程启动。若日志出现 `systemd-run: unrecognized option '--working-directory'`，在节点主机上用下方的 `upgrade` 命令原地更新一次，之后即可继续使用面板升级。

从公网 gRPC 迁移到 WebSocket 时，先备份面板数据库和节点配置，再更新面板及反向代理。节点显示离线后重新签发令牌，以 root 原地注册。把 `42` 换成原节点 ID。迁移保留节点 ID 和 nftables 配置，systemd 服务切换期间转发会短暂中断。

```bash
version='RELEASE_TAG'
curl -fsSL "https://raw.githubusercontent.com/hanzec/yagp/refs/tags/${version}/scripts/install_node.sh" \
  | YAGP_DAEMON_VERSION="$version" bash -s -- reenroll --node-id 42 --host 'panel.example.com' --token 'TOKEN_FROM_PANEL'
```

在 systemd 节点主机上，可用 `upgrade` 更新已安装的守护进程。标签应与面板版本一致，并包含所需的 systemd 兼容修复。旧主机若装了多个节点，先卸载多余实例。

```bash
version='RELEASE_TAG'
curl -fsSL "https://raw.githubusercontent.com/hanzec/yagp/refs/tags/${version}/scripts/install_node.sh" \
  | YAGP_DAEMON_VERSION="$version" bash -s -- upgrade --node-id 42
```

systemd 服务启动失败时执行 `journalctl -u yagp-daemon -u yagp-gost`。如实例配置已写入，修复后按脚本提示执行 `update-runtime`。用 `bash scripts/install_node.sh uninstall --node-id <ID>` 卸载节点并保留配置。

## 常用操作

| 操作 | 面板入口与要求 |
| --- | --- |
| 设置流量配额 | **节点管理 → 配置 → 基本设置**。单位为 GB（1 GB = 1,000,000,000 字节），留空或填 `0` 解除限制。周期按北京时间重置，需要支持配额的守护进程和 nftables。**流量校准**使用字节。 |
| 查看节点流量 | **节点清单**和**节点详情**按 GB 显示本期用量和上限。设置上限时显示当前配额周期的计量值。无上限时显示已采集的节点转发和出口 Relay 累计用量，上限显示 `Unlimited`。无用量数据时显示「未统计」。 |
| 查看实时流量 | **运行总览**。隧道流量按出口 Relay 统计，运行中的旧隧道在下次启动后开始采集。 |
| 查看或重启 Gost | **节点详情 → 服务状态 → Gost**。需要 systemd 版守护进程，重启会中断活动连接。 |
| 查看自动防火墙规则 | **节点详情 → 服务状态 → 自动防火墙规则**。显示放行后端、同步状态和未启用原因。 |
| 预览 nftables 规则 | **节点详情 → 配置 → nft 配置**。旧版守护进程显示上次保存的规则。 |
| 限制 Relay 来源 IP | 新建隧道自动使用入口节点的来源 IP 生成白名单。Gost `admissions` 仅加入公网来源 IP。入口暂无来源 IP 时，上报后自动生效。 |
| 订阅 Clash 规则集 | **系统设置 → Clash 规则集**。可为多个 HTTPS 订阅命名，支持 `payload:` YAML 和文本规则集。 |
| 配置 SMTP 和 Bark | **系统设置 → 通知管理**。测试使用当前表单参数，确认后保存。SMTP 465 使用隐式 TLS 1.2+，私有 CA 须加入面板运行环境的系统信任库。 |

### 节点防火墙端口放行

节点有出口端点时，`yagp-daemon` 自动为运行中的 Gost 转发和 Relay 监听同步放行规则。停止的出口端点和旧隧道的出口也计入节点的出口配置。删除最后一个出口后，守护进程会清理它管理的放行规则。

面板和守护程序都支持该功能时，节点根据面板下发的出口配置启用自动放行。连接旧版面板的节点沿用本地配置。通过安装脚本部署时，节点配置文件位于 `/etc/yagp-daemon/node.yaml`。守护进程根据发行版、节点配置和主机上的 UFW 运行状态选择放行后端。nftables 所用的表和入站基链、firewalld 所用的 policy 仍需在节点配置中指定。

#### UFW

Ubuntu 和 Ubuntu 衍生发行版使用 UFW。Debian 等其他非 RHEL 系发行版在 UFW 正在运行、且 `firewall.table` 和 `firewall.input_chain` 均未填写时，也使用 UFW。用 `sudo ufw status` 确认状态为 `active`。自动放行还要求 UFW 已启用，systemd 主机可用 `systemctl is-enabled ufw.service` 检查。

UFW 缺失、停用或未运行时，自动放行不可用，面板会显示错误。UFW 的启停、重载和主机防火墙策略由管理员维护。

守护进程在 UFW 的 IPv4 和已启用的 IPv6 入站用户链中管理自己的运行时规则。每个地址族的变更先校验，再提交对应的规则更新；如果第二个地址族更新失败，会尝试撤回第一个地址族的更新。管理员重载 UFW 后，守护进程会在下次同步时重建放行规则。

如果 `/etc/default/ufw` 关闭了 IPv6，未指定监听 IP 的端口只放行 IPv4。绑定到具体 IPv6 地址的监听会报告同步错误。

可用 `iptables -S ufw-user-input` 和 `ip6tables -S ufw6-user-input` 检查内核规则。守护进程添加的规则带有 `yagp daemon firewall <节点 ID>` 注释，`ufw status` 显示 UFW 保存的规则。

卸载或回退前，管理员确认 SSH 和管理端口已由主机的持久规则放行后，可在维护窗口执行 `ufw reload`，清除守护进程此前添加的运行时放行规则。

#### RHEL 系发行版

RHEL、CentOS、Rocky Linux、AlmaLinux、Oracle Linux 和 OpenCloudOS 使用 firewalld。自动放行要求 firewalld 已启用并运行，且支持 policy。CentOS 7 等缺少 policy 接口的系统会报告后端不可用。

由管理员创建专用的入站 policy。以下以节点 `42` 和入站区域 `public` 为例，按实际节点 ID 修改描述中的编号，并用 `firewall-cmd --get-active-zones` 确定实际承载 Gost 流量的区域。需要覆盖多个区域时，分别添加这些区域。此 policy 专用于 `yagp-daemon` 的运行时放行，主机自己的访问控制继续保留在原有区域或 policy 中。

```bash
firewall-cmd --permanent --new-policy=yagp-42
firewall-cmd --permanent --policy=yagp-42 --set-description='yagp daemon firewall 42'
firewall-cmd --permanent --policy=yagp-42 --set-priority=32767
firewall-cmd --permanent --policy=yagp-42 --set-target=CONTINUE
firewall-cmd --permanent --policy=yagp-42 --add-ingress-zone=public
firewall-cmd --permanent --policy=yagp-42 --add-egress-zone=HOST
firewall-cmd --check-config
```

确认 SSH 和管理端口已由主机的持久规则放行后，由管理员在维护窗口执行 `firewall-cmd --reload`。然后在节点的 `node.yaml` 中加入以下配置并重启 `yagp-daemon`。

```yaml
firewall:
  policy: yagp-42
```

正优先级让区域中的显式规则先处理。firewalld 1.0 起，正优先级 policy 在区域的兜底动作之前执行。更早且支持 policy 的版本需要匹配区域使用 `default` 目标。可用 `firewall-cmd --info-policy=yagp-42` 查看当前规则。[firewalld policy 手册](https://firewalld.org/documentation/man-pages/firewalld.policies.html) · [firewalld 1.0 优先级行为](https://firewalld.org/2021/06/the-upcoming-1-0-0)

守护进程根据 Gost 监听更新该 policy 的运行时放行规则。端口变更时先添加新规则，再移除旧规则，更新失败时尝试恢复原有放行。管理员重载 firewalld 后，下一次同步会重建这些规则。

卸载、回退或更换 policy 前，管理员可按上述维护流程重载 firewalld，清除守护进程此前添加的运行时放行规则。

#### nftables

非 Ubuntu、非 RHEL 系的 Linux 节点在未检测到运行中的 UFW，或已配置 nftables 表或入站基链时，使用 nftables。将 `filter` 和 `input` 换成主机现有的 `inet` 表名和 `filter` 类型的 `input` 基链名，然后写入节点的 `node.yaml`。

```yaml
firewall:
  table: filter
  input_chain: input
```

在主机持久化的 nftables 配置中声明节点专用的普通链，并在现有 `input` 基链中加入无条件跳转。以节点 `42` 为例，下面两段分别加入现有 `table inet filter` 和现有 `chain input`。跳转放在需要保留的主机访问控制之后、拒绝转发流量的兜底规则之前。

```nft
chain yagp_42_input {
    comment "yagp daemon firewall 42"
}
```

```nft
jump yagp_42_input
```

用 `nft -c -f` 校验主机配置后，按现有的防火墙管理流程加载。重启 `yagp-daemon` 以读取新的表和链配置。有出口的节点会同步监听集合。守护进程的规则更新也会先校验，再作为一个事务提交。切换主机表或卸载前，从当前规则和主机持久化配置中移除旧的跳转，即可撤销对应放行。

#### 同步与状态

主机仍由原有规则处理 SSH、管理入口和其他流量，其他防火墙链和流量配额仍可拒绝连接。Gost 监听绑定到指定 IP 时，放行匹配该 IP 和端口。回环监听与透明转发由原有机制处理。

节点或 `yagp-daemon` 重启时，守护进程重新识别放行后端，读取主机当前规则，并根据 Gost 恢复的监听补齐缺失的放行规则。通过面板重启 Gost 成功后，也会立即安排同样的检查。守护进程在 Gost 服务变更和每 15 秒检查时继续同步，后端尚未就绪时会重试。打开 **节点管理** 中的节点详情，在 **服务状态 → 自动防火墙规则** 查看后端、启动状态、未启用原因和最近的同步结果。回退到不支持防火墙同步的 daemon 前，从 `node.yaml` 移除 `firewall` 配置。

### 双节点隧道

创建双节点隧道时，先在 **端点管理** 为 A 创建**入口**，选择 TCP、UDP 或透明转发入口；为 B 创建**出口**，设置监听地址，并在 **目标与策略** 中选择隧道协议和目标类型。目标与策略随出口保存，入口无需填写目标。隧道协议用于 A 到 B 的 Relay 连接。

隧道可选 TCP、MTCP、TLS、MTLS、WS、MWS、WSS、MWSS、H2、H2C、gRPC、PHT、PHTS、KCP、QUIC、H3、OHTTP 和 OTLS。KCP、QUIC 和 H3 使用 UDP 监听端口。原有裸 UDP 通道选项用于兼容旧配置，在 Gost v3.3.3 的 Relay 回环验证中转发超时。[Gost 协议概述](https://gost.run/tutorials/protocols/overview/)

选择协议后展开 **高级参数**，可配置该通道的路径、保活、缓冲区、TLS、KCP 或 QUIC 等选项。每个字段标明作用于入口连接、出口监听或两端。Multipath TCP 仅在出口节点的守护程序检测并上报支持后显示。留空使用 Gost 默认值，切换协议会清除旧协议的参数。已有未绑定端点的旧隧道可在 **隧道管理 → 编辑隧道** 配置。

例如用 WSS 校验出口身份时，在出口节点部署证书和私钥，填写对应的节点绝对路径，再设置入口使用的 TLS 服务端名称并启用证书和域名校验。使用私有 CA 时，在入口节点部署并填写该 CA 文件。启用双向校验还需要出口的客户端 CA 和入口的客户端证书及私钥。[Gost TLS 设置](https://gost.run/tutorials/tls/)

在 **隧道管理** 中，前一段的出口接上后一段的入口时，这些连接归入同一个隧道。例如 A→C、C→B、B→A 共用一个隧道 ID。入口节点和出口节点都相同的多组端点也归入同一隧道。新增或更换端点时可预览归属，启停、测试和删除作用于隧道内的全部连接。升级或使用新连接合并旧隧道时，沿用最早的隧道 ID 和名称，同时保留已有转发配置与历史探测记录。

一个入口可以连接多个出口，一个出口也可供多个入口使用。多条透明链路共享入口时，流量优先走命中规则的出口，未命中时在运行中的无规则出口之间轮询。若所有出口都设置了规则，未命中的流量由入口直连。固定目标入口在运行中的出口之间轮询，每个出口使用自己的目标配置。同一入口上的固定目标和透明分流需要各自的监听端点。

已绑定的入口和出口可以在端点管理中编辑。保存后，正在运行的隧道继续使用已下发的配置。新增或删除共用出口的链路时，面板通过 Gost API 更新出口来源 IP 白名单，复用现有 Relay 和认证，不重载出口服务或修改其他链路。共用出口有待应用的配置时，新链路沿用当前运行的监听、协议和目标策略；停止全部关联链路后再启动，才会应用出口变更。入口端点的配置变更仍会在下次启动时自动停启关联隧道。透明转发的域名白名单同时用于入口分流和出口 Relay 校验。运行总览和端点管理按出口统计 Relay 的收发流量，共享出口只统计一次。

点击隧道所在行可查看入口、出口、端点配置和 Relay 地址。RTT、失败率和出口 TTL 来自该隧道全部连接的探测记录。

新版出口首次创建时会预先绑定可热更新的来源 IP 白名单。历史出口若未绑定白名单，面板不会自动重载它；尝试启用来源限制时会提示无法热更新，正常停止并启动该出口的全部链路后即可获得绑定。已有共享认证插件的出口继续通过原 API 更新策略。

在运行中的隧道一行点击 **测试 → 开始测试**，入口节点会按当前 Gost 链路配置发送测试数据，出口守护程序返回校验数据。配置了域名白名单的出口会自动为 `yagp-probe.test` 添加本机 Unix 套接字规则。回环探针被策略拒绝时，面板会通过同一条 Relay 使用这个测试目标重试。入口和出口都需要运行新版 `yagp-daemon` 并连接面板，已运行的隧道需要重启以应用规则。实际业务域名的可达性可通过业务请求验证。

目标可填写域名或 IP 与端口，例如 `example.com:443`。客户端使用 HTTPS 时，Gost 会透传客户端发送的 SNI，无需额外开启；填写目标域名不会改写客户端的 SNI，也不会额外包裹一层 TLS。

出口节点通过 IX 隧道或 NAT 对外提供服务时，在 B 上报地址后打开 **节点配置 → 基本设置 → 监听 IP 映射**。从节点 IP 中选择本机监听 IP，再填写对外连接 IP。新版 `yagp-daemon` 会上报本机网卡地址（包括 VPC 私网 IP），过滤识别到的 Docker 网桥和虚拟网卡，并通过 HTTPS 查询公网出口 IPv4 和 IPv6。公网出口 IP 反映出站连接，NAT 入站仍需以实际公网 IP 和端口映射为准。

在 **端点管理** 为 B 选择这组映射的本机监听 IP。若映射为 `10.0.0.2 → 203.0.113.20`，端口为 `8443`，B 上的 Gost 监听 `10.0.0.2:8443`，A 上的 Gost 连接 `203.0.113.20:8443`。

使用透明转发时，在 A 选择 **透明转发（HTTP/HTTPS）** 入口，面板自动设置回环监听。在 B 选择 **按原始目标**，可以让被接管的流量全部走隧道，也可以在分流规则表中添加多个订阅规则集和手动域名。命中任一规则的连接经过 B，其余从 A 直连。全量模式使用内核提供的原始目标地址，按域名分流时 Gost 从 HTTP Host 或 HTTPS SNI 识别目标。

手动规则省略端口时默认匹配 443。填写 `example.com` 会匹配该域名和各级子域名的 443 端口，`example.com:80` 只匹配该域名的 80 端口，`*.example.com:443` 匹配各级子域名的 443 端口，`.example.com:400-500` 则匹配该域名和各级子域名在指定范围内的端口。通配符 `*` 匹配任意长度的字符串，`?` 匹配一个字符。

入口需要支持透明转发的 `yagp-daemon` 和 nftables。面板提示守护程序版本过旧时，在入口节点的 **版本与升级** 中升级 `yagp-daemon`，等节点重新连接面板后再创建或启动隧道。Gost 监听和链就绪并保存后，守护程序才启用 IPv4 TCP 80/443 重定向。守护程序通过 `/var/run/docker.sock` 读取 Docker 网桥名单并监听网络创建和删除事件，通过 Linux Netlink 查询网桥和 IPv4，并以单个事务更新 nftables 的 `docker_ifaces` 集合。Docker 重启后，守护程序会重连并同步当前网桥。同一节点可运行一条接管 80/443 的透明隧道。原先启用默认 Clash 规则集的隧道会保留原有分流行为。

节点会避开现有 nftables 规则占用的 mark，并在启动时检查和加载已保存的规则版本。主机防火墙的启停和开机加载由管理员维护。已有透明隧道在下次启动时接入自动管理。若仍加载手工配置的 `inet gost` 重定向表，先停用该配置再启动隧道。

部分旧内核会丢弃旧版守护程序写入的 nftables 表注释。若升级后守护程序日志提示现有 `yagp_redirect_<节点 ID>` 表与已保存的规则版本不符，且确认是原来的 yagp 表且仍保留隧道的保存状态，可在维护时备份并移除这张表，再重启节点守护程序从保存状态重建规则。

停止或删除被隧道占用的端点时，先操作对应隧道。删除失败时，端点记录会保留，可排除故障后重试。

## 自动部署面板

适用于使用 Traefik Docker bridge 网络和 systemd 247+ 的 Compose 部署。将 Cosign 3.1.3+ 安装到由 root 管理的目录。 [Cosign 安装说明](https://docs.sigstore.dev/cosign/system_config/installation/)

为 Traefik 固定内网 IP，启用 file provider 的 `watch`，并将动态配置目录绑定到宿主机上由 root 管理的目录。安装脚本默认查找容器内的 `/etc/traefik/dynamic`，其他目录用 `--traefik-dynamic-dir` 指定。

将示例中的部署目录和 Traefik 容器名换成实际值。

```bash
tmpdir=$(mktemp -d /tmp/yagp-deploy.XXXXXXXX) &&
  cd "$tmpdir" &&
  curl -q -fsS --connect-timeout 10 --max-time 30 -o setup_deploy.sh \
    https://raw.githubusercontent.com/hanzec/yagp/refs/heads/master/scripts/setup_deploy.sh &&
  sudo bash ./setup_deploy.sh install /opt/yagp-panel --traefik traefik-public
```

未绑定动态目录时，按安装提示将生成的 `traefik-panel.yml` 加入 Traefik 实际读取的目录。从旧版迁移时重跑安装命令，并从动态目录移除旧的独立升级路由。

在 GitHub 的 **production** Environment 中限制 `master` 部署，并填入安装脚本输出的 `DEPLOY_WEBHOOK_URL`、`DEPLOY_WEBHOOK_SECRET` 和 `DEPLOY_WEBHOOK_TOKEN`。仓库级 Actions Variable `YAGP_DEPLOY_ENABLED=true` 启用面板自动部署。部署工具可在 **Build and Release** 中勾选 **Upgrade the server's deployment tool** 手动升级。

```bash
sudo journalctl --namespace=+yagp-depoly -u yagp-depoly.service -u 'yagp-update-*.service' -f
```

手动更新工具可运行 `sudo /usr/local/sbin/yagp-update depoly`。手动部署镜像时，向 `sudo /usr/local/sbin/yagp-update compose` 的标准输入传入镜像的 `sha256:…` 摘要。

部署工具直接拉取指定镜像，并在重建前比较当前和目标镜像的发布版本。目标版本较低时跳过重建，版本标签缺失或无效时报告错误。重建读取服务器现有的 `docker-compose.yml` 和 `.env`，通过标准输入指定本次使用的镜像。后续手动执行 Compose 时，镜像仍以该次命令使用的配置为准。

## 下载与开发

面板、节点守护程序和部署工具仅支持 Linux amd64 和 arm64。 [发布包](https://github.com/hanzec/yagp/releases)

使用 Go 1.27.4 和 Node.js 26.13.1 LTS。运行 `make build` 构建 Linux 面板和节点守护进程，也支持 `make -j build` 并行构建。运行 Go 测试前先构建前端，测试入口必须在 Linux 或 Linux 容器中执行；非 Linux 环境会直接报错。

```bash
npm --prefix web ci
npm --prefix web run build
go run ./test/go/_runner
```

构建流程和测试入口的回归检查：`bash test/scripts/build_test.sh`、`bash test/scripts/go_runner_test.sh`。CI 在 Linux 上运行全部检查；Docker 镜像通过原生构建前端和 Go 交叉编译生成两种架构的产物。

端点列表 API（`GET /api/v1/rules`）的 `pageSize` 上限为 100。

## 界面预览

[界面设计标准](./docs/ui-design-standard.md)

<table>
  <tr>
    <td align="center"><img src="./docs/screenshots/dash.png" alt="运行总览" width="400"/></td>
    <td align="center"><img src="./docs/screenshots/node.png" alt="节点管理" width="400"/></td>
  </tr>
  <tr>
    <td align="center"><img src="./docs/screenshots/forwards.png" alt="端点管理" width="400"/></td>
    <td align="center"><img src="./docs/screenshots/tunnels.png" alt="隧道管理" width="400"/></td>
  </tr>
  <tr>
    <td align="center"><img src="./docs/screenshots/logs.png" alt="操作日志" width="400"/></td>
    <td align="center"><img src="./docs/screenshots/system.png" alt="系统设置" width="400"/></td>
  </tr>
</table>

本项目仅供学习与科研使用，请在法律范围内使用。
