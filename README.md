<p align="center"><img src="web/src/assets/brand/logo.png" alt="Fonu" width="96" /></p>
<h1 align="center">Fonu</h1>
<p align="center"><strong>让 NAS 访问更简单</strong></p>
<p align="center">面向飞牛 fnOS 的 Go 原生反向代理工具</p>

<p align="center">
  <a href="https://github.com/O96u/Fonu/releases"><img src="https://img.shields.io/github/v/release/O96u/Fonu?include_prereleases&style=flat-square&label=Release" alt="Release" /></a>
  <a href="https://hub.docker.com/r/muxui/fonu"><img src="https://img.shields.io/badge/Docker%20Hub-muxui%2Ffonu-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Hub" /></a>
  <img src="https://img.shields.io/badge/平台-fnOS-10b981?style=flat-square" alt="fnOS" />
  <img src="https://img.shields.io/badge/架构-amd64%20%7C%20arm64-64748b?style=flat-square" alt="amd64 arm64" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" /></a>
</p>

Fonu 是一款面向飞牛 fnOS 的轻量级 Go 原生反向代理管理应用，支持 FRP 内网穿透。通过可视化配置，将 NAS、影音服务、容器及其他内网应用映射至自有域名，实现便捷的 HTTP/HTTPS 访问。内置 Go 原生网关与 Coraza + OWASP CRS，无需额外反代进程。 同时集成 DDNS、HTTPS 证书管理、访问与安全分析、消息通知及备份恢复。

> **版本提醒：v3 是基于 Go 原生反向代理重新构建的版本，目前仍处于 Beta 测试阶段，非正式版，不建议普通用户更新。**
> 日常使用请继续安装或保留 [v2 正式版](https://github.com/O96u/Fonu/releases/latest)。如需体验 v3，请先完整备份，在独立测试环境使用，避免直接替换生产服务。

## 功能特性

<table>
  <thead>
    <tr><th width="120">模块</th><th>功能</th></tr>
  </thead>
  <tbody>
    <tr><td width="120">仪&#8288;表&#8288;盘</td><td>IPv4/IPv6、访问与安全分析、服务状态、CPU 和内存监控</td></tr>
    <tr><td width="120">DDNS</td><td>多域名、多记录、自动同步 IPv4/IPv6；支持阿里云、Cloudflare、DNSPod、腾讯云、火山引擎、华为云、百度云、DNSHE</td></tr>
    <tr><td width="120">证&#8288;书&#8288;管&#8288;理</td><td>ACME 申请、导入、自动续签、本地与 SSH/SFTP 部署</td></tr>
    <tr><td width="120">反&#8288;向&#8288;代&#8288;理</td><td>HTTP/HTTPS、多域名、多端口、服务分组、发现服务、访问控制、流量统计</td></tr>
    <tr><td width="120">WAF 防护</td><td>独立工作区：Coraza + OWASP CRS、命名规则组与服务绑定、防护等级、请求体策略、临时封禁、IP / 地域访问控制及安全事件（地域限制独立于 WAF 模式）</td></tr>
    <tr><td width="120">内&#8288;网&#8288;穿&#8288;透</td><td>FRP Web 网关、TCP/UDP 隧道、连接诊断</td></tr>
    <tr><td width="120">日&#8288;志&#8288;中&#8288;心</td><td>系统、访问、WAF、FRP 日志，实时查看、筛选和导出</td></tr>
    <tr><td width="120">系&#8288;统&#8288;设&#8288;置</td><td>主题、账户安全、日志统计、备份恢复；邮件、Webhook、Telegram、企业微信、飞书通知</td></tr>
  </tbody>
</table>

## 界面展示

以下为 v2 历史界面参考，v3 的 WAF 与网关状态页面以实际测试版为准。

<table>
  <tr>
    <td width="50%" align="center"><b>仪表盘</b><br><a href="docs/screenshots/v2/dashboard.png"><img src="docs/screenshots/v2/dashboard.png" alt="仪表盘" width="100%" /></a></td>
    <td width="50%" align="center"><b>DDNS</b><br><a href="docs/screenshots/v2/ddns.png"><img src="docs/screenshots/v2/ddns.png" alt="DDNS" width="100%" /></a></td>
  </tr>
  <tr>
    <td width="50%" align="center"><b>证书管理</b><br><a href="docs/screenshots/v2/certificates.png"><img src="docs/screenshots/v2/certificates.png" alt="证书管理" width="100%" /></a></td>
    <td width="50%" align="center"><b>反向代理</b><br><a href="docs/screenshots/v2/proxy.png"><img src="docs/screenshots/v2/proxy.png" alt="反向代理" width="100%" /></a></td>
  </tr>
  <tr>
    <td width="50%" align="center"><b>内网穿透</b><br><a href="docs/screenshots/v2/frp.png"><img src="docs/screenshots/v2/frp.png" alt="内网穿透" width="100%" /></a></td>
    <td width="50%" align="center"><b>日志中心</b><br><a href="docs/screenshots/v2/logs.png"><img src="docs/screenshots/v2/logs.png" alt="日志中心" width="100%" /></a></td>
  </tr>
  <tr>
    <td width="50%" align="center"><b>系统设置</b><br><a href="docs/screenshots/v2/settings.png"><img src="docs/screenshots/v2/settings.png" alt="系统设置" width="100%" /></a></td>
    <td width="50%" align="center"><b>主题外观</b><br><a href="docs/screenshots/v2/appearance.png"><img src="docs/screenshots/v2/appearance.png" alt="主题外观" width="100%" /></a></td>
  </tr>
</table>

## 技术栈

| 层级 | 技术 |
| --- | --- |
| 后端 | Go 1.27、标准库 HTTP、SQLite（modernc.org/sqlite） |
| 前端 | Vue 3.5、TypeScript 5.9、Vite 6、Naive UI 2、ECharts 6、CodeMirror 6 |
| 反向代理 | Go 标准库反代 + Coraza / OWASP CRS |
| 证书 | go-acme/lego v4（ACME）、SFTP |
| 内网穿透 | FRP 0.72 系列 |
| 构建与部署 | Node.js 22、pnpm 10、GitHub Actions、fnOS FPK、Docker（amd64 / arm64） |

## 安装部署

### 飞牛 fnOS（推荐）

普通用户请从 [正式版 Release](https://github.com/O96u/Fonu/releases/latest) 下载 FPK。仅测试用户从 [Releases](https://github.com/O96u/Fonu/releases) 选择 v3 Beta，按 NAS 架构在飞牛应用中心手动安装。

| 文件 | 适用场景 |
| --- | --- |
| `fonu_<version>_amd64.fpk` / `fonu_<version>_arm64.fpk` | 普通权限包，推荐日常使用 |
| `fonu_<version>_amd64_root_unsigned.fpk` / `fonu_<version>_arm64_root_unsigned.fpk` | 确需 root 权限的场景；风险更高，仅 GitHub 提供 |

两种权限包使用同一应用名，只需安装其中一个。默认数据目录为 `/var/apps/com.muxui.fonu/var/`。证书部署至其他目录时，请先授予应用访问权限。

详细安装、权限与迁移说明见 [FPK 部署文档](packaging/fonu-fpk/README.md)。

从 beta.22 起的 v3 Release 工作流构建四个 FPK：普通 AMD64/ARM64 使用 fnpack 1.3.3 开发者证书签名（飞牛商店送审候选），Root AMD64/ARM64 始终使用 --nosign，仅在 GitHub 分发。未签名 Root 包可能被系统拒绝安装；签名不等于商店审核通过。飞牛真机验签及迁移仍需验证，详见 [签名迁移](docs/fnos-signing.md)。v2 不受影响。

### Docker 部署

> **v3 目前仅提供 FPK 测试版，暂不提供 Docker 镜像。** `muxui/fonu:latest` 当前仍是 v2 正式版；现阶段 Docker 安装请参照 [v2 Docker 部署文档](https://github.com/O96u/Fonu/blob/v2/docs/docker-deployment.md)。以下为 v3 后续正式开放 Docker 部署时使用的配置，镜像地址保持不变。请勿将 v3 测试数据交给当前 v2 镜像。

#### Docker Compose（推荐）

将下列内容保存为 `docker-compose.yml`，也可使用仓库根目录的 [docker-compose.yml](docker-compose.yml)。

```yaml
services:
  fonu:
    image: muxui/fonu:latest
    container_name: fonu
    restart: unless-stopped
    init: true
    stop_grace_period: 30s
    security_opt:
      - no-new-privileges:true
    network_mode: host
    volumes:
      - fonu-data:/data
    environment:
      FONU_DATA_DIR: /data
      FONU_LISTEN: "${FONU_LISTEN:-:6893}"

volumes:
  fonu-data:
```

```bash
docker compose pull
docker compose up -d
```

#### Docker Run

```bash
docker run -d \
  --name fonu \
  --network host \
  --restart unless-stopped \
  --init \
  --stop-timeout 30 \
  --security-opt no-new-privileges:true \
  -v fonu-data:/data \
  -e FONU_LISTEN=:6893 \
  muxui/fonu:latest
```

两种方式任选其一。访问 `http://<NAS-IP>:6893` 初始化管理员，反代端口在管理后台按服务配置。更新时保留原数据目录、卷、Compose 项目名及自定义配置，不执行 `docker compose down -v`。

加密密钥由程序自动生成并持久化。旧实例如曾显式设置密钥，升级时继续使用原值以免已有加密凭据无法解密。

完整部署、更新及备份说明见 [Docker 部署文档](docs/docker-deployment.md)。

## 常用环境变量

| 变量 | 说明 |
| --- | --- |
| `FONU_LISTEN` | 管理后台监听地址，默认 `:6893` |
| `FONU_DATA_DIR` | 数据目录，Docker 默认 `/data` |
| `FONU_TLS_CERT_FILE` / `FONU_TLS_KEY_FILE` | 管理后台 HTTPS 证书链及私钥路径 |

## 本地开发

自行编译 Docker 镜像可使用 `docker compose -f docker-compose.build.yml up -d --build`，无需修改正式部署 Compose 文件。

推荐 Linux / WSL2 环境，准备 Go 1.27（以 go.mod 为准）、Node.js 22、pnpm 10；测试 FRP 时另需 frpc。

```bash
git clone -b v3 https://github.com/O96u/Fonu.git
cd Fonu
corepack enable
cd web
pnpm i
pnpm run build
cd ..
mkdir -p cmd/fonu/web/dist
cp -a web/dist/. cmd/fonu/web/dist/
```

终端一：在仓库根目录启动后端，使用独立开发数据目录和非特权端口。

```bash
FONU_DATA_DIR="$PWD/.data-dev" FONU_LISTEN=127.0.0.1:6893 \
  go run ./cmd/fonu
```

终端二：启动前端热更新。

```bash
cd web
pnpm run dev -- --host 127.0.0.1
```

访问 http://localhost:5173 开发界面，API 由 Vite 转发至 6893。后端代码修改后重启 Go 进程；前端无需反复打包。仅测试整合部署时重新执行前端 build 并复制 dist，再访问 http://127.0.0.1:6893。

```bash
go test ./...
```

日常提交不触发发布。需要测试包或发版时使用 Actions 中的 Release 手动入口，或推送新版本 Tag。

## 开源协议

[GPL-3.0](LICENSE)

> 从 v2 迁移：Docker/独立部署须先停止旧反代，按 [升级说明](docs/v3-upgrade.md) 处理旧配置，并在 v2 正常完成未提交的配置发布、转换手写配置后备份升级。新备份仅包含原生运行数据；历史目录不自动删除，详见 [升级说明](docs/v3-upgrade.md)。

> v3 beta.22 起使用应用标识 `com.muxui.fonu`，旧包不能直接覆盖升级。请参照 [应用标识迁移](docs/fpk-identity-migration.md)。v2 和 Docker 数据目录保持原样。
