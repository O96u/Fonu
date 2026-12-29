# Fonu MCP 使用与工具参考

适用于 Fonu v3.1.1 的原生 MCP Server。已部署的旧版可能缺少部分功能，请以客户端执行 `tools/list` 返回的工具清单为准。

**最多提供 16 个工具。** 默认关闭 MCP。读取范围、日志权限、单服务 WAF 写入和发布审批按客户端配置。

| 你想做什么 | 需要的权限 | 首先调用 |
| --- | --- | --- |
| 确认连接到了哪台实例、查看运行版本 | 基础 | `get_system_status` |
| 找到代理服务 ID、核对域名和端口 | 基础 | `list_services` |
| 排查证书即将到期的站点 | 基础 | `list_certificates` |
| 区分实际拦截、规则命中和预计拦截 | 日志 | `get_waf_summary`、`query_waf_logs` |
| 查看近期 5xx、响应耗时 | 日志 | `query_access_logs` |
| 了解指定服务的策略、查询规则目标变量 | 基础 | `get_service_waf` |
| 只调整一个服务并检查差异 | 单服务 WAF 写入 | `preview_service_waf`、`apply_service_waf` |

## 权限组合

读取范围内的 WAF 策略、变更历史和配置预览均无需审批。日志查询和历史模拟还需开启日志权限。只读预览返回 `writable: false` 和差异，不生成发布凭据，也不会覆盖已有预览。可写服务的预览额外返回 `preview_id` 和 `expires_at`。只有提交发布（含回滚）时才触发审批，开启自动发布的客户端可直接发布。

| 日志开关 | 授权写入的服务 | 最多可见工具 | 可以修改的范围 |
| --- | --- | ---: | --- |
| 关 | 无 | 7 | 无 |
| 开 | 无 | 14 | 无 |
| 关 | 指定一个或多个 | 9 | 指定服务的 WAF |
| 开 | 指定一个或多个 | 16 | 指定服务的 WAF |

只分析一个站点时，将读取范围设为该服务并打开日志权限。省略 `service_id` 仍受此限制。服务列表和日志只返回授权服务，访问记录仅使用能确认服务归属的原生网关数据。实例统计受限，证书列表不可用。若同时授予写权限，只能选择同一服务。全实例读取令牌可多选可写服务。选择写入目标不会缩小读取范围。

新版 Fonu 在管理端口提供 `/mcp`，无需额外进程。默认关闭，沿用后台 IP 访问限制。客户端需要支持 Streamable HTTP、无状态 POST 和 Bearer 令牌。请使用 HTTPS 或本机回环地址。该接口拒绝携带 Origin 的请求，适用于非浏览器客户端。

## 开启与接入

1. 在「系统设置 → MCP 管理」点击「新建客户端令牌」。每个客户端用一个唯一名称，例如「NAS 巡检」和「Umami 运维」。默认只读，按需勾选日志或选择一个或多个可写 WAF 的服务。
2. 可选填过期时间，留空表示长期有效。点击「生成令牌」，保存仅显示一次的令牌。后台仅保存令牌摘要。
3. 将令牌通过密钥管理器注入客户端环境变量 `FONU_MCP_TOKEN`。不要将令牌写入 URL、项目文件或聊天。
4. 以 Codex 为例，替换下面的管理域名。使用独立名称以便与离线工具区分。

```sh
codex mcp add fonu-live --url https://admin.example.com/mcp --bearer-token-env-var FONU_MCP_TOKEN
```

重新打开客户端，要求它调用 fonu-live 的 get_system_status 核对版本和时间。反代需要转发 Authorization 和 MCP 协议请求头，并允许 POST 到 /mcp。

### 验证连接

| 客户端设置 | 填写内容 |
| --- | --- |
| 传输方式 | Streamable HTTP |
| 本机预览地址 | `http://127.0.0.1:16893/mcp`，仅限客户端与预览服务同机运行 |
| 部署地址 | Fonu 管理端的实际协议、域名和端口，加上 `/mcp` |
| 认证方式 | HTTP Bearer。客户端若有专用令牌输入框，只填令牌本身 |
| 自定义请求头 | 客户端没有专用令牌输入框时，设置 `Authorization: Bearer <令牌>` |

连接后依次检查三个结果。

1. 调用 `get_system_status`，确认版本、启动时间和当前时间合理。开发构建可能显示 `dev`。
2. 调用 `list_services`，核对域名和端口。空实例可能返回空数组。
3. 在读取范围内调用 `get_service_waf`，核对 `policy.service_id` 和 `policy.domain`。这一步不会发布变更。

同一客户端若保留旧的本地日志快照工具，请选择指向 HTTP 地址的 `fonu-live` 连接。离线快照无法读取实时配置或发布策略。

## 飞牛 NAS 推荐接入方式 · Tailscale Serve

适用场景为助手运行在 tailnet 内的电脑、服务器或同网主机上。只在浏览器所在设备安装 Tailscale，无法让外部云端执行器自动进入 tailnet。以下部署无需公网端口映射，不使用 Funnel。

示例链路为 AI 客户端 → `https://nas.example.ts.net:8443/mcp` → NAS 上的 Serve 终止 TLS → `http://127.0.0.1:6893/mcp`。将域名、两台设备的 Tailscale 地址、端口替换为实际值。

### 第一步 · 先限制 tailnet 访问

推荐用设备标签授权。助手或 NAS 的 Tailscale 地址变化时，只要标签保持不变，就无需修改这条 grant。Fonu 后台按地址配置的允许列表仍需单独核对。

1. 在现有 `tagOwners` 中声明 `tag:ai-assistant` 和 `tag:nas`。示例允许 `autogroup:admin` 分配这两个标签。若标签已存在，请核对并保留原有所有者。
2. 给运行 AI 助手的节点打上 `tag:ai-assistant`，给飞牛 NAS 打上 `tag:nas`。检查哪些设备也持有这些标签，授权对所有匹配的设备生效。
3. 将下方 `grants` 数组中的对象追加到现有 `grants`，再把 `tests` 中的对象追加到现有 `tests`。**不要用整段示例覆盖现网策略，也不要重复声明已有的顶层键。**

```json
{
  "tagOwners": {
    "tag:ai-assistant": ["autogroup:admin"],
    "tag:nas": ["autogroup:admin"]
  },
  "grants": [
    {
      "src": ["tag:ai-assistant"],
      "dst": ["tag:nas"],
      "ip": ["tcp:8443"]
    }
  ],
  "tests": [
    {
      "src": "tag:ai-assistant",
      "proto": "tcp",
      "accept": ["tag:nas:8443"],
      "deny": ["tag:nas:6893", "tag:nas:22"]
    }
  ]
}
```

**检查叠加授权。** 这条 grant 只放行 TCP 8443，但其他匹配的 grants 和已有 ACL 仍会生效。检查默认全放行规则（如 `*` 到 `*` 的所有端口）、`autogroup:member` 的全通授权及其他标签授权。只要有宽泛规则也匹配目标来源和 NAS，就无法靠这条 grant 限制端口。成员身份和标签身份不同，核对时要看规则实际匹配的设备。

`tests` 中的 `deny` 只是断言，不能撤销其他放行。示例验证 TCP 8443 可达、6893 和 22 不可达，未覆盖其他端口。如果测试失败，请先检查冲突的授权。字段说明见 [Tailscale 策略文件参考](https://tailscale.com/docs/reference/syntax/policy-file) 和 [grants 语法](https://tailscale.com/docs/reference/syntax/grants)。

若不使用标签，可在 grant 中改用助手节点的 `"src": ["100.101.102.103"]` 和 NAS 的 `"dst": ["100.101.102.104"]`，保留 `"ip": ["tcp:8443"]`。将示例地址换成实际地址，并同步调整测试的来源和目标。

**端口限制不等于路径限制。** 下方命令会代理整个 Fonu 管理端，获准的客户端也能访问后台登录页和管理 API 入口。MCP 令牌不授予管理员会话。若要求该端口只能访问 MCP，请在 Serve 与 Fonu 之间增加仅接受精确路径 `POST /mcp` 的本机代理，其他路径拒绝，保留真实来源链，并按实际代理链配置可信代理。

### 第二步 · 配置 Fonu 的「仅内网」

1. 先确认 NAS 本机能用 HTTP 访问管理端口。推荐让后端只监听回环，或用防火墙限制原始端口。Docker 部署检查容器端口映射及 Fonu 实际看到的对端 IP。不要将管理端口映射到公网。
2. 通过另一条仍可用的受信管理通道操作，例如从内网电脑访问 NAS 的管理地址。在「系统设置 → 账户安全 → 后台访问控制」打开「禁止外网访问后台」。
3. 在「可信反向代理 IP」填入 **127.0.0.1**，前提是 Fonu 实际看到的 TCP 对端就是它。若对端为 `::1` 或容器网桥地址，只填写已核实并由你控制的代理 IP。不要把整个 tailnet 当作可信代理。
4. 在「额外允许的 IP / CIDR」填入助手节点的 **100.101.102.103/32**。Fonu 不会将 `100.64.0.0/10` 自动判作私网。若另有管理员经 Serve 管理，也要放行其实际客户端地址。实际使用 IPv6 时按真实来源核对 ACL 和后台策略。
5. 保存前核对面板显示的连接地址和识别客户端。可信代理必须传入有效的 `X-Forwarded-For`。标记回环为可信代理后，从相同回环地址发起、没有此头的直接管理请求也会被拒绝。若当前通道因此被阻止，面板会拒绝保存。先建立独立管理通道，再切换策略。不要为了接入而取消来源验证。

### 第三步 · 在 NAS 上启用 Serve

先确认 Tailscale 已登录、tailnet 可使用 HTTPS 证书，且所选 HTTPS 端口没有被 MoviePilot 等其他服务占用。按 NAS 权限需要使用 sudo。

```sh
tailscale serve status
tailscale serve --bg --https=8443 http://127.0.0.1:6893
tailscale serve status
```

以 Serve 输出的完整 HTTPS 域名和端口为准。不要把本机回环地址复制到远程助手。若需撤下此入口，仅关闭对应端口，避免使用会影响其他应用入口的 reset。

```sh
tailscale serve --https=8443 off
```

### 第四步 · 连接与验收

在助手的执行环境中提供专属的 `FONU_MCP_TOKEN`，并使用实际域名运行以下命令。

```sh
codex mcp add fonu-nas --url https://nas.example.ts.net:8443/mcp --bearer-token-env-var FONU_MCP_TOKEN
```

在授权节点用新连接调用 `tools/list` 和 `get_system_status`。在未授权节点确认连接被 tailnet 拒绝。额外检查 NAS 原始管理端口没有经其他网络路径对外开放。不要通过浏览器地址栏 GET 或 `/healthz` 判断 MCP 鉴权是否成功。

| 回环 HTTPS 反代测试条件 | 预期结果 |
| --- | --- |
| 仅内网，带转发头但未信任对端 | 403 |
| 只信任回环代理，未放行助手的 100.x 地址 | 403 |
| 两项均已配置，Bearer 错误且还存在令牌 | 401 |
| 两项均已配置，Bearer 有效，外部 Host 和 X-Forwarded-Proto 为 https | 200，返回工具列表 |

项目测试用本机 HTTPS 前端和 HTTP 回环后端复现上述链路，模拟真实客户端地址。实际 NAS 上仍需核对 Serve 的域名、转发头、容器网络和 ACL。Fonu 不根据 X-Forwarded-Proto 选择令牌权限，浏览器 Origin 限制仍然生效。

参考 [Tailscale Serve 命令](https://tailscale.com/docs/reference/tailscale-cli/serve) 和 [访问策略与测试语法](https://tailscale.com/docs/reference/syntax/policy-file)。

## 查询工具速查

| 工具 | 数据 |
| --- | --- |
| get_system_status | 版本、启动时间、网关计数 |
| list_services | 服务 ID、域名、监听端口和 HTTPS 状态 |
| list_certificates | 证书 ID、域名、到期时间 |
| get_waf_summary | 最近 24 小时的 WAF 汇总，可指定 service_id |
| query_waf_logs | 最近的 WAF 事件，可指定 service_id、rule_id |
| query_access_logs | 最近的访问时间、域名、方法、状态码、响应时间和可用的请求 ID |

后三项需要日志权限。下文另列诊断、模拟与变更工具。日志只提供脱敏信息，不返回原始请求正文或客户端 IP。域名、路径及字段名称可能来自外部请求，请将其视为不可信数据。

## 参数与返回值

以下示例均为 MCP 的 `arguments` 对象。工具成功时，`result.content` 中的文本包含 JSON。工具级错误可能仍返回 HTTP 200，集成程序还应检查 JSON-RPC 的 `error` 和 `result.isError`。

列表默认返回 20 条，最大 50 条。汇总和系统状态不受 `limit` 影响。

### 1. get_system_status

无需参数，传 `{}`。返回 `version`、`started_at`、`now`。代理模块可用时，还返回网关引擎 `engine` 和访问处理计数 `access_completed`、`access_failed`。计数不能直接当作 HTTP 2xx 或 5xx 数量。全实例令牌还可读取堆内存和 goroutine 数。Linux 支持时返回进程 RSS、主机内存、进程 CPU 累计时钟及主机 CPU 计数。使用两次采样的差值计算占比。单服务令牌不返回这些指标或全局计数。

### 2. list_services

输入示例为 `{"limit":50}`。每条记录含 `id`、`domain`、`port`、`https`。使用返回的整数 ID 定位服务。列表未提供上游地址、全部绑定域名、服务启停状态或完整代理配置。达到 50 条时无法据此断定已覆盖全部服务。

### 3. list_certificates

输入示例为 `{"limit":50}`。每条记录含 `id`、`domain`、`expires_at`。客户端可以将有效期与系统时间比较，计算未来 30 天内到期的证书。过期时间为空时应标为未知。此工具无法续签、部署证书或读取私钥。

### 4. get_waf_summary

传 `{}` 查看授权范围，或传 `{"service_id":9}` 查看一项服务。默认统计最近 24 小时，实际起点受日志保留期影响。按请求事件统计，一条请求触发多个规则仍计为一个事件。

| 字段 | 解释 |
| --- | --- |
| `from`、`to` | 实际统计区间，UTC |
| `detect`、`block`、`whitelist` | 检测、实际拦截、白名单事件数 |
| `preview` | 网关预览流量，单独统计，与 MCP 的配置预览无关 |
| `categories` | 分类和事件数，字段为 `category`、`count` |
| `trend` | 以 4 小时分桶的起点和各类处置数量 |
| `inspected`、`inspected_hits` | 已完成的原生访问记录中，受检请求数和命中数 |
| `threshold_hits`、`would_block_hits`、`score_known` | 达到阈值、预计拦截、评分已知的请求数 |
| `dropped` | WAF 存储端的丢弃计数，不按当前服务或查询时段过滤 |

计算命中率时使用同一来源的 `inspected_hits / inspected`。分母为 0 时应报告暂无样本。事件记录和访问记录的保留、丢弃情况可能不同，两个来源的数字不一定相等。

### 5. query_waf_logs

可按服务、规则、动作 `action`（detect、block、whitelist）、RFC3339 时间 `from` 和 `to` 筛选。用 `offset`（0 至 200000）翻页。以下查询服务 9 中命中规则 931100 的近期事件。

```json
{"service_id":9,"rule_id":931100,"limit":20}
```

返回 `events` 数组和 `more`。当 `more` 为真时，仍有未返回的匹配事件。需要更长历史可在面板日志中心筛选、导出。

| 事件字段 | 用法 |
| --- | --- |
| `id`、`time`、`service_id` | 定位事件、时间和服务 |
| `rule_ids` | 同一请求命中的规则编号列表 |
| `score`、`threshold` | 本次评分与入站阈值 |
| `action`、`would_block` | 实际处置与预计拦截。预计值为 null 时表示未知 |
| `partial` | 是否仅完成部分检查 |
| `request_id` | 可用时，与近期访问记录进行关联 |

事件可包含方法、脱敏路径、规则及目标字段、审核结果和策略版本。检测模式下 `would_block=true` 仅代表预计拦截。缺少字段证据时，不应直接扩大例外范围。

### 6. query_access_logs

输入示例为 `{"limit":30}`。返回近期访问记录数组，包含 `time`、`domain`、`method`、`status`、`response_time`、`request_id`。原生网关记录的响应时间单位为秒。读取日志尾部并应用保留策略后，结果可能少于请求条数。

可用 `service_id` 限定服务。样本错误比例不能代表全天错误率。按请求 ID 关联日志请用下文的 `get_request_trace`。

## 单服务 WAF 写入

已有令牌不会自动取得写权限。通过「修改并轮换」调整读取范围、可写服务和审批方式，再更新对应客户端。升级保留旧令牌的全实例读取范围，原先可直接发布的令牌仍可直接发布。

新建可写令牌默认需要管理员审批。仅在明确允许客户端自行发布时开启自动应用。建议先查看历史影响，再预览和提交。

| 工具 | 用途 |
| --- | --- |
| get_service_waf | 返回授权服务的模式、有效规则组、等级、阈值、例外和可配置规则文件。传入 rule_id 可查具体规则的目标变量等元数据 |
| preview_service_waf | 输入 service_id 和 patch，校验后返回前后差异、是否创建独立规则组及可写时的 preview_id。预览不模拟历史流量 |
| apply_service_waf | 输入相同的 service_id 和 preview_id，重新检查授权、配置版本和绑定关系，按令牌设置进入审批或发布 |

每把令牌独立保留最近一次可提交的预览，5 分钟内有效，应用一次即失效。服务重启、该令牌轮换或配置冲突后需重新预览。工具只返回结构化策略信息，不返回自定义规则源码。

### 7. get_service_waf

传 `{"service_id":9,"rule_id":931100}` 查询读取范围内的服务策略及可选规则元数据。返回的 `writable` 表示能否修改该服务。单写入目标可省略服务 ID。多目标令牌查询策略、历史和回滚时须指定 `service_id`，回滚仅限可写服务。每次只预览和应用一个服务。

| 返回字段 | 如何理解 |
| --- | --- |
| `policy.service_id`、`domain`、`name`、`enabled` | 确认目标服务。enabled 表示代理服务是否启用 |
| `policy.mode`、`effective_mode` | 服务保存的模式和结合全局设置后生效的模式 |
| `profile_id`、`profile_name`、`inherited_profile` | policy 中的有效规则组及是否继承默认组 |
| `paranoia`、`detection_paranoia`、`inbound_threshold` | policy 中的拦截等级、检测等级和入站评分阈值 |
| `exceptions`、`disabled_files`、`detect_only` | policy 中的例外、禁用文件和仅检测规则 |
| `crs_version`、`configurable_files` | 当前 CRS 版本和允许配置的规则文件名 |
| `rule`、`file` | 找到可查规则时返回元数据和所属文件。可核对 targets、paranoia、score_only_compatible 等字段 |

规则目录可能包含当前策略已禁用的文件。判断规则是否生效还要检查禁用文件、等级、模式和例外。查不到规则详情时，请核对版本与编号，禁止猜测文件名。

### 8. preview_service_waf

必填参数为正整数 `service_id` 和对象 `patch`。只修改传入的配置项。成功后返回 `plan.before`、`plan.after`、`plan.creates_profile`。预览仅校验配置，最终编译和网关发布仍可能失败。

**示例 A · 仅对特定字段添加例外**

假设已通过业务记录确认 Umami 的来源字段存在误报，可先查询规则 931100，再预览以下参数。将 9 替换为实际授权的服务 ID。这里的路径和字段来自示例，不能从 MCP 事件摘要自动推断。

```json
{
  "service_id": 9,
  "patch": {
    "add_exceptions": [
      {
        "exact": true,
        "path": "/api/send",
        "method": "POST",
        "rule_id": 931100,
        "variable": "ARGS",
        "field": "json.payload.referrer"
      }
    ]
  }
}
```

核对 plan.before 和 plan.after 后才调用发布工具。要撤销这条例外，将相同条目放进 remove_exceptions，重新预览并发布。新增例外必须指定方法、路径和规则 ID。省略变量和字段会放宽到该方法和路径的整条规则。例外沿用网关现有语义和 16 条上限。

**示例 B · 独立设置检测等级和阈值**

```json
{
  "service_id": 9,
  "patch": {
    "mode": "detect",
    "paranoia": 1,
    "detection_paranoia": 2,
    "inbound_threshold": 5
  }
}
```

两个示例是独立操作。若想同时生效，应将两组字段放入同一个 patch，并核对最终预览。对已处于拦截模式的服务，示例 B 会使其改为仅检测，发布前务必检查影响。

**可选的 patch 参数**

- mode 支持 detect 和 block。未显式开启防护且全局关闭时，仅修改规则不会开启 WAF。
- paranoia 为 1–4，detection_paranoia 为 0 或不低于拦截等级的 1–4，inbound_threshold 为 1–20。
- disable_files 和 enable_files 为规则文件名数组。只允许可配置的文件。
- detect_only 和 restore_scoring 为规则 ID 数组。仅支持当前 CRS 版本已校验的 930130、931100、932235、932260。

模式和例外直接保存在目标服务。首次调整等级、阈值、文件或仅检测规则时，将当前有效规则组复制成独立快照并绑定该服务。之后共享模板的改动不会同步到快照。每份快照占用一个规则组名额，实例总上限为 8。规则组已满、专属组被其他服务引用或已成为全局默认时，拒绝修改对应规则组。发布专属组时会更新规则组历史快照，服务绑定和例外需单独恢复。

### 9. apply_service_waf

只接受服务 ID 和预览 ID，不能在发布时替换补丁。以下为占位示例。

```json
{"service_id":9,"preview_id":"替换为上一步实际返回的值"}
```

预览结果中的 `approval_required` 表示是否需要审批。提交后若返回 `pending_approval`，配置尚未生效。管理员在「系统设置 → MCP 管理」核对差异并批准或拒绝。每个客户端只能保留一项预览，审批期限从预览生成时算起共 5 分钟，重启后失效。自动发布成功时直接返回配置差异。连接中断时先回读策略和历史再决定是否重试。

## 诊断、模拟与恢复

### 10 至 12 · 日志诊断

以下工具需要日志权限，可附加 `service_id`。

| 工具 | 参数示例 | 用途 |
| --- | --- | --- |
| get_waf_event | `{"event_id":123}` | 使用 query_waf_logs 返回的事件 id 查看脱敏详情 |
| get_request_trace | `{"request_id":"req-123"}` | 按请求标识关联访问记录和 WAF 事件，缺少记录时不能推断请求已放行 |
| get_waf_review_groups | `{"service_id":9}` | 汇总最近 24 小时的待复核线索，最多 30 组 |

### 13. simulate_waf_change

需要日志权限，目标服务须在读取范围内。参数与 preview_service_waf 相同。模拟不会生成发布凭据或改变策略。

```json
{"service_id":9,"patch":{"inbound_threshold":8}}
```

最多检查最近 24 小时的 1000 条事件。查看 `sample`、`more`、`comparable` 和 `unknown`，再比较 `before_threshold_hits` 与 `after_threshold_hits`。仅估算可比样本的入站评分变化，无法重放原始请求。策略或规则库版本不符、证据不全、重新启用规则后缺少评分等情况计入未知。不能将阈值命中数等同于实际拦截数。

### 14 至 16 · 单服务变更历史

查看历史只需读取权限，回滚需要该服务的 WAF 写权限。管理员也可在「MCP 管理 → 变更历史」查看历史和恢复配置。

1. 调用 `list_waf_changes`，传 `{}` 查看最近 20 条 MCP 发布记录，包括回滚。
2. 调用 `get_waf_change`，传 `{"change_id":42}` 核对发布者及前后差异。
3. 调用 `rollback_service_waf`，传同一个变更 ID，仅生成恢复预览。核对后使用 `apply_service_waf` 提交，沿用同一审批方式。

当前配置必须与所选记录的发布结果一致。若有后续修改、原规则组变化或专属组已被其他服务引用，恢复可能被拒绝。此时先核对最新状态，避免覆盖其他人的配置。

### 手动恢复单项设置

| 已发布的改动 | 恢复办法 |
| --- | --- |
| 添加字段例外 | 用 `remove_exceptions` 提交原条目，包括 exact、方法、路径、变量和字段 |
| 禁用某个文件 | 用 `enable_files` 传入同一个文件名 |
| 某条规则改为仅检测 | 用 `restore_scoring` 传入对应规则 ID |
| 等级或阈值调整 | 对照保存的 before 值重新预览并发布 |
| 恢复全局继承、关闭 WAF 或解绑专属组 | 在管理面板操作。回滚可恢复变更前的继承关系 |

撤销客户端令牌只会取消后续访问，已发布的防护配置会保留。MCP 不提供通用一键回滚、上传自定义规则源码、修改全局模板、编辑 IP 白名单、删除服务或执行 Shell 的能力。

## 可直接交给 AI 的任务

**只读巡检**

> 核对 Fonu 实例版本和当前时间，列出未来 30 天到期的证书。汇总最近 24 小时 WAF 实际拦截和预计拦截数量。把近期访问样本中的 5xx 单独列出，标明样本大小和无法确认的事项。不要修改配置。

**单服务策略评审**

> 先用 get_service_waf 确认授权服务和实际防护模式，再查看其规则 931100 的元数据及近期命中情况。说明还需要哪些证据才能判断误报。只在证据充分时生成最小范围的预览，展示修改前后差异和恢复步骤，等我确认后再发布。

## 客户端管理与调用审计

在「系统设置 → MCP 管理」选择「客户端管理 → 连接配置」。可复制 HTTP JSON 或 Codex TOML 模板。使用 Serve 时先将地址替换为实际 HTTPS 入口。JSON 模板需替换 YOUR_TOKEN，Codex 使用环境变量 FONU_MCP_TOKEN。模板不包含令牌明文。

「测试连接」通过当前实例在本机校验令牌并调用 tools/list。此操作不会连接自填地址。远程网络、Serve 及标签授权仍需从助手节点验证。

「调用审计」可按客户端、工具、服务、时间、结果和读写类型查询。仅统计已认证并进入工具处理流程的 tools/call。预览与模拟归入只读，提交发布归入写入。待审批表示提交当时的状态，最终发布请查看变更历史。工具未指定服务且无法从授权范围确定时显示未指定服务。

全实例保留最近 50,000 次调用。客户端统计基于留存记录，轮换后延续同一客户端 ID。今日按 Fonu 配置时区计算。来源 IP 按后台可信代理策略识别，无法确认时显示未知。不会保存令牌、工具参数或响应正文。

## 管理与排查

每个实例最多保留 100 把令牌，已过期条目也占名额。每把令牌有独立名称、读取范围、日志开关、审批方式、可写服务、过期时间、限流和预览。名称需唯一。到期时间按浏览器本地时间输入，服务端按 Unix 秒校验。到期后请求会被拒绝，可轮换或吊销该条目。修改权限和有效期需要轮换该客户端的令牌。吊销立即阻止后续访问，不影响其他令牌。吊销最后一把后入口返回 404。

升级后原单令牌显示为「原有客户端」，保留原权限且不自动过期。若之前多个助手共用一把，先逐个新建并验证，再吊销旧令牌。恢复旧数据库备份可能恢复旧授权，请核对并轮换。审计日志中的 client_id 对应客户端条目 ID，轮换时保持不变。

令牌变更、查询及 WAF 发布等操作会写入应用日志。完整差异请查看 MCP 变更历史。每把令牌每秒 2 次、突发 12 次，单次请求体上限为 64 KiB。

| 现象 | 优先检查 |
| --- | --- |
| 404 | MCP 是否启用、部署版本是否包含该功能、管理端路径是否正确 |
| 401 | 令牌是否已轮换，反代是否转发 Authorization，客户端进程能否读到环境变量 |
| 403 | 后台访问控制、Origin 请求头和跨站限制 |
| 405 | 地址栏直接打开会发送 GET。使用支持 POST 的 MCP 客户端 |
| 429 | 减少并发并退避重试 |
| 缺少预期工具 | 核对日志和单服务写权限，使用新令牌重新连接，刷新工具列表 |
| 未授权该服务 | 对照 get_service_waf 返回的服务 ID。不能用域名、规则组 ID 或 WAF 事件 ID 代替 |
| 预览失效 | 检查超时、重复应用、同一令牌的新预览、服务重启、令牌轮换和配置变更 |
| 无法建立独立规则组 | 检查 8 组上限、同名 ID 冲突、其他服务引用和全局默认绑定 |
| 规则例外校验失败 | 核实路径、方法、重复项、规则声明变量、文件启用状态和例外数量 |

## 实现与测试

- [认证、请求限制和查询工具](../internal/api/mcp.go)
- [令牌管理和兼容读取](../internal/api/mcp_tokens.go) · [回环反代集成测试](../internal/api/mcp_serve_test.go)
- [单服务授权与预览流程](../internal/api/mcp_waf.go)
- [独立规则组与事务发布](../internal/service/service_waf_policy.go)
- [面板权限设置](../web/src/components/McpSettings.vue)
- [MCP 权限测试](../internal/api/mcp_test.go) · [服务隔离测试](../internal/service/service_waf_policy_test.go)
