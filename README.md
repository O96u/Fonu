<p align="center"><img src="web/src/assets/brand/logo.png" alt="Fonu" width="96" /></p>
<h1 align="center">Fonu</h1>
<p align="center"><strong>让 NAS 访问更简单</strong></p>
<p align="center">面向飞牛 fnOS 的 Go 原生反向代理工具</p>

<p align="center">
  <a href="https://github.com/O96u/Fonu/releases/latest"><img src="https://img.shields.io/github/v/release/O96u/Fonu?style=flat-square&label=Release" alt="Release" /></a>
  <a href="https://hub.docker.com/r/muxui/fonu"><img src="https://img.shields.io/badge/Docker%20Hub-muxui%2Ffonu-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Hub" /></a>
  <img src="https://img.shields.io/badge/平台-fnOS-10b981?style=flat-square" alt="fnOS" />
  <img src="https://img.shields.io/badge/架构-x86_64%20%7C%20arm64-64748b?style=flat-square" alt="x86_64 arm64" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square" alt="GPL-3.0" /></a>
</p>

<p align="center">
  Fonu 是一款面向飞牛 fnOS 的轻量级反向代理管理工具。<br>
  集成 DDNS、HTTPS 证书管理、WAF 安全防护及 FRP 内网穿透，<br>
  轻松实现内网服务的域名访问与统一管理。
</p>

<p align="center">
  <strong>
    <a href="https://github.com/O96u/Fonu/releases/latest">下载正式版</a> ·
    <a href="docs/docker-deployment.md">Docker 部署</a> ·
    <a href="docs/README.md">使用文档</a> ·
    <a href="docs/v3-upgrade.md">升级指南</a> ·
    <a href="https://github.com/O96u/Fonu/issues">问题反馈</a>
  </strong>
</p>

<p align="center"><strong>v3 为唯一维护主线，v1 / v2 已停止维护。</strong> 旧版仅供历史查阅，建议备份后迁移至 v3。</p>
<p align="center"><a href="docs/maintenance-branches.md">版本维护策略</a> · <a href="docs/v3-upgrade.md">旧版迁移指南</a></p>

<h2 align="center">功能特性</h2>

<div align="center">
<table>
  <thead>
    <tr><th width="120" align="center">模块</th><th align="left">功能</th></tr>
  </thead>
  <tbody>
    <tr><td width="120" align="center">仪表盘</td><td>IPv4/IPv6、访问与安全分析、服务状态、CPU 和内存监控</td></tr>
    <tr><td width="120" align="center">DDNS</td><td>多域名、多记录、自动同步 IPv4/IPv6；支持阿里云、Cloudflare、DNSPod、腾讯云、火山引擎、华为云、百度云、DNSHE</td></tr>
    <tr><td width="120" align="center">证书管理</td><td>ACME 申请、导入、自动续签、本地与 SSH/SFTP 部署</td></tr>
    <tr><td width="120" align="center">反向代理</td><td>HTTP/HTTPS、多域名、多端口、服务分组、发现服务、访问控制、流量统计</td></tr>
    <tr><td width="120" align="center">WAF 防护</td><td>独立工作区：Coraza + OWASP CRS、命名规则组与服务绑定、防护等级、请求体策略、临时封禁、IP / 地域访问控制及安全事件（地域限制独立于 WAF 模式）</td></tr>
    <tr><td width="120" align="center">内网穿透</td><td>FRP Web 网关、TCP/UDP 隧道、连接诊断</td></tr>
    <tr><td width="120" align="center">日志中心</td><td>系统、访问、WAF、FRP 日志，实时查看、筛选和导出</td></tr>
    <tr><td width="120" align="center">系统设置</td><td>主题、账户安全、日志统计、备份恢复；邮件、Webhook、Telegram、企业微信、飞书通知</td></tr>
  </tbody>
</table>
</div>

<h2 align="center">界面展示</h2>

<p align="center">v3 正式版界面，点击图片查看大图。</p>

<div align="center">
<table>
  <tr>
    <td width="50%" align="center"><b>仪表盘</b><br><a href="docs/screenshots/v3/01-dashboard.png"><img src="docs/screenshots/v3/01-dashboard.png" alt="仪表盘" width="100%" /></a></td>
    <td width="50%" align="center"><b>动态域名</b><br><a href="docs/screenshots/v3/02-ddns.png"><img src="docs/screenshots/v3/02-ddns.png" alt="动态域名" width="100%" /></a></td>
  </tr>
  <tr>
    <td width="50%" align="center"><b>证书管理</b><br><a href="docs/screenshots/v3/03-certificates.png"><img src="docs/screenshots/v3/03-certificates.png" alt="证书管理" width="100%" /></a></td>
    <td width="50%" align="center"><b>反向代理 · 端口视图</b><br><a href="docs/screenshots/v3/04-proxy-ports.png"><img src="docs/screenshots/v3/04-proxy-ports.png" alt="反向代理 · 端口视图" width="100%" /></a></td>
  </tr>
  <tr>
    <td width="50%" align="center"><b>反向代理 · 服务视图</b><br><a href="docs/screenshots/v3/05-proxy-services.png"><img src="docs/screenshots/v3/05-proxy-services.png" alt="反向代理 · 服务视图" width="100%" /></a></td>
    <td width="50%" align="center"><b>内网穿透</b><br><a href="docs/screenshots/v3/06-frp.png"><img src="docs/screenshots/v3/06-frp.png" alt="内网穿透" width="100%" /></a></td>
  </tr>
  <tr>
    <td width="50%" align="center"><b>WAF 防护</b><br><a href="docs/screenshots/v3/07-waf.png"><img src="docs/screenshots/v3/07-waf.png" alt="WAF 防护" width="100%" /></a></td>
    <td width="50%" align="center"><b>系统设置</b><br><a href="docs/screenshots/v3/08-settings.png"><img src="docs/screenshots/v3/08-settings.png" alt="系统设置" width="100%" /></a></td>
  </tr>
</table>
</div>

## 技术栈

| 层级 | 技术 |
| --- | --- |
| 后端 | Go 1.27、标准库 HTTP、SQLite（modernc.org/sqlite） |
| 前端 | Vue 3.5、TypeScript 5.9、Vite 6、Naive UI 2、ECharts 6、CodeMirror 6 |
| 反向代理 | Go 标准库反代 + Coraza / OWASP CRS |
| 证书 | go-acme/lego v4（ACME）、SFTP |
| 内网穿透 | FRP 0.72 系列 |
| 构建与部署 | Node.js 22、pnpm 10、GitHub Actions、fnOS FPK、Docker（x86_64 / arm64） |

## 安装部署

### 飞牛 fnOS（推荐）

从 [最新正式版 Release](https://github.com/O96u/Fonu/releases/latest) 下载对应架构的 FPK，在飞牛应用中心手动安装。应用商店上架状态以实际审核结果为准。

| 文件 | 适用场景 |
| --- | --- |
| `fonu_<version>_x86_64.fpk` / `fonu_<version>_arm64.fpk` | 普通签名版，推荐日常使用 |
| `fonu_<version>_x86_64_root_unsigned.fpk` / `fonu_<version>_arm64_root_unsigned.fpk` | Root 未签名版，仅在确需特权时使用；系统可能限制安装 |

后续版本统一使用 `x86_64` 命名 Intel/AMD 64 位安装包；历史版本可能仍使用 `amd64`，两者为同一架构。

两种权限包使用同一包名 `fonu`、显示名称 `Fonu反代`，二选一安装。默认数据目录为 `/var/apps/fonu/var/`，证书部署至其他目录时请先授予访问权限。Root 版仅通过 GitHub 分发。请使用 Release 附带的 `SHA256SUMS.txt` 校验安装包。

详细安装、权限与迁移说明见 [FPK 部署文档](packaging/fonu-fpk/README.md)。

### OpenWrt / ImmortalWrt（测试阶段）

原生 IPK（23.05 / 24.10）和 APK（25.12）安装包支持 `x86_64`、`aarch64_generic`、`aarch64_cortex-a53` 三种包架构。从 v3.0.2-beta.4 起，首次安装自动启动并开机自启，无需 SSH；刷新 LuCI 后进入「服务 → Fonu反代」，即可管理服务并打开完整 Web 后台。若未出现菜单，退出并重新登录即可尝试解决。升级保留已有配置与数据，不自动修改防火墙。

- [下载安装包](https://github.com/O96u/Fonu/releases)
- [OpenWrt / ImmortalWrt 网页安装与服务管理文档](packaging/fonu-openwrt/README.md)

### Docker 部署

> 正式版 Docker 镜像统一使用 `muxui/fonu:latest`，自动匹配 x86_64 / ARM64；也可固定具体 v3 正式版本号。v1 / v2 已停止维护；旧镜像标签仅供历史恢复，不建议继续用于生产环境。跨大版本升级前请先备份并阅读 [升级指南](docs/v3-upgrade.md)，不要直接拉取 latest 覆盖旧实例。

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

日常提交不触发发布。需要测试包或发版时使用 Actions 中的 Release 手动入口，或显式更新 `.github/release-request.txt`。

## 开源协议

[GPL-3.0](LICENSE)

> 从 v2 迁移：Docker/独立部署须先停止旧反代，按 [升级说明](docs/v3-upgrade.md) 处理旧配置，并在 v2 正常完成未提交的配置发布、转换手写配置后备份升级。新备份仅包含原生运行数据；历史目录不自动删除，详见 [升级说明](docs/v3-upgrade.md)。

> FPK 正式版 Manifest 与应用版本号一致，不带额外修订后缀。Beta/RC 覆盖升级排序尚未在所有 fnOS 环境确认，请先备份并保留原安装包。
