# 双版本维护

- `v2`：v2.0.x 稳定维护线，保持 Nginx，不引入 v3 专属 Go 网关和 WAF。
- `v3`：Go 原生反向代理正式版主线，Coraza / OWASP CRS 独立维护。
- 应用更新通知按大版本和正式/预发布渠道隔离；v2 不自动升级至 v3。Docker `latest` 随 v3 主线正式版更新，v2 维护线使用 `v2.0` 或具体版本号；v2 用户请在更新前确认是否需要跨大版本升级。
- 日常提交不触发全量构建；显式更新 validation-request.txt 或手动触发 Validation。Release 复用完整 Validation，保留 Go、Race、漏洞审计、Chromium、生命周期、性能和双架构签名打包检查。
- 发布版本需提供完整 `docs/releases/<tag>.md`、更新 CHANGELOG.md，并通过手动 Release 或更新 `.github/release-request.txt` 触发。
- Beta/RC 只发布 FPK，不标记 Latest，不推送 Docker。成功发布后仅清理同维护线同渠道的旧预发布。
- 正式版额外构建并检查双架构 Docker 镜像，成功后发布 GitHub 正式 Release（Latest）。仅在发布成功后清理同一核心版本的 Beta/RC，保留其他版本、正式版与历史更新文档。
- FPK 应用包名 `fonu`，显示名称 Fonu反代。Beta 使用 1–999 数字后缀，RC 使用 1001–1999；正式版不带数字后缀（如 `3.0.0`）。实际 fnOS 覆盖升级顺序尚未完全确认。
- Package acceptance 为手动验收入口，明确填写目标版本，支持双架构未签名 FPK 和 Docker 本地启动检查，不发布资产。
- 历史迁移编号保持不变，v3 专属迁移从 3000 起。升级前完整备份，禁止直接将迁移后的数据库降级使用。
- 共享修复按需 cherry-pick，不跨分支合并专属引擎代码。现行目录保留正式版发布说明及仍有效的预发布说明；正式版发布后可清理已被取代的历史测试文档，旧内容通过 Git 历史查询。仅修改文档不触发构建。
- v2 工作流不再覆盖 Docker `latest` 或 GitHub Latest；主线正式版统一使用 Latest。

- 主线 Release 统一串行；正式版不得低于已发布的最高 v3 正式版本，已有 tag 必须与待发布提交一致。
