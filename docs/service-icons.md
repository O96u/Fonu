# 服务图标
Fonu 优先从已保存的内网 HTTP(S) 上游（仅 RFC1918/ULA 字面地址）发现图标，再尝试公网入口及已知服务图标。仅允许同源跳转及图标链接，不发送凭证，不关闭 TLS 证书验证，不访问任意内网主机或链路本地/回环地址。支持 ICO、PNG、JPEG、GIF、WebP，HTML link 及 Web App Manifest；暂不直接提供未净化的 SVG。

图标持久缓存位于 data/cache/service-icons，最多 256 个条目、单图标 256 KiB，成功缓存 7 天，失败 6 小时；刷新失败时可暂时保留最近 30 天内的旧图标。浏览器缓存 24 小时，配置变更使用版本参数；页面切换不再进行自动重试。缓存为可重建数据。

参考 [Besticon](https://github.com/mat/besticon) 的发现思路。已知服务名使用 [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons)（Homarr Labs，Apache-2.0）和 [selfh.st/icons](https://github.com/selfhst/icons)（CC BY 4.0，飞牛影视图标）；仅发送固定公开图标路径，不发送用户域名或实际服务名称。各品牌商标归原权利人所有。未引入上述项目的程序代码，也未打包完整图标库。

## v3 自动识别与缓存
服务图标仅支持自动识别，不提供上传、更换或重置入口。识别失败显示默认图标；已保存的历史自定义图标不再读取或显示，原数据库迁移保留以兼容历史测试数据。自动识别支持私网子路径、扩展常见服务精确匹配；并发等待直接读取该次结果，不受缓存淘汰影响。SVG 自动栅格化仍待独立安全评估。
