<p align="center">
  <img src="web/src/assets/brand/logo.png" alt="Fonu Logo" width="96" />
</p>

<h1 align="center">Fonu</h1>

> **停止维护（EOL）：** 本分支为 v1 历史版本，不再提供功能更新、缺陷修复或安全更新。v3 是唯一维护主线。以下内容仅供历史查阅与数据恢复，不建议新安装或继续公网部署。请先备份，再参考 [v3 升级指南](https://github.com/O96u/Fonu/blob/v3/docs/v3-upgrade.md)；v1 直升 v3 尚未充分验证。
>
> [当前主线](https://github.com/O96u/Fonu/tree/v3) · [最新正式版](https://github.com/O96u/Fonu/releases/latest)

<p align="center"><strong>让 NAS 访问更简单</strong></p>

<p align="center">
  面向 <strong>飞牛 fnOS</strong> 的轻量公网访问管理工具<br />
  反向代理 · DDNS · HTTPS 证书 · 内网穿透 · 一站式 Web 管理
</p>

<p align="center">
  <img src="https://img.shields.io/badge/v1-EOL-lightgrey" alt="v1 已停止维护" />
  <a href="https://hub.docker.com/r/muxui/fonu"><img src="https://img.shields.io/docker/v/muxui/fonu?sort=semver&style=flat-square&logo=docker&logoColor=white" alt="Docker Hub" /></a>
  <img src="https://img.shields.io/badge/目标平台-飞牛_fnOS-22c55e?style=flat-square" alt="飞牛 fnOS" />
  <img src="https://img.shields.io/badge/其他环境-未测试-94a3b8?style=flat-square" alt="其他环境未测试" />
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Vue-3-4FC08D?style=flat-square&logo=vuedotjs&logoColor=white" alt="Vue 3" />
  <img src="https://img.shields.io/badge/Nginx-内置-009639?style=flat-square&logo=nginx&logoColor=white" alt="Nginx" />
  <a href="https://www.gnu.org/licenses/gpl-3.0.html"><img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" /></a>
</p>

---

## 简介

**Fonu** 是一款主要为 **飞牛 fnOS** 编写的反代与管理工具，帮助你在 NAS 上快速搭建稳定的公网访问能力：通过 Web 界面管理 Nginx 反向代理、自动同步 DDNS、申请与续期 Let's Encrypt 证书，并在一个仪表盘里查看服务状态、访问日志与流量统计。

无需手写 Nginx 配置，也无需在多个工具之间切换。当前开发与测试环境以飞牛 fnOS 为主，**群晖、威联通、自建 Linux 等其他环境尚未充分测试**，部署前请自行验证。

## 功能特性

| 模块           | 说明                                                                                           |
| -------------- | ---------------------------------------------------------------------------------------------- |
| **反向代理**   | 多域名、多端口、HTTP/HTTPS、自动重定向；实时访问日志、流量统计、当前连接 IP                    |
| **DDNS**       | 支持 Cloudflare、DNSPod、阿里云、腾讯云、火山引擎、华为云 DNS；单任务多根域名，自动同步公网 IP         |
| **HTTPS 证书** | ACME 自动申请与续期；证书/私钥/ZIP 下载；按证书配置本机目录映射或 SSH（SFTP）上传与重载命令；申请进度实时日志 |
| **仪表盘**     | 公网 IP、域名、证书、服务状态；**访问统计**（SQLite：请求、独立 IP、拦截、访问地图）；**异常**（5xx / 4xx、耗时、慢请求）；趋势与最近 30 条访问 |
| **日志中心**   | 系统日志、Nginx 访问日志（含 **拦截筛选**、来源 IP **归属地**）、Nginx 错误日志；分页筛选与自动刷新 |
| **内网穿透**   | FRP 客户端：Nginx Web 网关穿透 + TCP/UDP 端口隧道；连接设置与隧道可分开保存后启动 |
| **系统设置**   | 常规 / 通知 / 安全 / 高级 / 版本；访问统计保留与归属地；邮件/Webhook/Telegram 告警、备份与恢复 |
| **其他**       | 深色模式、配置导出/导入、GitHub Release 更新提示                                               |

## 界面展示

<table>
  <tr>
    <td align="center" width="50%">
      <b>仪表盘</b><br>
      <a href="docs/screenshots/dashboard.png"><img src="docs/screenshots/dashboard.png" alt="仪表盘" width="100%" /></a>
    </td>
    <td align="center" width="50%">
      <b>DDNS</b><br>
      <a href="docs/screenshots/ddns.png"><img src="docs/screenshots/ddns.png" alt="DDNS" width="100%" /></a>
    </td>
  </tr>
  <tr>
    <td align="center">
      <b>HTTPS 证书</b><br>
      <a href="docs/screenshots/certificates.png"><img src="docs/screenshots/certificates.png" alt="HTTPS 证书" width="100%" /></a>
    </td>
    <td align="center">
      <b>HTTPS 证书 · 申请向导</b><br>
      <a href="docs/screenshots/certificates-apply.png"><img src="docs/screenshots/certificates-apply.png" alt="证书申请" width="100%" /></a>
    </td>
  </tr>
  <tr>
    <td align="center">
      <b>反向代理</b><br>
      <a href="docs/screenshots/proxy.png"><img src="docs/screenshots/proxy.png" alt="反向代理" width="100%" /></a>
    </td>
    <td align="center">
      <b>反向代理 · 规则详情</b><br>
      <a href="docs/screenshots/proxy-detail.png"><img src="docs/screenshots/proxy-detail.png" alt="反向代理规则详情" width="100%" /></a>
    </td>
  </tr>
  <tr>
    <td align="center">
      <b>反向代理 · 规则配置</b><br>
      <a href="docs/screenshots/proxy-rule-basic.png"><img src="docs/screenshots/proxy-rule-basic.png" alt="反向代理规则配置" width="100%" /></a>
    </td>
    <td align="center">
      <b>反向代理 · 安全设置</b><br>
      <a href="docs/screenshots/proxy-rule-security.png"><img src="docs/screenshots/proxy-rule-security.png" alt="反向代理安全设置" width="100%" /></a>
    </td>
  </tr>
  <tr>
    <td align="center">
      <b>反向代理 · Nginx 配置</b><br>
      <a href="docs/screenshots/proxy-rule-nginx.png"><img src="docs/screenshots/proxy-rule-nginx.png" alt="反向代理 Nginx 配置" width="100%" /></a>
    </td>
     <td align="center" colspan="2">
      <b>日志中心</b><br>
      <a href="docs/screenshots/logs.png"><img src="docs/screenshots/logs.png" alt="日志中心" width="100%" /></a>
    </td>
  </tr>
  <tr>
  <td align="center">
      <b>内网穿透 · Web 网关</b><br>
      <a href="docs/screenshots/frp.png"><img src="docs/screenshots/frp.png" alt="内网穿透 Web 网关" width="100%" /></a>
    </td>
    <td align="center" colspan="2">
      <b>内网穿透 · TCP 转发</b><br>
      <a href="docs/screenshots/frp-tcp.png"><img src="docs/screenshots/frp-tcp.png" alt="内网穿透 TCP 转发" width="100%" /></a>
    </td>
  </tr>
  <tr>
    <td align="center">
      <b>系统设置</b><br>
      <a href="docs/screenshots/settings.png"><img src="docs/screenshots/settings.png" alt="系统设置" width="100%" /></a>
    </td>
    <td align="center">
      <b>系统设置 · 高级</b><br>
      <a href="docs/screenshots/settings-advanced.png"><img src="docs/screenshots/settings-advanced.png" alt="系统设置高级" width="100%" /></a>
    </td>
  </tr>
</table>

## 技术栈

| 层级         | 技术                                                                   |
| ------------ | ---------------------------------------------------------------------- |
| **后端**     | Go 1.27、标准库 HTTP、SQLite（modernc.org/sqlite）                     |
| **反向代理** | 内置 Nginx（动态生成配置、热重载）                                     |
| **证书**     | go-acme/lego（Let's Encrypt）                                          |
| **DDNS**     | Cloudflare / DNSPod / 阿里云 / 腾讯云 / 火山引擎 / 华为云 DNS API               |
| **内网穿透** | 内置 frpc（v0.71.x）；Web 网关穿透 Fonu Nginx，另支持 TCP/UDP 远程端口映射 |
| **前端**     | Vue 3、TypeScript、Vite、Naive UI、ECharts                             |
| **部署**     | Docker 多架构镜像（amd64 / arm64）、飞牛原生 FPK、GitHub Actions CI    |

## 部署

历史版本见 [GitHub Releases](https://github.com/O96u/Fonu/releases)（含 **v1.3.11** 的 amd64 / arm64 `.fpk` 与 Docker 镜像）。变更说明见 [CHANGELOG.md](CHANGELOG.md)。

Docker 镜像：[hub.docker.com/r/muxui/fonu](https://hub.docker.com/r/muxui/fonu)

### 飞牛 fnOS 原生 FPK（推荐）

从 Release **Assets** 下载对应架构的 `.fpk`（勿用 Actions Artifacts 的 zip）。内置 `fonu`、源码编译的 **nginx 1.30.x**、`frpc`。两个包的应用名都是 `fonu`，**只装一个**；后装的会替换已安装的 Fonu，数据仍在 `/var/apps/fonu`。

| 包 | 权限 | 怎么选 |
| ---- | ---- | ---- |
| `fonu_1.3.11_amd64.fpk`、`fonu_1.3.11_arm64.fpk` | 应用用户 `fonu`（`run-as: package`） | 默认。证书映射和其他目录在应用设置「访问权限」里授权。这个包可以提交飞牛应用中心。 |
| `fonu_1.3.11_amd64_root.fpk`、`fonu_1.3.11_arm64_root.fpk` | `root`（`run-as: root`） | **不上架飞牛商店。** 第三方 root 包无法在应用中心发布，只在 GitHub Release 提供。进程以 root 运行，能写系统目录、监听特权端口，风险也更大，请自行决定要不要装。 |

| 入口 | 默认地址（安装向导可改） |
| ---- | ------------------------ |
| 管理后台 | 飞牛桌面（管理员一键登录），或 `http://<NAS-IP>:6893` |
| HTTP 反代 | `http://<NAS-IP>:18080` |
| HTTPS 反代 | `https://<NAS-IP>:9443` |

- 安装向导可设管理员账号与上述端口；共享目录在 **应用文件 / fonu** 下的 `etc` / `www` / `certs`（可选，见下）
- **运行数据**（数据库、证书工作副本、Nginx 配置、日志）在 **`/var/apps/fonu/var/`**（`@appdata`），**不会**自动出现在「应用文件」里
- 证书 **目录映射** 若要在文件管理器可见：目标填 **应用文件 / fonu/certs** 对应的 Linux 绝对路径，或在应用设置 **访问权限** 中添加文件夹；勿填 `/etc/...` 或飞牛系统证书目录
- 更完整的 FPK 说明、Docker 迁移、证书映射步骤：[packaging/fonu-fpk/README.md](packaging/fonu-fpk/README.md)

### 历史部署参考 · Docker · Host 模式

`latest` 已指向 v3，旧版恢复请核对原镜像的固定版本标签，不要直接使用 latest。以下以历史 v1.3.11 为例。

飞牛系统已占用 **80/443**，使用 **host 网络** + **高位反代端口**，避免与系统 Nginx 冲突。

```bash
docker run -d \
  --name fonu \
  --net=host \
  -v ./data:/data \
  --restart unless-stopped \
  muxui/fonu:1.3.11
```

| 入口               | 地址                    |
| ------------------ | ----------------------- |
| 管理后台           | `http://<NAS-IP>:6893`  |
| HTTP 反代（默认）  | `http://<NAS-IP>:18080` |
| HTTPS 反代（默认） | `https://<NAS-IP>:9443` |

- `./data` 挂载后自动作为数据目录，存放数据库、Nginx 配置、证书与日志
- 飞牛系统已占用 80/443，容器默认反代端口为 `18080`、`9443`，可通过环境变量修改

<details>
<summary>Docker Compose（历史恢复参考）</summary>

执行前请检查 Compose 镜像配置并固定为备份对应的历史版本，不要使用 latest。

```bash
FONU_SESSION_SECRET=your-secret docker compose up -d
```

本地从源码构建镜像：

```bash
FONU_SESSION_SECRET=your-secret docker compose up -d --build
```

</details>

### Docker 管理后台 HTTPS

默认仍为 HTTP。需要原生 HTTPS 时，将已有 PEM 证书链（fullchain.pem）和对应私钥（privkey.pem）只读挂载至容器，并同时配置两个环境变量。无需新增反向代理规则。

```bash
docker run -d \
  --name fonu \
  --net=host \
  -v ./data:/data \
  -v ./console-tls:/console-tls:ro \
  -e FONU_TLS_CERT_FILE=/console-tls/fullchain.pem \
  -e FONU_TLS_KEY_FILE=/console-tls/privkey.pem \
  --restart unless-stopped \
  muxui/fonu:1.3.11
```

使用 Compose 时，在原有 `volumes` 列表中增加 `./console-tls:/console-tls:ro`，并在 `.env` 中设置：

```dotenv
FONU_TLS_CERT_FILE=/console-tls/fullchain.pem
FONU_TLS_KEY_FILE=/console-tls/privkey.pem
```

重新创建容器后，访问 `https://你的证书域名:6893`（或 FONU_LISTEN 指定的端口）。同一管理端口不再接受普通 HTTP，业务反代 18080/9443 不受影响。TLS 最低版本为 1.2，登录 Cookie 自动使用 Secure。证书必须匹配访问域名或 IP，客户端必须信任签发者；自签名证书不会自动获得浏览器信任。

只配置一个文件、文件不可读或证书私钥不匹配时，程序拒绝启动，不会回退到 HTTP。替换/续期证书后需重启容器以加载新证书。本地容器健康检查使用 HTTPS 时仅探测服务存活，不校验回环地址证书域名。

已有容器升级时保留原有数据卷及密钥配置，不要删除数据卷。未配置上述两个变量的 Docker/FPK 用户无需调整。

### 从 Docker 迁到 FPK

1. 停 Docker 版，安装 FPK，将原 volume **`/data` 内容复制到** `/var/apps/fonu/var/`。
2. 备份导入（设置页 tar.gz）**不含**加密密钥：DDNS / 通知里的 Token 需在界面 **重新保存**，或把 Docker 的 `FONU_SESSION_SECRET` 写入 `/var/apps/fonu/etc/session_secret` 后重启。
3. 检查 `/var/apps/fonu/etc/fonu.env`：删除 `FONU_DATA_DIR=...@appdata...`、`FONU_NGINX_MIME_TYPES=/etc/nginx/...` 等 Docker 残留行；重启后在 **反向代理** 保存一次以重生成 Nginx 配置。

详见 [packaging/fonu-fpk/README.md](packaging/fonu-fpk/README.md)「从 Docker 迁到原生 FPK」一节。

### 首次登录

1. 访问 `http://<NAS-IP>:6893/setup`，自定义管理员用户名和密码（需确认密码，至少 8 位）
2. 飞牛 FPK 可在安装向导中预先设置账号和端口（管理后台 / HTTP / HTTPS）；需要访问 NAS 其他文件夹时，在应用设置「访问权限」中添加
3. 之后可在 **设置** 中修改用户名和密码

### FRP 内网穿透（无公网 IP）

适用于无法端口映射、无公网 IPv4 的场景。Fonu 内置 **frpc**，在 **内网穿透** 页面统一管理：

- **Web 网关**：外网 HTTP/HTTPS 经 VPS 上的 frps 中转至本地 Fonu Nginx（默认 `18080` / `9443`），域名分流、证书、访问控制、日志仍由 Nginx 处理
- **端口转发（TCP/UDP）**：将 VPS 远程端口映射到内网服务（如 SSH、数据库、DNS/游戏等 UDP）；可与 Web 网关同时启用，纯端口穿透可不配置 Web 域名
- **连接设置**：填写 frps 地址、端口、Token、TLS；可先保存连接信息，待配置 Web 域名或端口隧道后再启动 frpc

**Web 流量路径**：用户 → DNS（解析到 VPS）→ frps → frpc → Fonu Nginx → 内网服务

**端口转发流量路径**：用户 → VPS 公网 IP:远程端口 → frps → frpc → 内网 `IP:端口`（TCP 或 UDP）

#### 1. VPS 部署 frps

在具有公网 IP 的 VPS 上安装 [frp](https://github.com/fatedier/frp)（建议 **v0.71.x**，与 Fonu 内置 frpc 同版本）。Fonu **高级设置** 中可查看根据当前连接与端口隧道自动生成的 `frps.toml` 参考（含 `allowPorts` 等）。

典型 Web 网关示例：

```toml
bindAddr = "0.0.0.0"
bindPort = 7000

auth.method = "token"
auth.token = "your-secret-token"

vhostHTTPPort = 80
vhostHTTPSPort = 443
```

启动：`frps -c frps.toml`。安全组/防火墙需放行 **7000**（控制连接）、**80/443**（Web 虚拟主机），以及 **隧道远程端口**（在 Fonu 添加规则后按提示放行；UDP 隧道需在防火墙同时放行对应端口的 UDP）。

#### 2. Fonu 配置 frpc

在侧栏 **内网穿透** 页面：

1. **连接设置**：FRP 服务器地址 / 端口（默认 7000）、与 frps 一致的 Token、是否启用 TLS
2. **Web 穿透**：从反向代理同步域名，或手动维护「已同步域名」；保存后创建 HTTP → Nginx HTTP 端口、HTTPS → Nginx HTTPS 端口隧道
3. **端口穿透**：添加隧道并选择 TCP 或 UDP（名称、VPS 远程端口、内网目标地址），可单独启停

启用内网穿透并保存后，Fonu 自动生成 `frpc.toml` 并启动 frpc。**运行日志** Tab 与 **日志中心 → FRP** 可查看 frpc 输出。

#### 3. DNS 与证书

- **DDNS**：启用 FRP 后，Web 域名应解析到 **VPS 公网 IP**，而非 NAS IP（DDNS 页会有提示）
- **HTTPS 证书**：Web 网关推荐继续使用 **DNS-01** 验证（Cloudflare、阿里云、腾讯云、DNSPod、火山引擎、华为云等已支持）；证书仍在 NAS 侧 Nginx 终结
- **纯端口穿透**：无需为 TCP/UDP 隧道单独配置域名证书

## 环境变量

| 变量                    | 默认值                    | 说明                                       |
| ----------------------- | ------------------------- | ------------------------------------------ |
| `FONU_LISTEN`           | `:6893`                   | 管理后台监听地址                           |
| `FONU_TLS_CERT_FILE` | 空 | 管理后台 HTTPS PEM 证书链路径 |
| `FONU_TLS_KEY_FILE` | 空 | 管理后台 HTTPS PEM 私钥路径 |
| `FONU_DATA_DIR`         | `/data`                   | 数据目录（数据库、Nginx 配置、证书、日志） |
| `FONU_SESSION_SECRET`   | `change-me-in-production` | 会话加密密钥，生产环境请自行修改           |
| `FONU_NGINX_HTTP_PORT`  | `80`                      | 新建 HTTP 反代规则的默认监听端口           |
| `FONU_NGINX_HTTPS_PORT` | `443`                     | 新建 HTTPS 反代规则的默认监听端口          |
| `FONU_NGINX_BIN`        | `nginx`                   | Nginx 可执行文件路径（本地开发可指定）     |
| `FONU_FRPC_BIN`         | `frpc`                    | frpc 可执行文件路径（Docker 镜像内置）     |
| `FONU_FRP_PID`          | `{DATA_DIR}/frp/frpc.pid` | frpc 进程 PID 文件路径                     |

## 注意事项

1. **生产环境务必设置** `FONU_SESSION_SECRET`，不要使用默认值。
2. **端口冲突**：宿主机已有 Nginx（如飞牛系统）占用 80/443 时，不要让 Fonu 反代规则监听 80/443；使用 `18080/9443` 或 host 模式 + 环境变量。
3. **已有反代规则**：修改 `FONU_NGINX_HTTP_PORT` / `FONU_NGINX_HTTPS_PORT` 后，**不会自动更新**数据库中已有规则的端口，需在反代页手动修改并保存。
4. **访问日志**：仅统计经 Fonu Nginx 反代的域名流量，不包含管理后台 `:6893` 的请求。
5. **证书与 DNS**：HTTPS 申请前请确保域名 DNS 已解析到本机，且 DDNS 凭证能管理对应根域。**目录映射** 目标须为进程可写路径——Docker 请将宿主机目录 **挂载进容器**；FPK 请用 **应用文件 / fonu/certs** 或应用设置 **访问权限** 中的目录（步骤见 [packaging/fonu-fpk/README.md](packaging/fonu-fpk/README.md)）。
6. **数据持久化**：Docker 挂载 volume 到 `FONU_DATA_DIR`（默认 `/data`）；FPK 数据在 `/var/apps/fonu/var/`，卸载可选删除全部数据。
7. **备份**：设置页导出/导入为 `fonu.db` + `nginx` + `certs` 打包；**不含** `FONU_SESSION_SECRET`，跨环境恢复后敏感项可能需重填。也可直接备份整个数据目录。

## 本地开发

```bash
# 前端热更新
cd web && npm ci && npm run dev

# 后端（需先把 web/dist 复制到 cmd/fonu/web/dist）
cd web && npm run build
go run ./cmd/fonu

# 测试
go test ./...
cd web && npm run typecheck
```

发版版本号以 Git tag 与 `web/package.json` 为准（当前 **1.3.11**）；Docker / CI 通过构建参数注入，本地 `go run` 默认显示 `dev`。

## 开源协议

本项目采用 [GPL-3.0](https://www.gnu.org/licenses/gpl-3.0.html) 开源。


### 加密密钥与备份安全

新安装未设置 `FONU_SESSION_SECRET` 时自动在数据目录生成 `.secret_key`（权限 0600）。显式设置环境变量优先。升级旧数据库时保留旧默认密钥以免已有凭据失效，并记录警告；旧实例应在安全备份后迁移凭据，不要直接更换密钥。新格式备份包含本地生成的密钥和证书私钥，请妥善保护。使用显式环境变量的实例恢复时仍需提供原密钥；旧格式备份不包含密钥，跨实例恢复前请确认源密钥。HTTPS 反向代理部署可设置 `FONU_SECURE_COOKIE=true`（仅在浏览器通过 HTTPS 访问时启用）。

升级说明：会话令牌改为 SHA-256 摘要存储，升级后已有登录会话失效，需要重新登录；其他业务数据不受影响。

FPK 原有 `session_secret` 继续兼容；使用历史公开默认密钥的实例在启动时自动事务化重新加密已知凭据，失败时停止启动并保留原数据。请升级前备份数据目录及 FPK 配置目录。
