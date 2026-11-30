# 双版本维护

- v2：Nginx 稳定架构，保留现有访问控制、证书、DDNS、FRP 等功能；不引入 Coraza WAF。
- v3：Go 原生反代与 Coraza/OWASP CRS 的开发分支。PR #49 已关闭归档，不合并 Nginx WAF 网关原型；参考提交 c1dff2989bab19623751d363376ff393668dcf98（archive/coraza-nginx-prototype）。
- v2 / v3 分别测试、发版，版本提醒按主版本及正式/预发布渠道隔离。
- v2 的迁移编号 031 保留，已存在的历史 WAF 数据不删除；新安装不创建该事件表。v3 需在后续独立迁移中确保从 v2 升级时事件表存在。
- 共享修复按需 cherry-pick，避免将引擎专属改动跨分支合并。

CI 仅保留 `validation.yml`（PR、手动验证及 Release 复用）和 `release.yml`（主版本独立发布）。合并后不重复自动运行完整验证；直接提交可手动触发 Validation。功能分支在合并或归档后清理。
