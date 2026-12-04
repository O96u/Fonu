# Docker 部署

本指南面向 v2 维护线，使用 [muxui/fonu:v2.0](https://hub.docker.com/r/muxui/fonu) 或固定 v2 版本，支持 amd64 / arm64。`latest` 随 v3 正式版更新；跨大版本升级请阅读 [v3 升级说明](https://github.com/O96u/Fonu/blob/v3/docs/v3-upgrade.md) 并备份。

## Docker Compose（推荐）

将以下内容保存为 `docker-compose.yml`，也可以直接使用仓库根目录的 [docker-compose.yml](../docker-compose.yml)。

```yaml
services:
  fonu:
    image: muxui/fonu:v2.0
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
      FONU_LISTEN: ${FONU_LISTEN:-:6893}
      FONU_TLS_CERT_FILE: ${FONU_TLS_CERT_FILE:-}
      FONU_TLS_KEY_FILE: ${FONU_TLS_KEY_FILE:-}
      # To enable HTTPS, mount a certificate directory read-only under volumes,
      # e.g. ./console-tls:/console-tls:ro, and set both TLS file paths.
      FONU_SESSION_SECRET: ${FONU_SESSION_SECRET:-}
      FONU_NGINX_HTTP_PORT: ${FONU_NGINX_HTTP_PORT:-18080}
      FONU_NGINX_HTTPS_PORT: ${FONU_NGINX_HTTPS_PORT:-9443}

volumes:
  fonu-data:
```

在该目录运行：

```bash
docker compose pull
docker compose up -d
```

NAS 的 Compose 管理器也可直接粘贴 YAML。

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
  -e FONU_NGINX_HTTP_PORT=18080 \
  -e FONU_NGINX_HTTPS_PORT=9443 \
  muxui/fonu:v2.0
```

两种方式任选其一。访问 `http://<NAS-IP>:6893` 初始化管理员。host 网络下注意主机端口冲突。v2 的端口环境变量与已有部署兼容，已有反代规则的监听配置不会因更新文档而改变。

## 更新与数据备份

升级前完整备份 /data（含隐藏文件、密钥、数据库与证书）。Compose 用户保持原项目名、卷及环境配置不变：

```bash
docker compose pull
docker compose up -d
```

Docker Run 用户先拉取镜像，再停止、删除旧容器，按原有参数重新创建：

```bash
docker pull muxui/fonu:v2.0
docker stop fonu
docker rm fonu
```

重新执行原 docker run 命令，保留原挂载路径、卷和自定义配置。已有使用 `./data:/data` 的实例继续使用原绑定挂载，不要直接改成新命名卷。Compose 卷一般带项目名前缀，切换部署方式前确认实际数据位置。不要执行 `docker compose down -v`。

新实例自动生成并保存加密密钥；已有显式设置密钥的实例继续传入原值。不要删除密钥文件或将已有数据挂载到新建空卷。
