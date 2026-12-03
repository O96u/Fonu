# v3 发布前验收

本文件为验收范围和复现方法，不代表尚未运行的测试已经通过。

- 普通 Validation：Go 全量测试、Race、go mod verify、govulncheck、pnpm audit、静态资源、CSS 语法、Chromium 工作区、FPK 生命周期模拟。
- 网关与 SQLite 专项：各 120 秒真实 HTTP / WAF 并发及持续写入、查询、清理；可将 FONU_GATEWAY_SOAK_SECONDS 或 FONU_SQLITE_SOAK_SECONDS 调整至 1800 秒独立运行。
- Package acceptance：amd64/arm64 普通和 Root 未签名包；本地 Docker 双架构镜像构建及 HTTP 健康检查，不上传 Docker Hub、不建立 Release、不使用开发者签名私钥。
- 真机验收仍须在飞牛设备完成：普通签名安装、Root 安装、历史版本覆盖升级与完整卸载、WebSocket/SSE 长连接、大文件传输、外网 TLS、DDNS/ACME/FRP 真实供应商、断电与回滚、长时间生产负载。

依赖升级使用 Go 官方模块解析和校验流程生成 go.mod/go.sum，禁止跳过校验。品牌 PNG 保持透明背景和原始比例，最大边长 192px。地图数据分范围动态加载，已有 ECharts 功能不移除。
