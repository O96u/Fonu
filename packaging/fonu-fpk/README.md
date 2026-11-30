# Fonu 飞牛 fnOS 原生 FPK

Fonu 是一款面向飞牛 fnOS 的轻量级 Go 原生反向代理与 WAF 管理应用，支持 FRP 内网穿透。通过可视化配置，将 NAS、影音服务、容器及其他内网应用映射至自有域名，实现便捷的 HTTP/HTTPS 访问。内置 Go 原生网关及 Coraza + OWASP CRS，不修改飞牛系统配置。 集成 DDNS、证书自动续签与部署、访问和安全分析、日志、通知及本地备份。无公网 IP 时可配合自备 frps 服务端进行内网穿透。

原生 FPK 内置 `fonu`（Go 原生网关 + Vue 管理端）和 `frpc`。安装后目录遵循飞牛约定：

```
/var/apps/fonu/
  target/fonu      管理端 + Go 原生网关 + WAF
  target/frpc
  var/             数据库、gateway、证书、日志及 PID（TRIM_PKGVAR）
  shares/etc/      可选共享配置
```


模板与脚本在 Git 仓库中；**`.cache/`、`packaging/dist/`** 不提交。

## 构建

[`scripts/build-fpk.sh`](scripts/build-fpk.sh) 在 Ubuntu 24.04 / 24.04-arm 上构建 Go 网关，再打出两个包：`fonu_<version>_<arch>.fpk`（应用用户）和 `fonu_<version>_<arch>_root.fpk`（root）。只要其中一个时设置 `FPK_VARIANT=package` 或 `FPK_VARIANT=root`。

| 方式 | 说明 |
|------|------|
| **测试版发布** | 在 `v3` 分支更新发布请求文件或手动运行 Release；验证与打包通过后创建 Pre-release，正式版仍受门禁限制 |
| **手动试包** | Actions → **Release** → **Run workflow**，选择 `v3`，填写 `tag`（如 `v3.0.0-beta.2`）；不勾选 `publish` 时只构建测试包，产物在 Actions Artifacts 中 |
| **本地 Linux** | 准备 Go、Node.js、pnpm、fnpack、curl、rsync、Python 3 等构建依赖后执行 `packaging/fonu-fpk/scripts/build-fpk.sh amd64 3.0.0-beta.2` |

公开发行包从 Release **Assets** 下载；手动试包从对应 Actions **Artifacts** 下载并解压，实际安装文件为 `.fpk`。

## 普通包和 root 包

两个包的 `appname` 都是 `fonu`，安装目录都是 `/var/apps/fonu`。**只安装其中一个。** 已经装了其中一个再装另一个，会替换应用，已有数据还在 `var/`。

| 文件 | `config/privilege` | 应用中心显示名 | 分发 |
|------|--------------------|----------------|------|
| `fonu_<version>_<arch>.fpk` | `run-as: package`，用户和组都是 `fonu` | Fonu | 默认推荐包；测试版在 GitHub Release 分发，不代表已上架。 |
| `fonu_<version>_<arch>_root.fpk` | `run-as: root`，仍会创建用户 `fonu` | Fonu Root | **不上架飞牛商店。** 第三方 root 包无法在应用中心发布，只放在 GitHub Release，由用户自行下载安装。 |

普通包下，管理端、Go 网关和 frpc 都以用户 `fonu` 运行。要映射证书或读写其他文件夹，在 **应用设置 → 访问权限** 里授权，不要把目标写成 `/etc` 或飞牛系统证书目录。

root 包下，这些进程以 root 运行，因此可以写普通用户写不进的系统路径，也可以监听 1024 以下未占用的端口。Web 管理端和反代一旦被攻破，影响的是整台 NAS。Go 原生网关及 WAF 不需要 Root。没有特殊外部部署权限或低端口需求时，使用普通包。

## 安装与访问

```bash
appcenter-cli install-fpk fonu_3.0.0-beta.1_amd64.fpk
```

| 入口 | 默认地址 / 建议端口 |
|------|------|
| 管理后台 | `http://<NAS-IP>:6893` |
| HTTP 新规则 | 18080（启用对应规则后监听） |
| HTTPS 新规则 | 9443（启用对应规则且证书可用后监听） |

安装向导只设置管理员用户名、密码和后台端口。HTTP/HTTPS 默认端口无需在安装时填写，可在应用配置中调整；实际监听在 Fonu「反向代理」里按服务设置。没有启用服务时不会预先监听 18080/9443，更不需要占用 80/443。修改默认值不会改动已有规则，FRP Web 网关使用这些默认值生成配置。若需要不带端口的公网 URL，可将路由器公网 80/443 转发至对应高位端口。未初始化的非 FPK 安装通过 `/setup` 创建账号。共享目录在「应用文件 / fonu」下的 `etc`、`www`、`certs`；NAS 其他文件夹在应用设置「访问权限」中添加。卸载时可选择是否删除全部数据。

## 从 Docker 迁到原生 FPK

Docker 把数据放在 volume 的 `/data`（飞牛上常见为 **`/vol1/@appdata/fonu`** 一类路径）。原生 FPK 的默认数据目录是 **`/var/apps/fonu/var/`**（`TRIM_PKGVAR`），与「应用文件 / fonu」**不是同一路径**。

| 现象 | 原因 | 处理 |
|------|------|------|
| 原生网关启动失败 | 监听端口冲突、证书缺失或历史手动配置未转换 | 查看 `var/logs/app.log`；旧版本手动配置请先备份并转换为结构化规则，不要盲目删除旧数据 |
| DDNS「凭据无法解密」 | FPK 在 `etc/session_secret` 生成了新密钥，与 Docker 里加密 Token 用的 `FONU_SESSION_SECRET` 不一致 | **二选一**：在 DDNS 里重新保存各服务商 API Token；或把 Docker 用的 `FONU_SESSION_SECRET` 写入 `/var/apps/fonu/etc/session_secret`（或 `fonu.env`）后重启 |
| 通知 Telegram/SMTP 报「未配置」 | 同上，Bot Token 等也在库里加密保存 | 在 **系统设置 → 通知** 重新保存 Token，或对齐 `session_secret` |
| 设置页 **备份导入**（tar.gz） | 只恢复 `fonu.db` / `certs` / `gateway`（兼容旧备份），**不含** `etc/session_secret` | 导入后仍需 **重填 DDNS/通知密钥** 或写入 Docker 的 `FONU_SESSION_SECRET` |
| `/vol1/@appshare/fonu` 为空 | 正常：共享目录只用于可选的 `etc` / `www` / `certs`，数据库与网关数据在 **`var/`** | 迁移时把 Docker volume **整包复制到 `var/`**，不要指望出现在应用文件里 |

推荐步骤（SSH）：

1. 停掉 Docker 版 Fonu，安装/启用 FPK。
2. 将原 Docker volume 内容复制到 `/var/apps/fonu/var/`（保留 `fonu.db`、`certs/`、`gateway/` 以及历史升级数据等）。
3. 若需保留 DDNS/通知里已存的密文：把原 `FONU_SESSION_SECRET` 写入 `/var/apps/fonu/etc/session_secret`（600 权限）。
4. 确认 `/var/apps/fonu/etc/fonu.env` **没有** `FONU_DATA_DIR=...@appdata...` （有则删掉该行）；旧反代环境变量不再用于生成配置。
5. 应用中心重启 Fonu；管理端打开反向代理任意保存一次，或查看 `var/logs/app.log` 无网关启动错误后再测 DDNS。

## WAF 防护

规则管理支持内置 CRS 文件启停、最多 8 个命名规则组、全局继承与服务绑定、入站阈值、PL1–PL4、请求体检测上限及 WebDAV 兼容；保存会编译验证并原子发布，可恢复上一版配置。自动封禁默认关闭，只影响当前服务，重启清除。规则包随应用版本升级，出站检测未启用。

独立 WAF 防护菜单管理全局模式、服务策略、可信代理、IP / 地域限制、规则例外及安全事件。已有地域限制及 CIDR 数据继续生效，归属地查询不参与拦截。WAF 关闭或仅检测时，启用的地域限制仍返回 403；中国 IPv4/IPv6 默认使用 gaoyifan/china-operator-ip 官方 BGP 数据，每 24 小时同步，失败保留上一次有效文件。网关自检位于反向代理 → 运行诊断。

## 数据与日志位置

| 内容 | 位置 |
|------|------|
| 应用文件共享（etc / www / certs） | 文件管理器 → **应用文件 / fonu/** |
| 数据库、证书、网关数据、程序日志 | **`/var/apps/fonu/var/`**（`TRIM_PKGVAR`，不在应用文件里） |
| 启动脚本日志 | `/var/apps/fonu/var/fonu.log` |
| 后台「日志中心」来源 | `/var/apps/fonu/var/logs/app.log` 等 |
| IP 归属离线库 | **`/var/apps/fonu/var/geo/ip2region_v4.xdb`**（FPK 安装包内置副本，首次启动复制；缺失时可联网下载） |
| 反代访问日志（感知 / 拦截 / 归属） | **`/var/apps/fonu/var/logs/access.log`**（需原生网关已运行并产生访问） |

## 动态感知、拦截记录与 IP 归属（v1.3.0+）

管理端 **首页** 从 SQLite 读取今天 / 7 天 / 30 天 / 全部的请求、独立 IP、拦截和访问地图，以及异常和 **最近 30 条** 反代访问（含 200/403 等，不按拦截类型过滤）。

| 能力 | 说明 |
|------|------|
| **UA / 完整感知** | Go 原生网关直接记录 User-Agent；历史记录可能不含此字段 |
| **拦截记录** | 日志中心 → 访问类型 **拦截**，或首页 KPI/漏斗跳转；「拦截原因」为根据状态码/路径等的 **启发式文案**，不是 WAF 实际规则命中；实际命中请看 WAF 防护 → 安全事件 |
| **IP 归属地** | 依赖 `var/geo/ip2region_v4.xdb`（IPv4 离线库）。**FPK** 在 `target/fonu` 同级的应用目录附带 `geo/ip2region_v4.xdb`，启动时复制到 `var/geo/`；Docker/本地若无文件，会在 `{数据目录}/geo/` **自动下载**（需能访问 GitHub 或镜像） |
| **手动放置离线库** | 将上游 `ip2region_v4.xdb` 放到 **`/var/apps/fonu/var/geo/ip2region_v4.xdb`**（体积应 ≥ 1MB），重启 Fonu |
| **精度与缓存** | 中国多数显示到 **省 · 市 · 运营商**，一般不到区县；首页访问统计约 **3 秒** 缓存；拦截列表仍扫描 access.log 尾部约 **8000 行** |

若首页感知为空：确认反代端口有真实访问、Go 网关正常，并查看 `var/logs/app.log` 是否有 `IPLOCATE` 或 网关相关错误。

## 证书映射：用户操作指南（飞牛 FPK）

### 什么时候不用映射

- 证书只给 **Fonu 自带反代 HTTPS** 用：不用开「证书映射」，PEM 已在 **`var/certs/`**，保存反代规则即可。

### 什么时候需要映射

- 要在 **文件管理 → 应用文件** 里看到 PEM 副本；
- 要让 **其他程序** 读同目录下的证书（且该目录已对 `fonu` 授权）；
- **不要**把目标填成 `/etc/...`、飞牛系统证书目录（`/usr/trim/...`）或 Docker 时代的 `/etc/app/certs`——FPK 下 `fonu` 用户通常写不进去。

### 方式 A：映射到「应用文件 / fonu / certs」（推荐）

1. 确认 **应用设置 → 访问权限** 里已有 **应用文件/fonu/certs**（安装 FPK 后一般自动有，读写）。
2. （可选）SSH 查真实绝对路径（界面里填的是 Linux 路径，不是「应用文件/…」中文）：
   ```bash
   ls -la /var/apps/fonu/shares/
   # 或应用运行时：
   echo "$TRIM_DATA_SHARE_PATHS"
   ```
   找到名字里带 **`fonu/certs`** 或 **`certs`** 的那一段，例如常见为  
   `/vol1/@appshare/fonu/certs`（以你机器上 `echo` 输出为准）。
3. 管理后台 **证书管理** → 选中证书 → **编辑**。
4. 打开 **证书映射** → **目标目录** 填上一步的目录（只填 **目录**，不要填到某个 `.pem` 文件）。
5. 保存后点 **立即同步**（或等续期后自动同步）。  
   Fonu 会在该目录下再建 **域名子目录**（如 `wildcard.muxui.com/`），里面是 `fullchain.pem` / `privkey.pem`。
6. 在 **文件管理 → 应用文件 → fonu → certs** 下查看是否出现对应文件夹。

**重载命令**：内置原生网关自动读取证书并发布新配置；外部部署命令仅用于目标应用，无需配置反代重载。

### 方式 B：映射到其他文件夹（例如自建的 `/vol1/1000/my-certs`）

1. **应用中心 → Fonu → 应用设置 → 访问权限 → 「+ 添加」**，选中目标文件夹并授予 **读写**（不能选整盘 `/`）。
2. 在文件夹 **详细信息** 里 **复制原始路径**（或 SSH 下 `readlink -f`）。
3. 证书 **编辑 → 证书映射 → 目标目录** 粘贴该绝对路径 → 保存 → **立即同步**。
4. 其他程序从该文件夹读取；Fonu 仍保留 `var/certs/` 里的主副本。

### 方式 C：要给飞牛「系统 SSL」用

Fonu **不能**直接写入系统证书库。推荐：

1. 用 **方式 A 或 B** 把 PEM 同步到你有权目录；
2. 再用 **管理员 SSH / 计划任务** 把文件 **复制或软链** 到 `network_cert_all.conf` 里对应路径，并重载系统服务（社区常见做法，需自行承担风险）。

### 界面上的「证书源目录」

- 显示的是 Fonu **当前运行时** 的 `var/certs/.../域名目录`，不是 Docker 时代的 `/data/...`。
- 新版管理端会在映射区域提示 **建议路径**（来自 `TRIM_DATA_SHARE_PATHS`）；旧包可手动按方式 A 第 2 步查询。

### 导入 Docker 备份后

映射配置若在库里会保留，但 **DDNS/通知密钥** 可能需重填；映射目标若仍写 Docker 路径，请按上面改为 **方式 A/B** 的路径。

卸载时选「删除所有数据」会清理 `var/`、`etc/` 以及 `TRIM_DATA_SHARE_PATHS` 指向的共享目录；若未生效，查看卸载过程日志（`TRIM_TEMP_LOGFILE` 或应用中心任务详情）。

## 从 v2 升级

升级回调一次性转换旧端口环境变量为 `FONU_PROXY_HTTP_PORT` / `FONU_PROXY_HTTPS_PORT`，正常启停仅管理 Fonu 和 FRP。旧反代进程必须先停止；未完成的旧版文件发布须在 v2 恢复。已有数据、证书和历史备份保留，新导出不再包含退役配置目录。详见 [v3 升级说明](../../docs/v3-upgrade.md)。
