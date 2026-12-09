# Changelog

## [v3.0.2-beta.6]（测试版，待发布验证）

- [完整发布说明](docs/releases/v3.0.2-beta.6.md)
- 增加 WAF 命中分组分析、原始事件查看、原子批量人工审核和规则例外范围预览；不自动放行。
- 增加服务级高频访问提醒、Go 内存诊断及默认关闭的 heap profile，修复日志计数失败和过长引擎界面。
- 保留 Beta.5 并发准入及安全策略，补充兼容性和隔离回归测试；真实业务误报与长期资源验收仍需实机验证。

## [v3.0.2-beta.5]（测试版，待发布验证）

- [完整发布说明](docs/releases/v3.0.2-beta.5.md)
- 修复 WAF 正常突发并发因固定容量立即返回 503 的问题，增加有界等待、取消及资源隔离。
- 保留安全策略和全局内存预算，补充 503 诊断、访问日志和并发安全回归测试。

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

v3.0.0 之前的 Beta、RC、开发阶段及 v1/v2 更新记录，详见 [完整历史 CHANGELOG](https://github.com/O96u/Fonu/blob/cd92fee54f195fe2a370b9bcf25536c5fed04cd1/CHANGELOG.md)。旧版文档与截图仍可在 [对应 Git 历史](https://github.com/O96u/Fonu/tree/cd92fee54f195fe2a370b9bcf25536c5fed04cd1/docs) 查阅；v2 维护记录见 [v2 分支](https://github.com/O96u/Fonu/blob/v2/CHANGELOG.md)。
