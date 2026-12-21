# Changelog

## [v3.0.4-beta.2]

- [完整发布说明](docs/releases/v3.0.4-beta.2.md)
- 动态域名新增腾讯云 EdgeOne 和阿里云 ESA 源站 IP 同步，支持测试连接后搜索、多选加速域名（[#61](https://github.com/O96u/Fonu/issues/61)）。
- 新增源站管理视图，支持手动同步和定时检测。已成功同步且地址未变化的域名会跳过定时云端查询。

## [v3.0.4-beta.1]

- [完整发布说明](docs/releases/v3.0.4-beta.1.md)
- WAF 诊断支持安全嵌套字段和隐藏字段关联，精确草稿增加前后端范围校验。
- 修复规则统计受分组上限影响的问题，新增 24 小时拦截预估和样本访问日志跳转。

## [v3.0.3]

- [完整发布说明](docs/releases/v3.0.3.md)
- 完善 WAF 场景规则组、五标签编辑、REST / WebDAV 兼容、单规则仅检测、历史评分预览及日志联动精确例外；优化界面并增加长期防护提示。
- 支持 ACME 证书配置调整与重新签发、任务取消、后台状态恢复、超时重试及限流冷却，修复证书 API 路由冲突。
- 新增后台内网访问限制、IP 白名单、可信代理、防误锁及本机恢复命令，账户与访问控制独立保存。
- 修复日志保留策略，支持四类日志独立清空、可选同步清除访问统计、旧版访问迁移保护及 FRP 活动文件安全处理。
- OpenWrt / ImmortalWrt 备份恢复安全预留降至 16 MiB（[#57](https://github.com/O96u/Fonu/issues/57)）；其他平台保持 64 MiB。
- 升级 Go 1.27.5、go-jose、SFTP、x/net 及关联依赖；完善 FPK 应用介绍及内置更新日志，后续仅维护 v3。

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
