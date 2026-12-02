# v3 飞牛 FPK 签名迁移
范围仅限 v3；v2 保持原状。2026-11-19 文档更新记录称 fnpack 1.3.3 支持打包签名：[官方文档](https://developer.fnnas.com/docs/cli/fnpack/)；[文档镜像](https://github.com/ckcoding/fnnas-docs/blob/main/ALL_DOCS.md)。当前官方文档站无法直接读取完整签名参数，因此不猜测参数，不假设 SHA256 等价于应用签名。

## 开发者证书
在自己的安全电脑执行（不要覆盖已有私钥）：

```bash
umask 077
openssl req -new -newkey rsa:2048 -nodes -keyout developer.key -out developer.csr -subj "/CN=fnOS Development/O=fnOS/OU=P1"
```

仅上传 developer.csr 至飞牛开发者中心；下载签发证书。私钥不可上传到聊天、公开仓库或构建产物。Linux 下可先执行：

```bash
chmod 600 developer.key
bash packaging/fonu-fpk/scripts/check-signing-material.sh developer.key developer.crt
```

文件名 developer.crt 为示例，以实际下载证书文件为准。该检查只验证 PEM 公私钥匹配、权限和日期，不验证官方信任链。测试使用自签名临时证书，不冒充官方签发证书。暂不注入任何 Actions 签名 Secrets。

## 测试包与发布门禁
fnpack 1.3.3 使用明确的 --nosign 生成仅供开发及个人设备测试的 _unsigned.fpk，保留 AMD64/ARM64 和普通/Root 测试变体。新版工具的可信 SHA256 配置为仓库变量 FNPACK_133_LINUX_AMD64_SHA256；旧 1.2.3 的摘要不可复用。Validation 中独立诊断任务只输出官方下载候选文件摘要及帮助，不接触签名凭据；观测摘要本身不代表官方认证。Release 使用固定 HTTPS URL 和独立核对过的摘要，不接受未校验二进制。

暂时禁止公开发布 v3 FPK（包含 Beta），避免误分发未签名包。选择 v3 的 Release 手动构建且 publish=false 可生成短期测试 Artifacts；未签名包不保证在新系统可安装，不能用于应用审核或公开分发。保留既有正式版和 Release，不删除历史资产。签名参数、官方验签机制、证书信任、签名后归档结构、旧包覆盖升级及 Root 分发限制需要通过官方工具与测试设备确认后，才能启用签名构建和发布。普通包保留 run-as=package 作为上架候选。

GitHub 公共仓库 Actions Artifacts 并不是私有存储，命名为设备测试包不等于限制访问；不要把证书私钥、实际签名凭据或内部数据放入 Artifacts。
