# Fonu OpenWrt / ImmortalWrt（测试阶段）

从 v3.0.2-beta.4 起，Fonu 原生安装包内置 LuCI 管理页面，首次安装默认启动服务并启用开机自启。安装、服务管理及打开 Fonu 后台均可在网页中完成，无需 SSH、Docker、Node.js 或 nginx，也不需要单独安装 Fonu LuCI 插件。

- [下载安装包（GitHub Releases）](https://github.com/O96u/Fonu/releases)
- [Fonu 使用文档](https://muxui.com/projects/fonu)

## 1. 选择安装包

在 LuCI 的「状态 → 概览」中查看固件版本和目标平台，确认软件包架构后选择对应文件。

| 包架构 | IPK 文件 | APK 文件 |
| --- | --- | --- |
| x86_64（Intel / AMD 64 位软路由、虚拟机） | `fonu_VERSION_x86_64.ipk` | `fonu_VERSION_x86_64.apk` |
| aarch64_generic（ARM64 通用） | `fonu_VERSION_aarch64_generic.ipk` | `fonu_VERSION_aarch64_generic.apk` |
| aarch64_cortex-a53（Cortex-A53） | `fonu_VERSION_aarch64_cortex-a53.ipk` | `fonu_VERSION_aarch64_cortex-a53.apk` |

- OpenWrt 23.05 / 24.10 使用 IPK（opkg），25.12 使用 APK（apk）；ImmortalWrt 按实际包管理器与包架构选择。
- 目前不提供 ARM32 / MIPS 安装包。不要强制安装不匹配的架构。
- 建议至少 512 MB 内存、256 MB 可用持久化存储（随 WAF、日志及数据库使用量增加），此为初步建议而非实测最低要求。
- 下载对应 Release 的安装包和 `SHA256SUMS-openwrt.txt`，核对 SHA256。确认管理端口 6893 未被占用且仅可信网络可访问。APK 为独立构建的本地包，没有 OpenWrt 官方可信签名，仅安装已验证来源和校验值的文件。

## 2. 网页安装（推荐）

1. 登录 OpenWrt / ImmortalWrt 的 LuCI 管理后台。
2. 进入「系统 → 软件包」，必要时更新软件包列表（用于安装依赖）。
3. 点击「上传软件包」，选择已下载的对应 IPK / APK 文件，确认安装。不同固件或主题的菜单名称、APK 本地上传支持可能略有区别；若界面不支持本地 APK 安装，参见下方命令行备用方式。
4. 等待安装完成，关闭安装结果窗口。
5. 刷新 LuCI 页面，进入左侧 **「服务 → Fonu反代」**。如果未出现菜单，退出 LuCI 后重新登录再查看，无需重启路由器。
6. 确认服务状态为「运行中」，点击「打开管理后台」即可进入 Fonu，首次使用请及时完成管理员初始化。

默认管理后台为 `http://路由器LAN地址:6893/`，例如 `http://192.168.8.2:6893/`（请替换为实际路由器地址）。

> Beta.4 首次安装无需手动执行启动命令。安装脚本会清理 LuCI 菜单缓存并重新加载 RPC 服务，尽量保留当前登录会话，不强制退出登录或重启 LuCI Web 服务。旧固件如未刷新权限，重新登录即可尝试解决。

## 3. LuCI 服务管理

「服务 → Fonu反代」使用 LuCI 原生表单，界面随当前系统主题变化。

| 项目 | 说明 |
| --- | --- |
| 服务状态 | 每 5 秒刷新，显示运行中、未运行或状态未知 |
| 管理后台地址 | 根据监听配置生成后台访问地址 |
| 打开管理后台 | 在新标签页打开完整的 Fonu Web 界面 |
| 相关链接 | GitHub、[使用文档](https://muxui.com/projects/fonu) |
| 服务控制 | 启动、停止、重启 |
| 启用服务 | 首次安装默认开启，修改后保存并应用；关闭会停止服务 |
| 开机自启 | 首次安装默认启用，复选框切换立即生效；若服务配置未启用，自启不会启动 Fonu |
| 管理后台端口 | 默认 6893 |
| 管理监听地址 | 默认 0.0.0.0（仅 IPv4）；开启管理后台 IPv6 后可指定 LAN IPv6 |
| 管理后台 IPv6 监听 | 默认关闭；开启可能直接暴露公网 IPv6，请先配置防火墙访问限制。独立于反代 IPv6 |
| 数据目录 | 默认 /etc/fonu，保存数据库、证书及持久化配置 |

端口、监听地址、启用服务、数据目录的修改使用底部「保存并应用」生效；「保存」仅暂存配置，「重置」撤销未保存修改。启停按钮和开机自启复选框属于即时操作。

不自动修改防火墙，不要将管理后台暴露到 WAN。反代、DDNS、证书、WAF、FRP 等业务配置仍在 Fonu 自己的 Web 后台中操作。反代监听端口按需设置，避免占用 LuCI 的 80/443 或其他服务端口。

### 修改数据目录

先停止 Fonu，完整备份并迁移原目录中的数据（包括 SQLite、密钥、证书及配置），确保目标磁盘已挂载且目录仅管理员可读写。再修改路径、保存并应用，检查数据和运行状态。允许 /etc/fonu 或 /mnt、/media、/srv、/opt、/overlay 下的专用持久化路径。不自动搬迁或删除旧数据，不要使用 /tmp、RAM 文件系统或未挂载的磁盘。

## 4. 升级、卸载与备份

升级前停止服务并完整备份数据目录和 /etc/config/fonu。在 LuCI 软件包页面上传新版本覆盖安装，刷新页面并检查服务状态；必要时通过 Fonu反代 页面重新启动。不要并行启动多个实例。

### 从 Beta.3 升级时出现 fonu-opkg 提示

如果看到 `resolve_conffiles: Existing conffile /etc/config/fonu is different`，这是 opkg 的配置保护机制：保留原有 /etc/config/fonu，并将新默认配置另存为 /etc/config/fonu-opkg。若安装日志已显示 Installing fonu、Configuring fonu，且没有其他错误，可关闭窗口并刷新页面，再检查已安装版本和服务状态。

不要用 fonu-opkg 直接覆盖原配置，也不需要为了这个提示卸载重装。此前主动禁用服务的用户会保留原配置，在 LuCI 页面点击「启动」即可启用；开机自启未开启时可勾选对应复选框。

卸载前在 Fonu反代 页面停止服务、关闭开机自启，再到「系统 → 软件包 → 已安装」移除 fonu。软件包不会主动删除 /etc/fonu 数据目录；手动清理前务必确认备份。固件 sysupgrade 前单独备份应用数据，不依赖固件自动备份大文件。

## 5. 常见问题

- **恢复备份提示磁盘剩余空间不足：** v3.0.2 后续版本的原生 OpenWrt / ImmortalWrt 安装包将恢复安全预留空间从 64 MiB 降至 16 MiB。上传的压缩备份和解压后的文件仍需额外空间；恢复前通过 `df -h /etc/fonu`（或实际数据目录）确认剩余容量，必要时扩容或迁移数据目录。16 MiB 并非完整恢复所需的总空间，256 MB 持久化存储仍是长期运行建议。飞牛及其他普通 Linux 构建不受影响。

- **安装后没有 Fonu反代 菜单：** 刷新 LuCI；若仍无菜单，退出后重新登录，确认 fonu 已安装及 luci-base、rpcd、jshn 依赖齐全。
- **后台无法打开 / ERR_CONNECTION_REFUSED：** 在 Fonu反代 页面确认服务运行中；若未运行，点击启动，检查监听地址、端口冲突和存储空间。若仍失败，查看「状态 → 系统日志」中的 Fonu 日志。
- **服务运行中但浏览器无法访问：** 核对实际 LAN 地址、监听地址和端口，检查客户端与路由器之间的网络及防火墙。不要为排查而向 WAN 开放管理端口。
- **自启已勾选但开机未运行：** 同时检查「启用服务」是否打开，以及数据目录所在磁盘是否已挂载。

## 6. 命令行备用方式（可选）

正常安装和使用无需 SSH。仅在 LuCI 不支持本地包安装或需要高级排查时使用以下命令。

OpenWrt 23.05 / 24.10：

```sh
opkg update
opkg install /tmp/fonu_VERSION_ARCH.ipk
```

OpenWrt 25.12：

```sh
apk update
apk add --allow-untrusted /tmp/fonu_VERSION_ARCH.apk
```

将 VERSION 和 ARCH 替换为实际文件名。仅对已核验来源及 SHA256 的本地 APK 使用 --allow-untrusted，不要全局禁用签名验证。

确认架构、空间和服务状态：

```sh
cat /etc/openwrt_release
# IPK 系统：opkg print-architecture
# APK 系统：apk --print-arch
df -h
free -m
/etc/init.d/fonu status
logread -e fonu
```

若旧版本保留了禁用配置且无法使用 LuCI，可手动启用：

```sh
uci set fonu.main.enabled='1'
uci commit fonu
/etc/init.d/fonu enable
/etc/init.d/fonu start
```

## 7. 兼容性验证

| 固件 / 架构 | 验证状态 |
| --- | --- |
| ImmortalWrt 23.05.4 / x86_64 | Beta.3 安装及手动启动成功；Beta.4 覆盖升级后服务运行、LuCI 菜单与管理页面正常显示（用户实机反馈） |
| OpenWrt 24.10 / 三种包架构 | CI 打包与解包校验通过，实际安装和完整功能待实机测试 |
| OpenWrt 25.12 / 三种包架构 | CI 打包与解包校验通过，实际安装和完整功能待实机测试 |

Beta.4 全新安装自动启动、开机自启、各项服务控制与配置保存仍需进一步实机验证；不能将一次覆盖升级视作所有功能及所有固件均已验证。遇到问题请在 [GitHub Issues](https://github.com/O96u/Fonu/issues) 提供设备型号、固件版本、包架构和脱敏日志。

## 构建

GitHub Actions 的 OpenWrt packages 支持 PR 验证及手动输入版本构建。CI 编译两种静态 Go/FRP payload，再直接封装成六个包。IPK 使用 OpenWrt 的 tar/gzip 容器格式，APK 使用 Alpine 3.23 容器内的原生 apk mkpkg。两种格式均解包并核对完整 payload、文件权限、所有者；不下载任何目标 SDK 或 feeds。

本地 Linux x86_64 构建主机需 Go（见 go.mod）、Node 22、pnpm 10、curl、GNU tar、gzip、binutils，以及用于 APK 的 Docker。先按项目 README 构建 web/dist，然后在仓库根目录运行：

    bash packaging/fonu-openwrt/scripts/build-payload.sh amd64 3.0.1 /tmp/fonu-payload
    bash packaging/fonu-openwrt/scripts/build-package.sh ipk x86_64 3.0.1 /tmp/fonu-payload /tmp/fonu-dist

旧 SDK 打包方式保留为人工对照验证选项（scripts/build-sdk.sh 与 sdk-lock.tsv），默认 CI 不调用。FRP 版本和散列与 Dockerfile 当前固定值一致，升级 FRP 时同步更新。

## 验收清单

- 六个包由 CI 成功生成并解包校验，架构、依赖与版本正确。
- 在 23.05、24.10 和 25.12 的目标设备上验证首次安装自动启动、覆盖升级、LuCI 菜单、状态刷新、启停重启、自启及配置保存。
- 检查 Web UI、SQLite 初始化/升级、DDNS、ACME、WAF、FRP 和重启后的数据保留。
- 验证卸载保留数据，检查内存、存储、日志写入和端口占用。
- ImmortalWrt 实机验证通过后再宣布正式兼容。
