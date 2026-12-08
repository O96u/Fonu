# Fonu OpenWrt / ImmortalWrt（测试阶段）

原生安装包复用 Fonu v3 的 Go 服务、内置 Web UI、SQLite 与 frpc，不需要 Docker、Node.js 或 nginx。安装包集成轻量 LuCI 服务控制页面，依赖 luci-base、rpcd 和 jshn。

| 包架构 | Go 架构 | 构建目标 |
| --- | --- | --- |
| x86_64 | amd64 | x86/64 |
| aarch64_generic | arm64 | rockchip/armv8 |
| aarch64_cortex-a53 | arm64 | mediatek/filogic |

23.05 / 24.10 系列使用 IPK（23.05.4 x86_64 已由用户验证旧版 IPK 安装和核心启动，新增 LuCI 页面仍待实机验证），25.12 系列使用 APK。初期不支持 ARM32/MIPS；ImmortalWrt 需按实际包架构及包管理器匹配，尚未逐机验证。建议 512MB 以上内存及足够的持久化空间（建议预留 256MB，视 WAF、日志、数据库和 frpc 使用情况增大）；这不是实测最低要求。

## 安装

先确认固件版本和包架构：运行 cat /etc/openwrt_release，以及 opkg print-architecture（IPK）或 apk --print-arch（APK）。不要使用强制架构选项。确认 df -h、free -m 有足够空间。

从 GitHub Actions 测试产物或正式 Release 下载匹配的单个包。正式发布后使用 SHA256SUMS-openwrt.txt 验证下载内容，不要安装来源不明的第三方包。

OpenWrt 23.05 / 24.10：

    opkg update
    opkg install /tmp/fonu_VERSION_ARCH.ipk

OpenWrt 25.12：

    apk update
    apk add --allow-untrusted /tmp/fonu_VERSION_ARCH.apk

APK 是独立构建的本地包，未使用 OpenWrt 官方可信签名；仅对经过来源与 SHA256 校验的 Fonu 本地包使用上述选项，不要全局关闭签名验证。替换 VERSION 与 ARCH 为实际文件名。

## 启动

初次安装默认启动服务并开机自启。安装前确认 6893 未被占用、管理端口仅可由可信网络访问。安装完成后刷新 LuCI（必要时重新登录），进入 **服务 → Fonu反代** 查看服务状态、启动/停止/重启、控制开机自启、分别设置管理监听地址、端口及数据目录，并一键打开后台。使用文档指向 https://muxui.com/projects/fonu 。开机自启复选框切换后立即生效，其余配置使用 LuCI 保存并应用。修改数据目录前必须停止服务、完整备份并迁移；只允许专用持久化目录（/etc/fonu 或 /mnt、/media、/srv、/opt、/overlay 下的专用路径），不自动移动或删除原数据。

此前安装过 Beta.3 且保留了禁用配置的用户，可在 LuCI 点击启动，无需 SSH。若需要命令行备用操作：

    uci set fonu.main.enabled='1'
    uci commit fonu
    /etc/init.d/fonu enable
    /etc/init.d/fonu start

使用浏览器打开 http://路由器LAN地址:6893，完成管理员初始化。不要把管理端口暴露到 WAN；本包不会自动修改防火墙。反向代理端口按需配置，不要占用 LuCI 的 80/443 或其他服务端口。

    /etc/init.d/fonu status
    logread -e fonu
    /etc/init.d/fonu restart

通过 UCI 可配置 listen（默认 :6893）和 data_dir（默认 /etc/fonu）。例如使用外置持久化磁盘的专用目录：

    /etc/init.d/fonu stop
    uci set fonu.main.data_dir='/mnt/storage/fonu'
    uci commit fonu
    /etc/init.d/fonu start

上述命令适用于新实例；迁移已有实例时必须先停止服务并完整复制原数据目录。确保外置磁盘在服务启动前已挂载，专用数据目录仅管理员可读写。不能使用 /tmp、临时 RAM 文件系统或未挂载的磁盘作为持久化目录。

## 更新、卸载与备份

升级前停止服务并备份完整数据目录（含 SQLite、密钥、证书和配置），以及 /etc/config/fonu。按相同包管理器安装新版本后检查状态，如有必要手动重启服务。不要并行启动多个实例。移除包前先停止、禁用服务；执行 opkg remove fonu 或 apk del fonu。包不拥有或主动删除 /etc/fonu 数据目录，手动清理前必须确认已备份。固件 sysupgrade 前单独备份应用数据，不依赖固件自动备份大文件。

## 构建

GitHub Actions 的 OpenWrt packages 支持 PR 验证及手动输入版本构建。CI 编译两种静态 Go/FRP payload，再直接封装成六个包。IPK 使用 OpenWrt 的 tar/gzip 容器格式，APK 使用 Alpine 3.23 容器内的原生 apk mkpkg。两种格式均解包并核对完整 payload、文件权限、所有者；不下载任何目标 SDK 或 feeds。

本地 Linux x86_64 构建主机需 Go（见 go.mod）、Node 22、pnpm 10、curl、GNU tar、gzip、binutils，以及用于 APK 的 Docker。先按项目 README 构建 web/dist，然后在仓库根目录运行：

    bash packaging/fonu-openwrt/scripts/build-payload.sh amd64 3.0.1 /tmp/fonu-payload
    bash packaging/fonu-openwrt/scripts/build-package.sh ipk x86_64 3.0.1 /tmp/fonu-payload /tmp/fonu-dist

旧 SDK 打包方式保留为人工对照验证选项（scripts/build-sdk.sh 与 sdk-lock.tsv），默认 CI 不调用。FRP 版本和散列与 Dockerfile 当前固定值一致，升级 FRP 时同步更新。

## 验收清单

- 六个包由 CI 成功生成并解包校验，架构、依赖与版本正确。
- 在 24.10 和 25.12 上各进行 x86_64 与 ARM64 安装/启动/停止/开机启动测试。
- 检查 Web UI、SQLite 初始化/升级、DDNS、ACME、WAF、FRP 和重启后的数据保留。
- 验证卸载保留数据，检查内存、存储、日志写入和端口占用。
- ImmortalWrt 实机验证通过后再宣布正式兼容。
