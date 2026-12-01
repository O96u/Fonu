# Fonu 文档

本目录区分现行 v3 使用说明、双版本维护规范与历史开发记录。v3.0.0-beta.10 为测试版本；实际安装包与发布状态以 [GitHub Releases](https://github.com/O96u/Fonu/releases) 为准。

## 使用与升级

| 文档 | 内容 |
| --- | --- |
| [v3 升级与数据兼容](v3-upgrade.md) | v2 / 早期 v3 升级、备份、迁移与回滚 |
| [IP 数据与地域访问控制](ip-geolocation.md) | 默认数据源、自定义服务协议、区县及运营商策略 |
| [访问日志与统计](access-logging.md) | SQLite 采集、实时日志、历史文件、保留周期与排查 |
| [beta.10 发布说明](releases/v3.0.0-beta.10.md) | 本轮重构、测试范围和已知限制 |
| [双版本维护](maintenance-branches.md) | 分支、CI、Beta/RC 发布及版本隔离 |

## 历史资料

以下文档只记录各阶段当时的实现，不代表现在的操作路径、数据结构或支持范围。现行说明以本页上方链接为准。

- [历史 Release 说明](releases/)
- [v2 安全审计记录](v2-security-audit.md) · [v2 早期预览](v2-preview.md)
- v3 早期开发阶段：[规划](v2.1-native-gateway-plan.md)、[预览](v2.1-native-preview.md)、[迁移](v2.1-native-migration.md)、[生命周期](v2.1-native-lifecycle.md)、[原生监听](v2.1-native-live.md)、[WAF 配置](v2.1-waf-config.md)。

## 界面截图

[screenshots/](screenshots/) 和 [screenshots/v2/](screenshots/v2/) 中现有图片为历史界面素材，不能作为 beta.10 当前界面的准确参考。更新图片时应使用真实运行截图，并移除公网 IP、域名、账户及凭证等敏感信息。
