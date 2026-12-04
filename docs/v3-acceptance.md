# v3 发布前验收

本文件为验收范围和复现方法，不代表尚未运行的测试已经通过。

- 普通 Validation：Go 全量测试、Race、go mod verify、govulncheck、pnpm audit、静态资源、CSS 语法、Chromium 工作区、FPK 生命周期模拟。
- 网关与 SQLite 专项：各 120 秒真实 HTTP / WAF 并发及持续写入、查询、清理；可将 FONU_GATEWAY_SOAK_SECONDS 或 FONU_SQLITE_SOAK_SECONDS 调整至 1800 秒独立运行。
- Package acceptance：amd64/arm64 普通和 Root 未签名包；本地 Docker 双架构镜像构建及 HTTP 健康检查，不上传 Docker Hub、不建立 Release、不使用开发者签名私钥。
- 真机验收仍须在飞牛设备完成：普通签名安装、Root 安装、历史版本覆盖升级与完整卸载、WebSocket/SSE 长连接、大文件传输、外网 TLS、DDNS/ACME/FRP 真实供应商、断电与回滚、长时间生产负载。

依赖升级使用 Go 官方模块解析和校验流程生成 go.mod/go.sum，禁止跳过校验。品牌 PNG 保持透明背景和原始比例，最大边长 192px。地图数据分范围动态加载，已有 ECharts 功能不移除。

### P2 前端构建质量

全球 GeoJSON 坐标保留六位小数（最大单轴误差约 0.056 米），对可能造成同一环顶点合并的坐标保留原始精度。保留全部 217 个地理要素、1083 个多边形、1086 个环、26273 个坐标点及环方向，不简化行政边界。两种地图使用 Vite 指纹化 JSON 资源按需读取，支持失败重试和取消过期请求。构建后验证资源哈希、几何结构及地图组件体积。Node/pnpm 安装 Action 使用官方已发布版本，应用依旧使用 Node 22 与 pnpm 10.28.2，不屏蔽第三方弃用告警。

正式版发布工作流保留完整自动化验收，并新增双架构 Docker 启动与版本检查。维护者批准使用 `3.0.0` Manifest 发布，不代表真机覆盖升级排序已经验证。
