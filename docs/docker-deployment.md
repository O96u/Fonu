# Docker 部署

> v3 为 Go 原生反向代理重构测试版，不建议普通用户更新。日常使用请参考 v2 分支文档。v3 测试镜像从启用 Docker 发布流程后的首个成功发布版本开始提供；此前发布的 beta.17 等仅有 FPK，不能使用下方镜像部署命令安装这些旧版本。请先查看 [Docker Hub Tags](https://hub.docker.com/r/muxui/fonu/tags) 确认镜像已发布。

支持 Linux / NAS 上的 Docker（amd64、arm64）。使用 host 网络，管理后台默认 6893，反代监听在应用内按服务配置。无需安装 Go、Node.js 或自行编译。

## 镜像标签

| 标签 | 说明 |
| --- | --- |
| `muxui/fonu:v3-beta` | v3 最新已发布的 Beta 镜像 |
| `muxui/fonu:v3-rc` | v3 RC 镜像，首次 RC 发布后可用 |
| `muxui/fonu:3.0.0-beta.N` | 指定 Beta 版本，将 N 换成实际已发布版本 |
| `muxui/fonu:v3` | v3 正式版发布后可用 |
| `muxui/fonu:latest` | v2 正式版，不用于 v3 |

## 方式一：Docker Compose（推荐）

创建单独目录，保存下列内容为 `docker-compose.yml`（或使用仓库根目录的同名文件）：

```yaml
services:
  fonu:
    image: muxui/fonu:${FONU_VERSION:-v3-beta}
    container_name: fonu-v3-test
    restart: unless-stopped
    init: true
    stop_grace_period: 30s
    security_opt:
      - no-new-privileges:true
    network_mode: host
    volumes:
      - fonu-v3-test-data:/data
    environment:
      FONU_DATA_DIR: /data
      FONU_LISTEN: "${FONU_LISTEN:-:6893}"

volumes:
  fonu-v3-test-data:
```

在该目录运行：

```bash
docker compose pull
docker compose up -d
docker compose logs -f
```

指定版本时，在同目录创建 `.env`，填写 `FONU_VERSION=实际已发布的版本标签`（不带 v，例如版本号形式为 3.0.0-beta.N）。NAS 的 Compose 项目也可直接粘贴上述 YAML。

## 方式二：Docker 命令

若不使用 Compose，可直接运行：

```bash
docker run -d \
  --name fonu-v3-test \
  --network host \
  --restart unless-stopped \
  --init \
  --stop-timeout 30 \
  --security-opt no-new-privileges:true \
  -v fonu-v3-test-data:/data \
  -e FONU_DATA_DIR=/data \
  -e FONU_LISTEN=:6893 \
  muxui/fonu:v3-beta
```

两种方式任选其一，不要在同一主机重复启动同名实例。Compose 创建的卷通常带项目名前缀，与上面 docker run 的卷名称不一定相同；切换部署方式时先确认原卷名称并保留原数据。

## 首次使用

浏览器访问 `http://<NAS-IP>:6893`，初始化管理员。容器无需 privileged 模式，也无需挂载 Docker socket。主机网络模式下请确认端口未被其他应用占用；如果管理端口冲突，可将 FONU_LISTEN 改为其他空闲端口，例如 `:16893`。

加密密钥首次安装自动生成并保存在数据目录内。重启和升级使用原密钥，无需手工配置。

## 持久化与升级

数据库、证书、密钥及配置位于 /data。升级前停止容器并完整备份数据卷（包括隐藏文件），不要与 v2 共用数据卷。已有实例使用原数据卷和原 Compose 项目名；不要执行 docker compose down -v。

Compose 更新：

```bash
docker compose pull
docker compose up -d
```

docker run 更新：先备份原数据，拉取目标镜像，停止并删除旧容器，再用原命令（保留原卷及其他参数）创建新容器。

```bash
docker pull muxui/fonu:v3-beta
docker stop fonu-v3-test
docker rm fonu-v3-test
```

然后执行上方 docker run 命令。固定版本用户须先改为目标版本标签。降级须恢复升级前完整数据及匹配的镜像版本，不能直接将已迁移数据库交给旧版本。详见 [升级说明](v3-upgrade.md)。

## 源码构建（开发者）

只有需要自行编译时，才使用仓库中的 `docker-compose.build.yml`：

```bash
docker compose -f docker-compose.build.yml up -d --build
```
