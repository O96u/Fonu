# v3 CI 与发布流程

- 普通 v3 提交仍不自动构建；更新 validation-request.txt 或手动触发 Validation 才执行独立验证。release-request.txt 或手动 Release 执行发布流程。
- Release 将版本号交给 Validation，分别生成完整版和商店版前端。每版的 x86_64 与 ARM64 共用对应前端。打包时校验源码提交、版本、前端标记及后端部署功能，防止混包。
- GitHub Release 分发普通签名完整版和未签名 Root 版。飞牛送审请从同一次成功的 Release 工作流下载 `fonu-store-fpk-x86_64-signed` 和 `fonu-store-fpk-arm64-signed`，解压后提交带 `_store_signed-test.fpk` 后缀的文件。签名产物保留 14 天，详见[打包说明](../packaging/fonu-fpk/README.md)。
- Chromium 分为 proxy / frp / log / settings / dashboard / ddns 六个独立矩阵任务，全部必须成功；每组独立上传截图。固定 Playwright 版本，缓存 headless shell，只安装 Chromium headless shell。优先利用 runner 已有系统库，真实启动失败才安装系统依赖。npm、浏览器下载、APT 和 UI 脚本都设有超时。
- 压力验证分为 runtime、gateway、sqlite、benchmarks 四个矩阵任务，三个 soak 仍各执行 120 秒，五项基准测试保持原参数。所有任务必须成功。
- Go race、漏洞审计、Go 集成、前端依赖安全、FPK 生命周期检查均保留。FPK 签名、校验和及完整测试门禁保留。正式版发布允许普通签名与 Root 未签名双架构 FPK、Docker 架构镜像及启动检查；全部成功后创建 GitHub 正式 Release（Latest）。Beta/RC 不发布 Docker，不标记 Latest。成功发布后仅清理被取代的预发布版本：正式版清理相同核心版本的 Beta/RC，预发布保留独立渠道。
- 并行提高墙钟速度，但可能增加同时占用的 runner 数量。实际耗时受排队、缓存命中和外部网络影响。
- 修改工作流不会改变已经运行的 workflow；请勿用旧提交的 Re-run 来验证新工作流。独立 Validation 可验证新的矩阵，下一次 Release 将使用新流程。

- Docker 主线正式版推送版本号与 `latest` 标签，v1 / v2 已停止维护，其历史镜像标签不再计划更新；发布前逐架构执行容器健康、嵌入页面及版本检查。正式版 FPK Manifest 与应用版本一致（如 `3.0.0`），无需额外数字后缀。真机升级排序不属于 CI 验证范围。

- v3 的 Release 统一串行，正式版发布前检查现有 tag 指向和已发布最高正式版本，避免不同版本并行覆盖 latest 或旧版本倒退。Package acceptance 由维护者明确输入目标版本，仅本地试包，不发布；v3 Validation 的 PR 范围为 v3，v1 / v2 的历史工作流不再用于计划中的版本发布；后续仅维护 v3。

## 发布凭据

创建标签、发布 FPK 和追加 OpenWrt 附件使用 GitHub Actions 为每个发布任务签发的临时令牌，写权限限定为 `contents: write`。发布不再依赖长期密钥 `V2_RELEASE_TOKEN`。如果创建标签失败，请检查仓库 Actions 权限和标签保护规则。手工补标签时必须核对通过验证的源提交，禁止移动已发布标签。

## 真机与外部服务验收

自动化验证不替代实际设备验收。维护者在发版前按变更范围检查：

- fnOS：AMD64/ARM64 普通签名版、Root 版安装与卸载；覆盖升级、数据保留和清理、版本排序、权限及备份回滚。
- 网关与 WAF：HTTP/HTTPS、WebSocket/SSE、大文件传输、真实客户端 IP、仅检测/拦截及策略开关，观察实际监听与失败回滚。
- 定时任务：DDNS 真实 DNS 服务商、DNSHE 续期、ACME 自动续签及部署、真实 SSH 和 FRP、通知、自动备份及日志保留；验证启停前后真实执行记录、失败重试及重启恢复，而不仅是按钮状态。
- Docker：双架构启动、健康接口、内嵌页面、实际版本及长期负载；确认 latest 指向当前正式版。
- 应用商店审核、断电恢复及生产环境长期运行须单独验证。

v3.0.0 的 [Release 47279985958](https://github.com/O96u/Fonu/actions/runs/47279985958) 全部通过。尚未独立确认真实 fnOS 的 Beta/RC 覆盖升级顺序及所有外部服务联动，相关风险保留在升级指南。历史阶段审查报告可通过 [Git 历史](https://github.com/O96u/Fonu/tree/cd92fee54f195fe2a370b9bcf25536c5fed04cd1/docs) 查询。

## 架构命名与工作流清理

后续 FPK、构建产物名称及 Docker 分架构版本标签统一使用 `x86_64` / `arm64`。Go `GOARCH=amd64`、OCI 平台 `linux/amd64`、上游 fnpack/frpc 文件名和 fnOS Manifest `platform=x86` 保持原样。历史发布资产及校验和不改名。已完成 Beta.3 OpenWrt 补包的一次性 Recovery 工作流已删除；Release、Validation、OpenWrt 及独立 Package acceptance 验收继续保留。
