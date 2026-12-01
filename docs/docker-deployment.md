# Docker 部署

> **v3 目前仅提供 FPK 测试版，暂不提供 Docker 镜像。** `muxui/fonu:latest` 当前仍是 v2 正式版；现阶段 Docker 安装请参照 [v2 Docker 部署文档](https://github.com/O96u/Fonu/blob/v2/docs/docker-deployment.md)。以下为 v3 后续正式开放 Docker 部署时使用的配置，镜像地址保持不变。请勿将 v3 测试数据交给当前 v2 镜像。

## Docker Compose（推荐）

将下列内容保存为 `docker-compose.yml`，也可使用仓库根目录的 [docker-compose.yml](../docker-compose.yml)。

```yaml
services:
  fonu:
    image: muxui/fonu:latest
    container_name: fonu
    restart: unless-stopped
    init: true
    stop_grace_period: 30s
    security_opt:
      - no-new-privileges:true
    network_mode: host
    volumes:
      - fonu-data:/data
    environment:
      FONU_DATA_DIR: /data
      FONU_LISTEN: "${FONU_LISTEN:-:6893}"

volumes:
  fonu-data:
```

```bash
docker compose pull
docker compose up -d
```

## Docker Run

```bash
docker run -d \
  --name fonu \
  --network host \
  --restart unless-stopped \
  --init \
  --stop-timeout 30 \
  --security-opt no-new-privileges:true \
  -v fonu-data:/data \
  -e FONU_LISTEN=:6893 \
  muxui/fonu:latest
```

两种方式任选其一。访问 `http://<NAS-IP>:6893` 初始化管理员，反代端口在管理后台按服务配置。更新时保留原数据目录、卷、Compose 项目名及自定义配置，不执行 `docker compose down -v`。

加密密钥由程序自动生成并持久化。旧实例如曾显式设置密钥，升级时继续使用原值以免已有加密凭据无法解密。

## 更新与数据备份

Docker 镜像正式开放后，Compose 用户可通过以下命令更新：

```bash
docker compose pull
docker compose up -d
```

Docker Run 用户在备份后拉取镜像、停止并删除旧容器，使用原命令重新创建：

```bash
docker pull muxui/fonu:latest
docker stop fonu
docker rm fonu
```

请保留原卷及环境配置。已有使用绑定挂载的实例继续使用原路径，不能直接切换为空卷。Compose 的卷通常带项目名前缀，切换部署方式前须确认实际卷名。

跨 v2/v3 架构升级必须先阅读 [升级说明](v3-upgrade.md)，完整备份 /data（含隐藏密钥文件），停止旧进程，并确认正式版发布状态。降级须恢复对应版本数据，不能直接使用已迁移的数据库。

## 开发者源码构建

仅自行编译时使用 `docker-compose.build.yml`，不属于官方 Docker 镜像发布方式。
