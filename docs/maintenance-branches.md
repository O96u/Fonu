# 双版本维护

- `v2`：Nginx 反向代理稳定线，面向日常使用，继续维护 v2.0.x。
- `v3`：Go 原生反向代理正式版主线，集成 Coraza / OWASP CRS。
- v2 继续独立维护，主线正式版请见 [GitHub Latest](https://github.com/O96u/Fonu/releases/latest)。跨大版本升级应先完整备份，在独立环境验证。
- 两条分支独立测试、发布。应用内更新通知按大版本及正式/预发布渠道隔离。Docker Hub `latest` 随 v3 主线正式版更新，v2 使用 `v2.0` 和固定版本号，v2 Release 不再覆盖 GitHub Latest。
- v2 的迁移编号 031 保留，已存在的历史事件数据不删除；新安装不创建该表。v3 专属迁移从 3000 起。跨分支共享迁移保持编号和语义一致。
- 跨版本迁移、回滚及实际 NAS 运行仍须按升级指南验证。
- v3 文档及测试升级说明见 [v3 文档](https://github.com/O96u/Fonu/tree/v3/docs)；不要将 v3 迁移后的数据库直接用于 v2。
