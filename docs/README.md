# Fonu 使用文档

[v3.1.3 更新说明](releases/v3.1.3.md) · [飞牛 App 登录排查](admin-access.md) · [旧商店版迁移](v3-upgrade.md)

本目录面向当前 v3 正式版，安装包以 [GitHub 最新正式版](https://github.com/O96u/Fonu/releases/latest) 为准。v1 / v2 已停止维护，不再提供功能更新、缺陷修复或安全更新；v3 是唯一维护主线。 旧版文档仅供历史查阅及迁移参考。

## 安装、升级与维护

| 文档 | 内容 |
| --- | --- |
| [飞牛 FPK 部署](../packaging/fonu-fpk/README.md) | 安装、权限、数据目录、卸载 |
| [Docker 部署](docker-deployment.md) | Compose / Docker Run、更新与备份 |
| [升级与数据兼容](v3-upgrade.md) | 跨版本迁移、备份与回滚 |
| [加密凭据与备份恢复](credential-health.md) | 凭据状态、历史密钥恢复 |

## 功能与排查

| 文档 | 内容 |
| --- | --- |
| [MCP 接入与工具参考](mcp.md) | 客户端授权、Tailscale Serve、WAF 审批、回滚与审计 |
| [证书导入与部署](certificate-deployment.md) | 手动下载、SSH/SFTP 自动部署与导入预校验 |
| [证书自动续签](certificate-renewal.md) | 分阶段续签、持久化重试及 CA 限流 |
| [反代运行诊断](proxy-diagnostics.md) | 上游、本机入口与 TLS |
| [反代流量统计](proxy-traffic.md) | 字节采集及统计口径 |
| [服务图标](service-icons.md) | 自动识别与缓存 |
| [IP 数据与地域访问控制](ip-geolocation.md) | 数据源协议、区县及运营商策略 |
| [IP 白名单与 WAF](waf-whitelist.md) | 白名单语义及访问控制 |
| [代理范围与路径访问限制](proxy-path-access.md) | 共用端口应用的路径隔离与配置示例 |
| [WAF 诊断](waf-diagnostics.md) | CRS、防护策略与事件排查 |
| [访问日志与统计](access-logging.md) | 实时日志、保留周期与分析 |

## 开发与发布

| 文档 | 内容 |
| --- | --- |
| [CI 与发布流程](ci-workflow.md) | 验证、构建与真实设备验收 |
| [版本维护策略](maintenance-branches.md) | v3 主线、旧版停止维护与发布策略 |
| [UI 界面规范](ui-guidelines.md) | 界面与交互规范 |
| [正式版发布说明](releases/) | 各正式版本变更 |
| [CHANGELOG](../CHANGELOG.md) | 主线更新与历史记录 |
| [第三方授权](third-party/) | 资源授权及声明 |

## 界面展示

[当前 v3 界面截图](screenshots/v3/)；完整展示见 [项目首页](../README.md)。更新图片时应移除公网 IP、域名、账户及凭证等敏感信息。

- [后台访问控制](admin-access.md)：限制管理后台访问及本机恢复方法。
