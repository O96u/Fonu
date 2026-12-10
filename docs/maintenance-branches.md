# 版本维护状态

**v1 / v2 已停止维护（EOL），v3 为唯一维护主线。**

本分支是历史 Nginx 版本，仅保留源码、文档及历史安装资源，不再发布功能更新、缺陷修复或安全更新。不建议继续在生产或公网环境运行旧版。

- [当前版本维护策略](https://github.com/O96u/Fonu/blob/v3/docs/maintenance-branches.md)
- [最新正式版](https://github.com/O96u/Fonu/releases/latest)
- [v3 升级与数据兼容](https://github.com/O96u/Fonu/blob/v3/docs/v3-upgrade.md)

历史 Docker 标签 `v2.0` 与固定版本号仅供必要恢复；`latest` 指向 v3。跨大版本迁移前请完整备份并在独立环境验证，不要直接使用 v3 迁移后的数据库启动 v2。

历史迁移编号及已有数据保留：v2 的迁移编号 031 不变，v3 专属迁移从 3000 起。
