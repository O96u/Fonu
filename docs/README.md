# Fonu 文档

本目录保留现行 v3 使用说明、双版本维护规范和版本发布记录。v3 为 Go 原生反向代理重构测试线，不建议普通用户更新；日常使用请选择 [v2 正式版](https://github.com/O96u/Fonu/releases/latest)。实际安装包与发布状态以 [GitHub Releases](https://github.com/O96u/Fonu/releases) 为准。

## 使用与升级

| 文档 | 内容 |
| --- | --- |
| [Docker 部署](docker-deployment.md) | 统一 Docker Run / Compose 部署说明（v3 暂不提供镜像） |
| [v3 升级与数据兼容](v3-upgrade.md) | v2 / 早期 v3 升级、备份、迁移与回滚 |
| [IP 数据与地域访问控制](ip-geolocation.md) | 默认数据源、自定义服务协议、区县及运营商策略 |
| [IP 白名单与 WAF](waf-whitelist.md) | 白名单处理方式、访问资格、日志、批量配置与 NAT 安全提示 |
| [访问日志与统计](access-logging.md) | SQLite 采集、实时日志、历史文件、保留周期与排查 |
| [beta.29 发布说明](releases/v3.0.0-beta.29.md) | 首屏性能、Favicon、备份恢复、凭据健康与运行诊断 |
| [加密凭据与备份恢复](credential-health.md) | 凭据状态、历史密钥恢复与异常备份保护 |
| [证书导入与部署](certificate-deployment.md) | SSH 主机、导入预校验、部署状态与恢复 |
| [证书自动续签](certificate-renewal.md) | 分阶段续签、持久化重试及 CA 限流 |
| [反代运行诊断](proxy-diagnostics.md) | 上游、本机入口、TLS 策略及检测范围 |
| [beta.28 发布说明](releases/v3.0.0-beta.28.md) | 安全加固、性能优化、资源清理与全量验收 |
| [beta.15 发布说明](releases/v3.0.0-beta.15.md) | IP 数据简化、访问控制布局及日志复制修复 |
| [beta.14 发布说明](releases/v3.0.0-beta.14.md) | 统一 IP 白名单与 WAF、批量操作及日志统计 |
| [beta.13 发布说明](releases/v3.0.0-beta.13.md) | CIDR/XDB 双模式、端口视图及监听权限提示 |
| [beta.12 发布说明](releases/v3.0.0-beta.12.md) | 前端入口诊断、监听统计修复及测试范围 |
| [beta.11 发布说明](releases/v3.0.0-beta.11.md) | 统计修复、界面优化及测试范围 |
| [UI 界面规范](ui-guidelines.md) | 设置布局、详情帮助及交互规范 |
| [双版本维护](maintenance-branches.md) | 分支、CI、Beta/RC 发布及版本隔离 |

## 版本发布记录

[历史 Release 说明](releases/) 保留各版本当时的变更。早期开发计划与阶段记录已从现行目录移除，可通过 Git 历史查阅；v2 使用说明以 v2 分支为准。

## 界面截图

[screenshots/](screenshots/) 和 [screenshots/v2/](screenshots/v2/) 中现有图片为历史界面素材，不能作为当前 v3 测试版界面的准确参考。更新图片时应使用真实运行截图，并移除公网 IP、域名、账户及凭证等敏感信息。
