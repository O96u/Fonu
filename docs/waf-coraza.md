# Coraza + OWASP CRS（接入草案）

- Coraza v3.8.1、配套 recommended 配置、CRS v4.30.0，编译时内置，不在运行时下载规则。
- 默认关闭；每个自动生成的反代规则单独选择关闭、仅检测或拦截。现有规则的默认行为不变。
- 第一跳 Nginx 保留 TLS、IP 策略、认证、限流等，然后通过受权限保护的 Unix socket 进入 Go WAF；WAF 检查后才会向配置中的上游发送请求。路由元数据由部署密钥签名，避免数据库配置与已生效 Nginx 配置因回滚不同步。
- 仅检查请求阶段（HTTP 头、URI、查询及受支持请求体），不检查响应与 WebSocket 数据帧。拦截模式使用上游默认 12.5 MiB 请求体限制；检测模式可能只检查超大请求前缀。不要对大文件、WebDAV 等应用直接启用拦截，先观察实际业务。
- 事件仅保存规则编号、分类、动作、服务、客户端 IP、耗时；不存原始攻击数据、Cookie、Authorization 或请求体。分数仅在可读取 CRS 阈值规则总分时记录，其他场景暂为 0。
- Linux 目标：fnOS 同一包用户运行，Debian/Docker root 使用 www-data 组。其他 worker 运行用户需验证 socket 权限；不可用时受保护流量失败关闭，不自动绕过。
- 注意：WAF 路由的 Nginx upstream_addr 将变为 Unix socket；现有访问日志/诊断兼容性需进一步验证。上游 TLS、Host、自定义 Nginx 配置、WebSocket/SSE、大文件、备份恢复及权限需在真实环境验收。
- 当前为待验证的接入分支：需要生成并提交完整 go.mod/go.sum、执行全量 Go 测试、真实 Nginx 端到端测试、前端构建、Docker/FPK 两架构打包与性能基线，再考虑合并。
