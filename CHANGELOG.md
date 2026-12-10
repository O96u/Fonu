# Changelog

## [v3.0.3-beta.3]

- [完整发布说明](docs/releases/v3.0.3-beta.3.md)
- 重构 WAF 场景化新建及五标签编辑工作区，始终展示防护分类、中文说明和实际状态。
- 修复场景预设与实际配置不一致、编辑时预设重置问题；支持实际策略识别、恢复推荐及保存差异确认。
- 区分 REST / WebDAV 兼容，补充新建、勾选、标签与移动端回归测试；原有规则组不自动放宽。

## [v3.0.3-beta.2]

- [完整发布说明](docs/releases/v3.0.3-beta.2.md)
- WAF 默认 REST 方法兼容、三种防护预设、指定规则仅检测与有效评分分离；新增应用兼容排查助手、历史评分预览及折叠式规则组编辑。
- 证书申请支持配置调整及重新签发、取消、网络超时重试、CA 限流冷却、后台运行及刷新恢复；修复证书 API 路由冲突。
- 新增管理后台内网访问限制、IP 白名单、可信代理校验、防误锁及本机恢复命令；已有配置保持兼容。
- FPK 构建嵌入应用介绍与版本更新日志；v1 / v2 停止维护，仅维护 v3。
- 补充安全及浏览器回归测试；真实应用误报及设备升级仍需实机验证。

## [v3.0.3-beta.1]

- [完整发布说明](docs/releases/v3.0.3-beta.1.md)
- OpenWrt / ImmortalWrt 原生安装包备份恢复安全预留由 64 MiB 降至 16 MiB，保留上传及解压空间检查（[#57](https://github.com/O96u/Fonu/issues/57)）。
- 其他 Linux 构建保持 64 MiB；完善错误提示、边界测试及安装文档。

## [v3.0.2]

- [完整发布说明](docs/releases/v3.0.2.md)
- DDNS 双地址族独立取址、网卡优先与 HTTP 回退、并发探测及失败/恢复告警优化。
- 新增 OpenWrt / ImmortalWrt 原生 IPK、APK 与 LuCI 服务管理，支持首次安装自动启动、开机自启。
- WAF 有界并发等待、503 诊断、命中分组及批量审核；新增请求方法级精确规则例外与误报排查指引。
- 完善服务级高频访问提醒、日志计数、内存诊断及 WAF 中文事件说明。
- 统一服务图标、后端保留最近五分钟流量历史；发布说明按平台提供快捷下载。
- 保留原有防护预算与访问控制；真实业务误报和不同设备兼容性仍需实机观察。

## [v3.0.1]

- [完整发布说明](docs/releases/v3.0.1.md)
- 修复 DNSPod 更新已有 A / AAAA 记录时上游 SDK 遗漏 `record_id` 导致的更新失败（[#54](https://github.com/O96u/Fonu/issues/54)）。
- 保留原有解析线路与 TTL，新增记录编号校验和回归测试。
- 同步文档整理与 CI/发布流程维护更新。

## [v3.0.0]

- [完整发布说明](docs/releases/v3.0.0.md)
- Go 原生 HTTP/HTTPS 网关替代 Nginx，服务分组、端口视图、诊断、流量采集与配置原子发布。
- 内置 Coraza 3.8.1 与 OWASP CRS 4.31.0，独立 WAF 工作区、规则组、地域策略、安全日志与临时封禁。
- DDNS 地址族独立同步、DNSHE 定时续期及账户完整性修复；证书自动续签、批量导入、本地与 SSH 部署。
- 重构仪表盘、访问日志、通知中心、FRP 工作区与备份恢复；统一分页与状态联动。
- FPK 包名 fonu、显示名称 Fonu反代，Manifest 3.0.0；双架构普通签名/Root 未签名，Docker 主线 latest 标签与固定版本号。
- 自动化验收保留；真机覆盖升级与真实外部服务仍需按升级指南验证。

## 历史记录

v3.0.0 之前的 Beta、RC、开发阶段及 v1/v2 更新记录，详见 [完整历史 CHANGELOG](https://github.com/O96u/Fonu/blob/cd92fee54f195fe2a370b9bcf25536c5fed04cd1/CHANGELOG.md)。旧版文档与截图仍可在 [对应 Git 历史](https://github.com/O96u/Fonu/tree/cd92fee54f195fe2a370b9bcf25536c5fed04cd1/docs) 查阅；v1 / v2 已停止维护，历史记录见 [v1 分支](https://github.com/O96u/Fonu/blob/v1/CHANGELOG.md) 与 [v2 分支](https://github.com/O96u/Fonu/blob/v2/CHANGELOG.md)；后续仅维护 v3。
