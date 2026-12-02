# v3 飞牛 FPK 签名迁移
范围仅限 v3；v2 保持原状。2026-11-19 文档更新记录称 fnpack 1.3.3 支持打包签名：[官方文档](https://developer.fnnas.com/docs/cli/fnpack/)；[文档镜像](https://github.com/ckcoding/fnnas-docs/blob/main/ALL_DOCS.md)。官方工具探测 CI #46837776487 已确认 fnpack 1.3.3 支持 `build --key FILE --cert FILE` 和 `--nosign`。SHA256 不等于应用签名。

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

文件名 developer.crt 为示例，以实际下载证书文件为准。该检查只验证 PEM 公私钥匹配、权限和日期，不验证官方信任链。测试使用自签名临时证书，不冒充官方签发证书。手动签名测试使用仓库 Secrets `FNPACK_DEVELOPER_KEY`、`FNPACK_DEVELOPER_CERT`（PEM 原文）；仅在打包步骤写入 runner 临时目录，限制权限，完成后清理。

## 测试包与发布门禁
fnpack 1.3.3 使用明确的 --nosign 生成未签名 FPK。普通 `_unsigned.fpk` 仅供本地调试；`_root_unsigned.fpk` 始终未签名，允许 GitHub 手动分发，不提交飞牛商店。新版工具的可信 SHA256 配置为仓库变量 FNPACK_133_LINUX_AMD64_SHA256；旧 1.2.3 的摘要不可复用。Validation 中独立诊断任务只输出官方下载候选文件摘要及帮助，不接触签名凭据；观测摘要本身不代表官方认证。Release 使用固定 HTTPS URL 和独立核对过的摘要，不接受未校验二进制。

v3 Beta 公开发布要求同一次构建中的四个包：普通 AMD64/ARM64 开发者签名 FPK，以及 Root AMD64/ARM64 未签名 FPK。Root 先打包并独立上传，不读取开发者证书或私钥；普通签名失败不回退至未签名，整套公开发布仍会停止，已上传的 Root Artifacts 可独立取得。普通未签名调试包不能进入 Release。保留 v2 正式版；新 Beta 发布成功后按既有策略清理同系列旧 Beta Release 和 Tags。RC 与正式版仍保持门禁。普通包保留 run-as=package 作为飞牛商店送审候选；实际官方独立验签、商店审核、设备信任和迁移仍待确认，Root 不保证在限制未签名包的设备上可安装。

GitHub 公共仓库 Actions Artifacts 并不是私有存储，命名为设备测试包不等于限制访问；不要把证书私钥、实际签名凭据或内部数据放入 Artifacts。

## 签名测试
在 v3 Release 手动入口选合法 Beta tag，signing=signed，publish=false，构建双架构普通签名与 Root 未签名包。选择 signing=unsigned 时，两种权限包均不签名，只生成 Artifacts。publish=true 必须使用 signed，Release 发布普通 `fonu_<version>_<arch>.fpk` 和 Root `fonu_<version>_<arch>_root_unsigned.fpk`，SHA256SUMS 覆盖四个包。所有包仍执行归档、架构、负载摘要和权限检查；普通签名包需要手动送审，不自动上架。

## fnpack 1.3.3 版本格式
签名构建 #46843391791 已通过真实开发者证书和私钥检查，fnpack 拒绝 `3.0.0-beta.21`，要求 `x.y.z[-r]` 全为整数。FPK Manifest 使用 `3.0.0-21`，应用编译版本和产物名称仍使用 `3.0.0-beta.21`；beta.N 映射为数字修订 N。正式版本保持 x.y.z；RC 暂拒绝，避免与 Beta 修订冲突。旧未签名包覆盖升级及最终正式版排序仍须飞牛真机验证，不据此保证兼容。签名包验签仍待验证。

从 beta.22 起新包名 com.muxui.fonu 与开发者中心登记一致。旧 fonu 包不能覆盖安装，请参照 [迁移说明](fpk-identity-migration.md)。实际设备信任和迁移尚待验证。
