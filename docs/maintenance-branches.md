# 双版本维护

- `v2`：v2.0.x 稳定线，保持 Nginx，不引入 v3 专属 Go 网关和 WAF。
- `v3`：原 v2.1 开发线的延续，目标 v3.0.0。Go 原生反代、Coraza / OWASP CRS 独立维护。
- 更新通知按大版本和正式/预发布渠道隔离，v2 不自动升级至 v3；Docker latest 仍属于 v2。
- 开发按阶段集中提交；Validation 仅 PR、手动运行或 Release 复用，不因每次普通 push 重复构建。
- 发布 Beta/RC：提交完整 `docs/releases/<tag>.md`，更新 CHANGELOG.md，并通过手动 Release 工作流或显式更新 `.github/release-request.txt` 触发一次完整验证、安全审计与双架构 FPK 打包。成功后才创建预发布 Release；不得标记 latest。成功发布后清理被取代的预发布 Release 和 Tag，保留当前有效测试版及正式版本；失败不得提前删除旧测试版。
- 稳定版发布仍受门禁限制，待真实 NAS、跨版本升级及回滚、Docker 多架构运行验证。Beta/RC 不推送 Docker Hub。
- 历史迁移编号保持不变；v3 专属迁移从 3000 起，beta.10 使用 3004/3005。升级前完整备份，禁止直接使用迁移后的数据库降级。
- v2.1 已完整合入 v3，不再单独维护，可安全移除旧分支。共享修复按需 cherry-pick，不跨分支合并专属引擎代码。
- 文档按分支维护：v3 现行指南见 [文档索引](README.md)；历史 Release 保留原始版本语义；过时的阶段开发文档从现行目录移除，通过 Git 历史查阅。仅修改文档不触发 Release 或 Validation 工作流。
