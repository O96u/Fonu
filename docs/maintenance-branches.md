# 双版本维护

- `v2`：v2.0.x 稳定线，保持 Nginx，不引入 v3 专属 Go 网关和 WAF。
- `v3`：Go 原生反向代理重构测试线，目标 v3.0.0，Coraza / OWASP CRS 独立维护。当前仅面向测试用户，不建议普通用户更新。
- 更新通知按大版本和正式/预发布渠道隔离，v2 不自动升级至 v3；Docker latest 仍属于 v2。
- 开发按阶段集中提交；Validation 仅 PR、手动运行或 Release 复用，不因每次普通 push 重复构建。
- 发布 Beta/RC：提交完整 `docs/releases/<tag>.md`，更新 CHANGELOG.md，并通过手动 Release 工作流或显式更新 `.github/release-request.txt` 触发一次完整验证、安全审计与双架构 FPK 打包。成功后才创建预发布 Release；不得标记 latest。成功发布后清理被取代的预发布 Release 和 Tag，保留当前有效测试版及正式版本；失败不得提前删除旧测试版。
- Docker 部署文档统一使用 muxui/fonu:latest，当前为 v2 正式版；v3 暂不提供 Docker 镜像。开发者自行编译使用 docker-compose.build.yml，保留独立测试数据卷。
- Beta/RC 仅发布 FPK，不推送 Docker Hub，不依赖 Docker 构建门禁。v3 正式版仍受发布门禁限制；未来通过真实设备及迁移验证、正式开放 Docker 后，统一使用 latest 镜像入口。切换前须协调 v2 稳定线发布策略，避免互相覆盖 latest。
- 历史迁移编号保持不变；v3 专属迁移从 3000 起，beta.10 使用 3004/3005。升级前完整备份，禁止直接使用迁移后的数据库降级。
- 共享修复按需 cherry-pick，不跨分支合并专属引擎代码。
- 文档按分支维护：v3 现行指南见 [文档索引](README.md)；历史 Release 保留原始版本语义；过时的阶段开发文档从现行目录移除，通过 Git 历史查阅。仅修改文档不触发 Release 或 Validation 工作流。

### v3 CI 精简（beta.29 起）

- 日常开发提交不触发全量构建；需要阶段性验收时更新 validation-request.txt 或手动运行 Validation。相同分支的独立 Validation 可取消被新验证替代的旧任务；Release 不被取消。
- Release 调用 Validation 一次，直接使用其中的依赖漏洞扫描结果。保留 Go、Race、Chromium、FPK 生命周期、性能 soak、安全扫描和双架构签名发布门禁。fnpack 在实际打包时仍严格验证官方 SHA256 与 CLI，不再单独运行仅供调查的探测任务。
- Package acceptance 为手动验收入口，支持选择测试版本，保留双架构未签名 FPK 和 Docker 本地启动检查，不发布任何资产。
- 历史 Release 文档修复任务已退役；新版本说明随发布提交，旧测试版仅在新版本成功发布后由原有策略清理。v2 工作流不变。

### RC 候选版

维护者显式请求后允许 RC 预发布，仍须完整 Validation、双架构签名普通版/未签名 Root 打包和校验。RC 不代表真机验收完成，正式版发布门禁保持关闭。FPK Manifest 使用 Beta 1–999 与 RC 1001–1999 的独立数字修订区间；真实设备升级排序及正式版转换仍待验证。成功发布 RC 只清理旧 RC，保留最新 Beta 及 v2 正式版。
