<template>
  <PageHeader :title="'系统设置'" :description="'管理应用配置与运行环境'">
  </PageHeader>
  <LoadError v-if="pageError" :message="pageError" @retry="load" />
  <n-spin v-else :show="loading">
    <div class="settings-workspace">
      <nav class="settings-navigation" :style="{ '--settings-columns': categories.length }" :aria-label="'设置分类'">
        <button v-for="item in categories" :key="item.key" type="button" class="settings-nav-item" :class="{'is-active':settingsTab===item.key}" :aria-current="settingsTab===item.key?'page':undefined" :disabled="saving || restoring || geoProviderBusy" :data-testid="'settings-tab-'+item.key" @click="switchTab(item.key)">
          <n-icon :component="item.icon" /><span class="settings-nav-label">{{ item.label }}</span><span v-if="dirtyGroups[item.key]" class="dirty-dot" title="未保存修改" />
        </button>
      </nav>
      <div class="settings-category-head"><div><h2>{{ categoryTitle }}</h2><p>{{ categoryDescription }}</p></div><StatusBadge v-if="currentCanSave" :kind="currentDirty?'warning':'success'" :text="currentDirty?'未保存修改':'配置已保存'"/></div>
      <fieldset class="settings-content" :disabled="saving || restoring">
        <div v-if="settingsTab==='general'" class="settings-grid settings-grid--single"><FonuCard title="外观" subtitle="界面主题与时区">
        <div class="settings-block">
          <div class="settings-block__label">主题模式</div>
          <div class="theme-cards">
            <button
              v-for="item in themeOptions"
              :key="item.value"
              type="button"
              class="theme-card"
              :class="{ 'theme-card--active': form.theme === item.value }"
              @click="selectTheme(item.value)"
            >
              <n-icon :component="item.icon" class="theme-card__icon" />
              <span class="theme-card__text">{{ item.label }}</span>
              <n-icon
                v-if="form.theme === item.value"
                :component="CheckmarkCircle"
                class="theme-card__check"
              />
            </button>
          </div>
          <p class="field-hint">切换后立即预览，保存后写入配置</p>
        </div>

        <div class="settings-block settings-block--spaced">
          <div class="settings-block__label">主题颜色</div>
          <div class="accent-options">
            <button v-for="preset in themePresets" :key="preset.value" type="button"
              class="accent-option" :aria-pressed="themeAccent === preset.value"
              @click="setThemeAccent(preset.value)">
              <span class="accent-swatch" :style="{ background: isDark ? preset.dark : preset.light }">
                <span v-if="themeAccent === preset.value" :style="{ color: isDark ? '#171c1a' : '#fff' }">✓</span>
              </span>
              <span>{{ preset.label }}</span>
            </button>
          </div>
          <p class="field-hint">立即应用并保存在当前浏览器，不影响其他设备。</p>
        </div>
        <div class="settings-block settings-block--spaced">
          <div class="settings-block__label">时区</div>
          <n-select v-model:value="form.timezone" :options="timezoneOptions" />
          <p class="field-hint">影响日志、证书到期时间等显示</p>
        </div>
      </FonuCard><FonuCard title="自动任务" subtitle="公网 IP 检查与本地备份">
        <div class="settings-fields">
          <div class="settings-field">
            <div class="settings-field__row">
              <span class="settings-field__label">DDNS 检查周期（分钟） <FieldHelp title="DDNS 检查周期（分钟）" description="控制定时检查间隔，并非每次都会修改 DNS 记录。较短周期可更快发现公网 IP 变化，但会增加查询和服务商请求。"/></span>
              <n-input-number v-model:value="ddnsInterval" :min="1" :max="1440" class="settings-field__input" />
            </div>
            <p class="field-hint">每隔 N 分钟检查公网 IP 是否变化并更新 DNS</p>
          </div>
          <div class="settings-field"><div class="settings-field__row"><span class="settings-field__label">自动本地备份 <FieldHelp title="自动本地备份" description="开启并保存后，每 24 小时自动备份一次。关闭后不删除已有备份。建议另行保留离线备份。"/></span><n-switch v-model:value="localBackupEnabled"/></div><p class="field-hint">每 24 小时自动备份到本机。</p></div>
          <div v-if="localBackupEnabled" class="settings-field"><div class="settings-field__row"><span class="settings-field__label">自动备份保留数量 <FieldHelp title="自动备份保留数量" description="仅清理超出保留数量的自动备份，不删除手动备份。建议另外保留离线备份。"/></span><n-input-number v-model:value="localBackupKeep" :min="1" :max="30" class="settings-field__input"/></div></div>

        </div>
      </FonuCard></div>
        <div v-else-if="settingsTab==='account'" class="account-workspace" data-testid="account-workspace">
          <div class="account-stack">
          <FonuCard title="管理员账户">
            <div class="account-fields">
              <div class="settings-field"><div class="settings-field__label">登录用户名</div><n-input v-model:value="accountForm.new_username" :disabled="saving||!adminUsername" :placeholder="adminUsername||'正在读取用户名'" :input-props="{autocomplete:'username','aria-label':'登录用户名'}"/></div>
              <div class="settings-field"><div class="settings-field__label">当前密码</div><n-input v-model:value="accountForm.current_password" :disabled="saving||!adminUsername" type="password" show-password-on="click" placeholder="验证当前密码" :input-props="{autocomplete:'current-password','aria-label':'当前密码'}"/></div>
              <div class="settings-field"><div class="settings-field__label">新密码</div><n-input v-model:value="accountForm.new_password" :disabled="saving||!adminUsername" type="password" show-password-on="click" placeholder="留空则保持原密码" :input-props="{autocomplete:'new-password','aria-label':'新密码'}"/></div>
              <div class="settings-field"><div class="settings-field__label">确认新密码</div><n-input v-model:value="accountForm.confirm_password" :disabled="saving||!adminUsername||!accountForm.new_password" type="password" show-password-on="click" placeholder="再次输入新密码" :status="passwordMismatch?'error':undefined" :input-props="{autocomplete:'new-password','aria-label':'确认新密码'}"/></div>
            </div>
            <p v-if="passwordMismatch" class="account-error" role="alert">两次输入的新密码不一致</p>
            <p class="field-hint">用户名和新密码留空则保持原值；修改密码后需重新登录。</p>
            <div class="admin-access-actions"><n-button :disabled="!accountDirty||saving||adminAccessSaving" @click="resetAccountForm">取消修改</n-button><n-button type="primary" :loading="saving" :disabled="!accountReady||saving||adminAccessSaving||loading||restoring" @click="saveAccount">保存账户</n-button></div>
          </FonuCard>

          </div>
          <FonuCard title="后台访问控制" subtitle="仅限制管理后台及管理 API，不影响对外反代服务">
            <n-spin :show="adminAccessLoading">
              <n-alert v-if="adminAccessError" type="error" :bordered="false">{{adminAccessError}} <n-button text @click="loadAdminAccess">重试读取</n-button></n-alert>
              <template v-else-if="adminAccessLoaded">
                <div class="form-switch-row">
                  <div><div class="form-switch-row__label">禁止外网访问后台</div><div class="form-switch-row__hint">允许本机、IPv4 私有网段、IPv6 ULA 及额外指定地址。</div></div>
                  <n-switch v-model:value="adminAccessLANOnly" :disabled="adminAccessSaving" aria-label="禁止外网访问后台" data-testid="admin-access-lan-only"/>
                </div>
                <div v-if="adminAccessLANOnly" class="settings-fields">
                  <div class="settings-field"><div class="settings-field__label">额外允许的 IP / CIDR</div><n-input v-model:value="adminAccessAllowed" type="textarea" :rows="3" placeholder="每行一个地址，例如 100.64.0.0/10" :disabled="adminAccessSaving"/><p class="field-hint">用于 VPN、Tailscale 或指定公网管理地址。仅填写你信任的管理来源。</p></div>
                  <div class="settings-field"><div class="settings-field__label">可信反向代理 IP（可选）</div><n-input v-model:value="adminAccessProxies" type="textarea" :rows="2" placeholder="每行一个代理 IP，例如 192.168.1.2" :disabled="adminAccessSaving"/><p class="field-hint">仅填写实际连接后台的代理 IP，不支持 CIDR。代理必须正确覆盖或追加 X-Forwarded-For，并限制绕过代理的访问。直接访问无需填写。</p></div>
                </div>
                <n-alert v-if="adminAccessLANOnly" type="warning" :bordered="false">通过反代、容器端口映射或 NAT 访问时，必须确认真实来源可辨识。转发设备若隐藏来源地址，Fonu 无法区分公网与内网，请同时使用防火墙限制管理端口。</n-alert>
                <p class="field-hint">当前连接地址：{{adminAccessPeer||'未知'}}；识别的客户端：{{adminAccessClient||'未知'}}。{{adminAccessSourceWarning}}</p>
                <p class="field-hint">保存前将检查当前连接是否仍被允许。误锁时可在本机停止服务，用相同数据目录运行 fonu --reset-admin-access 恢复，再重新启动。</p>
                <div class="admin-access-actions"><n-button :disabled="!adminAccessDirty||adminAccessSaving" @click="resetAdminAccessDraft">取消修改</n-button><n-button type="primary" :loading="adminAccessSaving" :disabled="!adminAccessDirty||saving||restoring" @click="saveAdminAccess">保存访问控制</n-button></div>
              </template>
            </n-spin>
          </FonuCard>
        </div>
        <McpSettings v-else-if="settingsTab==='mcp'" />
        <div v-else-if="settingsTab==='notify'" class="settings-grid settings-grid--single notify-workspace">
          <nav class="notify-subnav" aria-label="通知管理分类"><button v-for="item in notifySections" :key="item.key" type="button" :data-testid="'notify-section-'+item.key" :aria-current="notifySection===item.key?'page':undefined" :class="{'is-active':notifySection===item.key}" :disabled="notifyTesting||saving" @click="switchNotifySection(item.key)"><span class="notify-subnav-label">{{item.label}}</span><span v-if="item.key==='push'&&dirtyGroups.notify" class="notify-subnav-dirty" role="img" aria-label="未保存修改" title="未保存修改"/></button></nav>
          <NotificationInbox v-if="notifySection==='inbox'"/>
          <NotifyHistory v-else-if="notifySection==='history'"/>
          <template v-else>
          <FonuCard title="第三方推送" subtitle="关闭推送不影响站内消息；配置保存后生效。">
        <template #header><div class="notify-push-toggle"><span>启用第三方推送</span><n-switch v-model:value="notifyEnabled" aria-label="启用第三方推送" data-testid="notify-enabled"/></div></template>
        <div class="security-form notify-form"><div class="notify-channel">
          <div class="settings-field">
            <div class="settings-field__label">推送渠道</div><p class="field-hint">一次只能启用一种，关闭推送时也可编辑配置。</p>
            <div class="notify-channel-grid">
              <button v-for="item in channelOptions" :key="item.key" type="button" class="notify-channel-choice" :class="{'is-active':selectedChannel===item.key}" :aria-pressed="selectedChannel===item.key" :data-testid="'notify-channel-'+item.key" @click="selectChannel(item.key)">
                <NotifyChannelIcon :channel="item.key"/><span>{{item.label}}</span><n-icon v-if="selectedChannel===item.key" :component="CheckmarkCircle" class="notify-channel-check" aria-hidden="true"/>
              </button>
            </div>
          </div>
          </div><div class="notify-config-panel">
          <h3 class="notify-config-title"><NotifyChannelIcon :channel="selectedChannel" :size="22"/>{{channelOptions.find(item=>item.key===selectedChannel)?.label}} 配置</h3><p v-if="!notifyEnabled" class="field-hint">当前未启用第三方推送，开启后可测试发送。</p>
          <div v-if="selectedNotifyType === 'email'" class="settings-fields settings-fields--compact">
            <div class="settings-field notify-smtp-endpoint">
              <div class="notify-smtp-endpoint__col">
                <div class="settings-field__label">SMTP 主机</div>
                <n-input v-model:value="notifyEmail.host" placeholder="smtp.example.com" />
              </div>
              <div class="notify-smtp-endpoint__col notify-smtp-endpoint__col--port">
                <div class="settings-field__label">端口</div>
                <n-input-number v-model:value="notifyEmail.port" :min="1" :max="65535" />
              </div>
            </div>
            <div class="settings-field">
              <div class="settings-field__label">用户名</div>
              <n-input v-model:value="notifyEmail.username" placeholder="user@example.com" />
            </div>
            <ConfiguredSecretField
              v-model="notifySMTPPassword"
              label="密码"
              :configured="notifyEmail.has_password"
              placeholder="SMTP 密码"
            />
            <div class="settings-field">
              <div class="settings-field__label">发件人</div>
              <n-input v-model:value="notifyEmail.from" placeholder="fonu@example.com" />
            </div>
            <div class="settings-field">
              <div class="settings-field__label">收件人（每行一个）</div>
              <n-input v-model:value="notifyEmailToText" type="textarea" :rows="2" placeholder="admin@example.com" />
            </div>
            <div class="form-switch-row">
              <div class="form-switch-row__text">
                <div class="form-switch-row__label">启用 TLS</div>
              </div>
              <n-switch v-model:value="notifyEmail.tls" />
            </div>
          </div>

          <div v-else-if="selectedNotifyType === 'webhook'" class="settings-fields settings-fields--compact">
            <template v-if="notifyWebhook.provider === 'bark'">
              <div class="settings-field">
                <div class="settings-field__label">Bark 服务地址</div>
                <n-input v-model:value="notifyWebhook.server" :placeholder="DEFAULT_BARK_SERVER" />
              </div>
              <ConfiguredSecretField
                v-model="notifyWebhookKey"
                label="Device Key"
                :configured="hasSavedWebhookSecret"
                placeholder="Bark Device Key"
              />
            </template>
            <template v-else-if="notifyWebhook.provider === 'ntfy'">
              <div class="settings-field">
                <div class="settings-field__label">ntfy 服务地址</div>
                <n-input v-model:value="notifyWebhook.server" :placeholder="DEFAULT_NTFY_SERVER" />
              </div>
              <div class="settings-field">
                <div class="settings-field__label">Topic</div>
                <n-input v-model:value="notifyWebhook.topic" placeholder="fonu-alerts" />
              </div>
              <ConfiguredSecretField
                v-model="notifyWebhookKey"
                label="访问令牌（可选）"
                :configured="hasSavedWebhookSecret"
                placeholder="Bearer Token"
              />
            </template>
            <template v-else-if="['wecom','dingtalk','feishu','wecom_app','feishu_app'].includes(notifyWebhook.provider)">
              <div v-if="selectedChannel==='wecom'||selectedChannel==='feishu'" class="settings-field">
                <div class="settings-field__label">接入模式</div>
                <n-radio-group :value="isAppMode?'app':'webhook'" @update:value="changeNotifyMode"><n-radio value="webhook">群机器人 Webhook</n-radio><n-radio value="app">自建应用</n-radio></n-radio-group>
              </div>
              <template v-if="isAppMode">
                <div class="settings-field"><div class="settings-field__label">{{selectedChannel==='wecom'?'企业 ID（CorpID）':'App ID'}}</div><n-input v-model:value="notifyWebhook.app_id" placeholder="应用标识" /></div>
                <div v-if="selectedChannel==='wecom'" class="settings-field"><div class="settings-field__label">应用 AgentId</div><n-input v-model:value="notifyWebhook.agent_id" placeholder="1000002"/></div>
                <ConfiguredSecretField v-model="notifyWebhookKey" label="应用 Secret" :configured="hasSavedWebhookSecret" placeholder="请输入应用密钥" />
                <div v-if="selectedChannel==='feishu'" class="settings-field"><div class="settings-field__label">接收对象</div><n-radio-group v-model:value="notifyWebhook.recipient_type"><n-radio value="open_id">指定用户</n-radio><n-radio value="chat_id">指定群聊</n-radio></n-radio-group></div>
                <div class="settings-field"><div class="settings-field__label">{{selectedChannel==='wecom'?'接收成员 UserID（多个用 | 分隔）':notifyWebhook.recipient_type==='chat_id'?'群聊 Chat ID':'用户 Open ID'}}</div><n-input v-model:value="notifyWebhook.recipient" :placeholder="selectedChannel==='wecom'?'zhangsan|lisi':notifyWebhook.recipient_type==='chat_id'?'oc_xxxxx':'ou_xxxxx'"/></div>
                <div v-if="selectedChannel==='wecom'" class="settings-field"><div class="settings-field__label">API 转发代理（可选）</div><n-input v-model:value="notifyWebhook.api_base" placeholder="https://qyapi.weixin.qq.com"/><p class="field-hint">仅填写你信任的 HTTPS 企业微信 API 转发服务，它将接触应用密钥。</p></div>
                <p class="field-hint">应用须已启用消息发送权限，接收对象须在应用可见范围内。仅主动通知，不接收回调或远程命令。</p>
              </template>
              <template v-else>
                <ConfiguredSecretField v-model="notifyWebhookKey" label="机器人 Webhook 地址" :configured="hasSavedWebhookSecret" placeholder="粘贴完整 HTTPS Webhook 地址" />
                <template v-if="selectedChannel!=='wecom'"><div class="form-switch-row"><div class="form-switch-row__text">启用签名校验</div><n-switch v-model:value="notifyWebhook.signed"/></div><ConfiguredSecretField v-if="notifyWebhook.signed" v-model="notifySignature" label="签名密钥" :configured="hasSavedSignature" placeholder="机器人安全设置中的签名密钥" /></template>
                <p class="field-hint">群机器人仅向指定群发送消息。使用关键词校验时可设置 Fonu。</p>
              </template>
            </template>
            <template v-else-if="notifyWebhook.provider === 'gotify'">
              <div class="settings-field">
                <div class="settings-field__label">Gotify 服务地址</div>
                <n-input v-model:value="notifyWebhook.server" placeholder="https://gotify.example.com" />
              </div>
              <ConfiguredSecretField
                v-model="notifyWebhookKey"
                label="App Token"
                :configured="hasSavedWebhookSecret"
                placeholder="Gotify App Token"
              />
            </template>
            <template v-else>
              <div class="settings-field">
                <div class="settings-field__label">Webhook URL</div>
                <n-input v-model:value="notifyWebhook.url" placeholder="https://example.com/hook" />
                <p class="field-hint">将以 JSON 发送：event、category、icon、title、message、formatted、time</p>
              </div>
            </template>
          </div>

          <div v-else-if="selectedNotifyType === 'telegram'" class="settings-fields settings-fields--compact">
            <ConfiguredSecretField
              v-model="notifyTelegramToken"
              label="Bot Token"
              :configured="notifyTelegram.has_bot_token"
              placeholder="123456:ABC-DEF"
            />
            <div class="settings-field">
              <div class="settings-field__label">Chat ID</div>
              <n-input v-model:value="notifyTelegram.chat_id" placeholder="-1001234567890" />
            </div>
            <div class="settings-field">
              <div class="settings-field__label">代理地址（可选）</div>
              <n-input v-model:value="notifyTelegram.proxy_url" placeholder="http://127.0.0.1:7890" />
              <p class="field-hint">无法直连时填写，如 127.0.0.1:7890 或 http://127.0.0.1:7890（支持 socks5）</p>
            </div>
          </div>

          <div class="notify-test-row"><n-button :loading="notifyTesting" :disabled="!notifyEnabled||saving" @click="testNotify">测试通知</n-button><p class="field-hint">使用当前表单测试，无需保存。正式事件使用已保存的配置。</p></div>
          </div></div></FonuCard>
          <FonuCard title="通知事件" subtitle="启用的事件进入站内消息中心；第三方推送开启时也会发送到所选渠道。">
          <template #header><span class="notify-event-summary">已启用 {{enabledNotifyCount}} / {{totalNotifyCount}} 项</span></template>
          <div class="notify-events notify-event-grid">
            <div v-for="group in NOTIFY_EVENT_GROUPS" :key="group.title" class="notify-event-group">
              <div class="notify-event-group__title"><span>{{ group.title }}</span><span>{{group.events.filter(event=>notifyEventFlags[event.key]).length}} / {{group.events.length}}</span></div>
              <div class="form-switch-list">
                <template v-for="event in group.events" :key="event.key">
                  <div class="form-switch-row">
                    <div class="form-switch-row__text">
                      <div class="form-switch-row__label">{{ event.label }} <FieldHelp v-if="event.detail" :title="event.label" :description="event.detail"/></div>
                      <div v-if="event.hint" class="form-switch-row__hint">{{ event.hint }}</div>
                    </div>
                    <n-switch v-model:value="notifyEventFlags[event.key]" :aria-label="event.label" :data-testid="`notify-event-${event.key}`" />
                  </div>
                  <div
                    v-if="event.hasThreshold && notifyEventFlags[event.key]"
                    class="settings-fields settings-fields--compact notify-threshold-fields"
                  >
                    <template v-if="event.thresholdKey === 'ip_frequent'">
                      <div class="settings-field">
                        <label class="settings-field__label">访问次数阈值</label>
                        <n-input-number v-model:value="notifyIPFrequentThreshold" :min="10" :max="10000" class="settings-field__input" />
                      </div>
                      <div class="settings-field">
                        <label class="settings-field__label">统计窗口（秒）</label>
                        <n-input-number v-model:value="notifyIPFrequentWindowSec" :min="10" :max="3600" class="settings-field__input" />
                      </div>
                    </template>
                    <template v-else-if="event.thresholdKey === 'login_failure'">
                      <div class="settings-field">
                        <label class="settings-field__label">失败次数阈值</label>
                        <n-input-number v-model:value="notifyLoginFailureThreshold" :min="3" :max="100" class="settings-field__input" />
                      </div>
                      <div class="settings-field">
                        <label class="settings-field__label">统计窗口（秒）</label>
                        <n-input-number v-model:value="notifyLoginFailureWindowSec" :min="10" :max="3600" class="settings-field__input" />
                      </div>
                    </template>
                  </div>
                </template>
              </div>
            </div>
          </div>
      </FonuCard></template></div>
        <div v-else-if="settingsTab==='acme'" class="settings-grid settings-grid--single"><FonuCard title="续签策略" subtitle="自动检查与续签">
            <div class="settings-fields">
              <div class="settings-field">
                <div class="settings-field__row">
                  <span class="settings-field__label">证书提前续签（天） <FieldHelp title="证书提前续签（天）" description="证书进入设定的到期时间窗口后才申请续签。正常每小时检查，失败阶段独立退避；不表示每隔此天数重新签发。"/></span>
                  <n-input-number v-model:value="certThreshold" :min="1" :max="90" class="settings-field__input" />
                </div>
                <p class="field-hint">当证书剩余有效期少于此天数时自动续签</p>
              </div>
            </div>
          </FonuCard><FonuCard title="DNS-01 验证" subtitle="传播检查与超时（高级）">
            <div class="settings-fields">
              <div class="settings-field">
                <div class="settings-field__row">
                  <span class="settings-field__label">DNS 传播超时（秒） <FieldHelp title="DNS 传播超时（秒）" description="DNS-01 验证等待 TXT 记录传播的超时。传播较慢时可适当增加，不会直接改变证书有效期。"/></span>
                  <n-input-number v-model:value="acmeDnsPropagationTimeout" :min="30" :max="900" class="settings-field__input" />
                </div>
                <p class="field-hint">等待 TXT 记录在全球 DNS 生效的最长时间，默认 180</p>
              </div>
              <div class="settings-switches settings-switches--col">
                <div class="settings-switch">
                  <span>跳过权威 NS 传播检查</span>
                  <n-switch v-model:value="acmeDnsDisableAuthNS" />
                </div>
                <div class="settings-switch">
                  <span>忽略传播结果（仅等待后提交验证）</span>
                  <n-switch v-model:value="acmeDnsIgnorePropagation" />
                </div>
              </div>
            </div>
          </FonuCard><FonuCard title="ACME 账户" subtitle="申请与续签所需凭据">
            <div class="settings-fields">
              <div class="settings-field">
                <div class="settings-field__label">ACME 邮箱</div>
                <n-input
                  v-model:value="acmeEmail"
                  placeholder="admin@example.com"
                  :status="acmeEmailInputStatus"
                />
                <p class="field-hint">用于 Let's Encrypt / ZeroSSL / Buypass 账户注册；首次可在「申请证书」中填写并保存</p>
              </div>

              <div class="provider-list">
  <div class="provider-row"><span><strong>Let's Encrypt</strong><small>无需 EAB 凭据</small></span><StatusBadge kind="success" text="可使用" /></div>
  <div v-for="item in acmeProviders" :key="item.key" class="provider-row">
    <span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
    <StatusBadge :kind="item.draft?'warning':item.ready?'success':'disabled'" :text="item.draft?'待保存':item.ready?'已配置':'未配置'" />
    <n-button size="small" :disabled="saving" @click="activeProvider=item.key">{{ item.ready?'编辑':'配置' }}</n-button>
  </div>
</div>
<p class="field-hint">提示：同一 Fonu 实例内多组域名证书可共用同一组 EAB 凭据；多个 Fonu 实例之间不可共用同一组 EAB 凭据</p>
            </div>
          </FonuCard></div>
        <div v-else-if="settingsTab==='logs'" class="settings-grid settings-grid--single"><FonuCard title="日志保留" subtitle="访问日志及系统日志保留策略"><div class="settings-fields">          <div class="settings-field">
            <div class="settings-field__row">
              <span class="settings-field__label">日志保留天数 <FieldHelp title="日志保留天数" description="按记录时间清理系统、访问及 FRP 日志；系统日志最多保留 10 份归档。运行中的 FRP 活动文件由 frpc 管理，过期记录不会参与历史查询，停止后清理文件。WAF 与访问统计保留期独立。延长保留期会增加磁盘占用。"/></span>
              <n-input-number v-model:value="logRetention" :min="1" :max="365" class="settings-field__input" />
            </div>
            <p class="field-hint">保存后触发清理，运行期间定期执行。过期记录不会计入留存日志数量。</p>
          </div></div></FonuCard><FonuCard title="访问统计" subtitle="SQLite 入库与仪表盘口径">
        <div class="settings-fields">
          <div class="settings-field">
            <div class="settings-field__row">
              <span class="settings-field__label">统计保留天数 <FieldHelp title="统计保留天数" description="超过保留期的访问统计自动清理，默认 30 天；首页可选范围随之变化。与日志保留期独立，延长保留期不能恢复已删除数据。"/></span>
              <n-input-number v-model:value="analyticsRetention" :min="1" :max="365" class="settings-field__input" />
            </div>
            <p class="field-hint">控制首页历史统计范围。</p>
          </div>
          <div class="form-switch-row">
            <div class="form-switch-row__text">
              <div class="form-switch-row__label">UV 排除内网 IP</div>
              <div class="form-switch-row__hint">独立 IP 统计不包含内网/本机地址</div>
            </div>
            <n-switch v-model:value="analyticsExcludePrivate" />
          </div>
          <p class="field-hint">旧版访问日志完成升级迁移后按日志保留期清理；新访问事件直接批量写入 SQLite。访问统计使用独立保留期。</p>
        </div>
      </FonuCard>
      <div class="geo-workspace" data-testid="geo-workspace">
        <FonuCard title="地域防护数据" subtitle="日志与地图自动使用本地 XDB 查询归属地" class="geo-source-card" data-testid="geo-provider">
          <template #header><StatusBadge v-if="providerDirty" kind="warning" text="未应用修改"/></template>
          <div class="geo-source-form">
            <div class="geo-section-row geo-config-row">
              <span class="settings-field__label">数据模式 <FieldHelp title="地域防护数据" description="XDB 使用本地数据库；CIDR 使用本地 XDB 生成的网段或导入的地域网段。两者均在本地编译匹配，失败保留原规则。日志与地图固定使用本地 XDB。"/></span>
              <n-radio-group :value="providerMode" @update:value="changeProviderMode" class="geo-source-options" :disabled="geoProviderBusy||!providerStatus">
                <n-radio value="builtin">XDB 数据库模式（默认）</n-radio>
                <n-radio value="custom">CIDR 网段模式</n-radio>
              </n-radio-group>
            </div>
            <div class="geo-section-row geo-config-row"><span class="settings-field__label">数据来源</span>
              <n-radio-group :value="providerSource" @update:value="changeProviderSource" class="geo-source-options" :disabled="geoProviderBusy||!providerStatus">
                <n-radio value="local">本地（默认）</n-radio><n-radio value="file">文件导入</n-radio>
              </n-radio-group>
            </div>
            <p v-if="providerSource==='local'" class="field-hint">{{providerMode==='builtin'?'内置 ip2region 官方数据库，自动更新。':'使用本地 XDB 生成地域 CIDR，数据库更新时重新编译。'}}</p>
            <template v-if="providerMode==='builtin'&&providerSource==='local'&&providerStatus?.mode==='builtin'&&hasCustomXDB">
              <div class="geo-section-row geo-config-row"><span class="settings-field__label">恢复官方库</span><n-radio-group v-model:value="xdbFamily" class="geo-source-options" :disabled="geoProviderBusy"><n-radio value="ipv4" :disabled="xdbState?.ipv4?.source!=='custom'">IPv4</n-radio><n-radio value="ipv6" :disabled="xdbState?.ipv6?.source!=='custom'">IPv6</n-radio></n-radio-group></div>
              <p class="field-hint">按地址族恢复；另一个地址族不受影响。依赖区县的现有策略不兼容时将拒绝切换。</p>
            </template>
            <template v-if="providerSource==='file'">
              <div v-if="providerMode==='custom'" class="geo-section-row geo-config-row"><span class="settings-field__label">地址族</span><div class="geo-family-options"><n-checkbox v-model:checked="providerIPv4" :disabled="geoProviderBusy">IPv4</n-checkbox><n-checkbox v-model:checked="providerIPv6" :disabled="geoProviderBusy">IPv6</n-checkbox></div></div>
              <template v-else>
                <div class="geo-section-row geo-config-row"><span class="settings-field__label">地址族</span><n-radio-group v-model:value="xdbFamily" class="geo-source-options" :disabled="geoProviderBusy"><n-radio value="ipv4">IPv4</n-radio><n-radio value="ipv6">IPv6</n-radio></n-radio-group></div>
                <div class="geo-section-row geo-config-row"><span class="settings-field__label">数据库格式</span><n-select class="geo-config-control" v-model:value="xdbFormat" :disabled="geoProviderBusy" :options="[{label:'开源格式',value:'open'},{label:'标准格式（含区县）',value:'standard'},{label:'完整格式（含区县）',value:'full'},{label:'紧凑格式',value:'compact'}]"/></div>
                <div class="geo-section-row geo-config-row"><span class="settings-field__label">校验 IP <FieldHelp title="数据库格式校验" description="输入一个已知归属地的中国大陆公网 IP，须与所选地址族一致；含区县格式须返回有效区县。只用于本地文件校验。"/></span><n-input class="geo-config-control" v-model:value="xdbSample" :disabled="geoProviderBusy" :placeholder="xdbFamily==='ipv4'?'已知归属的 IPv4 地址':'已知归属的 IPv6 地址'"/></div>
                <p v-if="providerStatus?.mode!=='builtin'" class="field-hint">请先选择 XDB / 本地并保存，再导入 XDB 文件，避免同时改变两种数据源。</p>
              </template>
              <div class="geo-section-row geo-config-row"><span class="settings-field__label">数据文件</span><label class="geo-file-control"><input :key="providerFileKey" type="file" :accept="providerMode==='builtin'?'.xdb':'.json,.cidr,.txt'" :disabled="geoProviderBusy" @change="selectProviderFile"/></label></div>
              <p class="field-hint">{{providerMode==='builtin'?'每次导入一个地址族，文件上限 512 MiB。导入库不会被官方自动更新覆盖。':'JSON 可包含省市区县与运营商；纯文本每行一个确认属于中国大陆的 CIDR，仅支持国家级策略。文件上限 128 MiB。'}}</p>
            </template>
            <p v-if="legacyCIDR" class="field-hint">原在线数据源已停用，当前保留上次有效快照，不再联网更新。可切换本地或导入文件。</p>
            <div class="geo-source-footer">
              <div class="geo-active-source">
                <strong v-if="providerStatus">当前生效：{{activeProviderLabel}}</strong>
                <span v-else>{{geoDBError||'正在读取当前生效的数据源…'}}</span>
                <small v-if="providerStatus?.version">版本 {{providerStatus.version}}</small>
                <small v-if="providerStatus?.error" class="geo-error">{{providerStatus.error}}</small>
              </div>
              <div class="geo-actions">
                <n-button size="small" :loading="providerTesting" :disabled="geoProviderBusy||!providerValid||!providerStatus" v-if="providerMode==='custom'||providerSource==='local'&&!hasCustomXDB" @click="testProvider">预览规则</n-button>
                <n-button v-if="providerDirty" size="small" :disabled="geoProviderBusy" @click="discardProvider">取消</n-button>
                <n-button size="small" type="primary" :loading="providerSaving" :disabled="geoProviderBusy||!providerDirty||!providerValid" @click="saveProvider">保存并应用数据源</n-button>
              </div>
            </div>
            <p v-if="providerTest" class="geo-result" aria-live="polite">{{providerTest}}</p>
          </div>
        </FonuCard>
        <FonuCard title="数据库状态" class="geo-status-card" data-testid="geo-database-status">
          <template #header>
            <n-button size="small" :disabled="githubProxySaving||refreshingGeoDB" @click="openGitHubProxy">GitHub 代理</n-button>
            <n-button size="small" :loading="refreshingGeoDB" :disabled="geoProviderBusy||!providerStatus||geoDB?.updating||providerStatus.mode==='custom'&&providerStatus.kind!=='generated'" @click="refreshGeoDB">立即更新当前数据</n-button>
          </template>
          <div v-if="geoDB" class="geo-db-families">
            <div v-for="family in (['ipv4','ipv6'] as const)" :key="family" class="geo-db-family">
              <div class="geo-family-heading"><strong>{{family==='ipv4'?'IPv4':'IPv6'}}</strong><StatusBadge :kind="geoDB[family]?.ready?'success':'warning'" :text="geoDB[family]?.ready?'已就绪':'未就绪'"/></div>
              <p class="geo-family-source">{{geoDB[family]?.source==='remote'?(legacyCIDR?'已保存 CIDR 快照':'导入 CIDR'):geoDB[family]?.source==='custom'?'本地 XDB':'内置 ip2region'}}{{geoDB[family]?.size?' · '+formatBytes(geoDB[family].size):''}} · {{geoDB[family]?.district?'区县字段可用':'无区县字段'}}</p>
              <div v-if="geoDB[family]?.ready" class="geo-capabilities"><span>{{geoDB[family]?.province===false?'国家级':geoDB[family]?.city===false?'国家 / 省':'国家 / 省 / 市'}}</span><span :class="{'geo-capability--missing':!geoDB[family]?.district}">{{geoDB[family]?.district?'支持区县':'不支持区县'}}</span><span :class="{'geo-capability--missing':geoDB[family]?.isp===false}">{{geoDB[family]?.isp===false?'不支持运营商':'运营商'}}</span></div>
              <div v-if="geoDB[family]?.updated_at" class="geo-family-time">更新于 {{formatDate(geoDB[family].updated_at)}}</div>
              <p v-if="geoDB[family]?.selection_error" class="geo-error">{{geoDB[family].selection_error}}</p>
            </div>
          </div>
          <p v-else class="field-hint">{{geoDBError||'正在读取数据状态…'}}</p>
          <p v-if="geoDBResult" class="geo-result" aria-live="polite">{{geoDBResult}}</p>
        </FonuCard>
        <FonuCard title="地域规则状态" class="geo-policy-card" data-testid="geo-policy-status">
          <template #header><n-button size="small" @click="loadGeoPolicy">刷新状态</n-button></template>
          <template v-if="geoPolicy?.state==='running'">
            <div class="geo-policy-metrics">
              <div><span>IPv4 网段</span><strong>{{(geoPolicy.region_cidrs_v4||0).toLocaleString()}}</strong></div>
              <div><span>IPv6 网段</span><strong>{{(geoPolicy.region_cidrs_v6||0).toLocaleString()}}</strong></div>
              <div><span>独立规则</span><strong>{{geoPolicy.region_policies||0}}</strong></div>
            </div>
            <div class="geo-policy-meta"><span>网关版本 {{geoPolicy.revision}}</span><span v-if="geoPolicy.published_at">发布于 {{formatDate(geoPolicy.published_at)}}</span></div>
          </template>
          <p v-else class="field-hint">尚未读取有效规则状态。</p>
        </FonuCard>
      </div>
      </div>
        <div v-else-if="settingsTab==='backup'" class="settings-grid settings-grid--single"><FonuCard title="备份与恢复" subtitle="导出系统配置或恢复已有备份">
        <div class="data-actions">
          <button type="button" class="data-action-card" :disabled="exporting" @click="exportBackup">
            <n-icon :component="DownloadOutline" class="data-action-card__icon" />
            <div class="data-action-card__title">导出配置</div>
            <div class="data-action-card__hint">下载数据库、证书、密钥与历史配置</div>
          </button>
          <n-upload
            class="data-upload"
            :show-file-list="false" :disabled="restoring || exporting"
            accept=".tar.gz,.tgz"
            :custom-request="restoreRequest"
          >
            <div
              class="data-action-card"
              :class="{ 'data-action-card--disabled': restoring }"
              role="button"
              tabindex="0"
            >
              <n-icon :component="CloudUploadOutline" class="data-action-card__icon" />
              <div class="data-action-card__title">恢复配置</div>
              <div class="data-action-card__hint">从备份文件还原系统配置</div>
            </div>
          </n-upload>
        </div>
        <n-alert v-if="manualOnly" type="warning" :bordered="false" class="backup-warning">商店版恢复备份时会移除外部证书部署配置、脚本和 SSH 主机凭据。原备份文件保持不变。</n-alert>
        <n-alert type="warning" :bordered="false" class="backup-warning">备份包含账号数据和敏感凭据，请妥善保管，不要上传到不受信任的服务。</n-alert><p class="field-hint data-note">恢复前会先确认。完成后会退出登录，请使用备份中的账号重新登录。</p>
      </FonuCard><LocalBackups :disabled="restoring||exporting" @restore="restoreLocal"/></div>
        <div v-else class="settings-grid settings-grid--single"><SettingsVersionCard /></div>
      </fieldset>
      <div v-if="currentCanSave&&settingsTab!=='account'" class="save-bar" data-testid="settings-save-bar">
        <div><strong>{{ currentDirty?'当前分类有未保存修改':'当前配置已保存' }}</strong><small>仅保存当前分类，其他分类草稿保持不变。</small></div>
        <div class="save-bar-actions"><n-button :disabled="!currentDirty || saving" @click="discardCurrent">取消修改</n-button><n-button type="primary" :loading="saving" :disabled="!currentDirty || saving || loading || (settingsTab==='account'&&!accountReady)" @click="save">保存设置</n-button></div>
      </div>
    </div>
  </n-spin>
  <n-modal :show="!!activeProvider" :mask-closable="false" @update:show="value => { if (!value) activeProvider = '' }" preset="card" :title="providerTitle" style="width:600px;max-height:calc(100dvh - 24px);display:flex;flex-direction:column" class="provider-modal">
  <div class="provider-editor"><template v-if="activeProvider==='custom'"><div class="settings-field">
                <div class="settings-field__label">自定义 ACME Directory URL</div>
                <n-input v-model:value="customAcmeDirectoryUrl" placeholder="https://acme.example.com/directory" />
                <p class="field-hint">任意 ACME v2 服务器（内网 step-ca、Vault、EJBCA 或其他新 CA），申请时选择「自定义 ACME」</p>
              </div>
              <ConfiguredSecretField
                v-model="customAcmeEabKid"
                label="自定义 ACME EAB Kid（可选）"
                :configured="customAcmeEabKidHasKey"
                placeholder="服务器要求 EAB 时填写"
              />
              <ConfiguredSecretField
                v-model="customAcmeEabHmac"
                label="自定义 ACME EAB Hmac（可选）"
                :configured="customAcmeEabHmacHasKey"
                placeholder="与 Kid 配对"
              />
              </template>
  <div v-if="activeProvider==='zerossl'" class="acme-provider-block provider-edit-block">
                <div class="acme-provider-block__head">
                  <AcmeApplyLink :url="ACME_APPLY_LINKS.zerossl.url" :link-text="ACME_APPLY_LINKS.zerossl.linkText" />
                </div>
                <ConfiguredSecretField
                  v-model="zerosslEabKid"
                  label="EAB Kid"
                  :configured="zerosslEabKidHasKey"
                  placeholder="Developer 页面生成的 Kid"
                />
                <ConfiguredSecretField
                  v-model="zerosslEabHmac"
                  label="EAB Hmac"
                  :configured="zerosslEabHmacHasKey"
                  placeholder="与 Kid 配对"
                />
                <p class="field-hint">申请 ZeroSSL 证书时必填</p>
              </div>

              
<div v-if="activeProvider==='google'" class="acme-provider-block provider-edit-block">
                <div class="acme-provider-block__head">
                  <AcmeApplyLink :url="ACME_APPLY_LINKS.google.url" :link-text="ACME_APPLY_LINKS.google.linkText" />
                </div>
                <ConfiguredSecretField
                  v-model="googleEabKid"
                  label="EAB Kid"
                  :configured="googleEabKidHasKey"
                  placeholder="Certificate Manager 申请的 Kid"
                />
                <ConfiguredSecretField
                  v-model="googleEabHmac"
                  label="EAB Hmac"
                  :configured="googleEabHmacHasKey"
                  placeholder="与 Kid 配对"
                />
              </div>

              
<div v-if="activeProvider==='sslcom'" class="acme-provider-block provider-edit-block">
                <div class="acme-provider-block__head">
                  <AcmeApplyLink :url="ACME_APPLY_LINKS.sslcom.url" :link-text="ACME_APPLY_LINKS.sslcom.linkText" />
                </div>
                <ConfiguredSecretField
                  v-model="sslcomEabKid"
                  label="EAB Kid"
                  :configured="sslcomEabKidHasKey"
                  placeholder="控制台 ACME 凭据"
                />
                <ConfiguredSecretField
                  v-model="sslcomEabHmac"
                  label="EAB Hmac"
                  :configured="sslcomEabHmacHasKey"
                  placeholder="与 Kid 配对"
                />
              </div>

              
<div v-if="activeProvider==='freessl'" class="acme-provider-block provider-edit-block">
                <div class="acme-provider-block__head">
                  <AcmeApplyLink :url="ACME_APPLY_LINKS.freessl.url" :link-text="ACME_APPLY_LINKS.freessl.linkText" />
                </div>
                <ConfiguredSecretField
                  v-model="freesslEabKid"
                  label="EAB Kid"
                  :configured="freesslEabKidHasKey"
                  placeholder="EAB 管理页生成"
                />
                <ConfiguredSecretField
                  v-model="freesslEabHmac"
                  label="EAB Hmac"
                  :configured="freesslEabHmacHasKey"
                  placeholder="与 Kid 配对"
                />
                <ConfiguredSecretField
                  v-model="freesslAutomationToken"
                  label="Automation Token"
                  :configured="freesslAutomationTokenHasKey"
                  placeholder="freessl.cn 自动化 Token，可自动获取 EAB"
                />
                <div class="settings-field">
                  <div class="settings-field__label">ACME 地址（可选）</div>
                  <n-input v-model:value="freesslDirectoryUrl" placeholder="留空默认 https://acme.litessl.com/acme/v2/directory" />
                  <p class="field-hint">若分配了专属 Directory URL（含路径），粘贴到此处；填写 Automation Token 时可自动拼接旧版路径</p>
                </div>
              </div>

              
<div v-if="activeProvider==='actalis'" class="acme-provider-block provider-edit-block">
                <div class="acme-provider-block__head">
                  <AcmeApplyLink :url="ACME_APPLY_LINKS.actalis.url" :link-text="ACME_APPLY_LINKS.actalis.linkText" />
                </div>
                <ConfiguredSecretField
                  v-model="actalisEabKid"
                  label="EAB Kid"
                  :configured="actalisEabKidHasKey"
                  placeholder="客户区 ACME Credentials"
                />
                <ConfiguredSecretField
                  v-model="actalisEabHmac"
                  label="EAB Hmac"
                  :configured="actalisEabHmacHasKey"
                  placeholder="与 Kid 配对"
                />
                <p class="field-hint">免费套餐为单域名 90 天证书，不支持通配符</p>
              </div>
              
  <p class="field-hint">关闭后保留本次输入；在 ACME 证书分类中保存后生效。留空保留已保存的密钥。</p></div>
  <template #footer><div class="provider-modal-actions"><n-button @click="activeProvider=''">完成编辑</n-button></div></template>
</n-modal>
  <n-modal :show="restoring" :mask-closable="false" :close-on-esc="false" preset="card" :title="restoreTitle" :closable="false" style="width:420px"><div class="restore-progress"><n-spin size="small" /><p>{{ restoreDetail }}</p></div></n-modal>
  <n-modal :show="githubProxyOpen" :mask-closable="!githubProxySaving" :close-on-esc="!githubProxySaving" preset="card" title="GitHub 代理" style="width:min(480px,92vw)" data-testid="geo-github-proxy" @update:show="value=>{if(!value)closeGitHubProxy()}">
    <n-input v-model:value="githubProxy" :disabled="githubProxySaving" placeholder="https://ghproxy.io/" :input-props="{'aria-label':'GitHub 代理'}"/>
    <p class="field-hint">默认使用 https://ghproxy.io/。留空保存表示不使用自定义代理。保存后，立即更新和定时更新都会使用。</p>
    <template #footer><div class="provider-modal-actions"><n-button :disabled="githubProxySaving" @click="closeGitHubProxy">取消</n-button><n-button type="primary" :loading="githubProxySaving" :disabled="!githubProxyDirty||githubProxySaving||refreshingGeoDB" @click="saveGitHubProxy">保存</n-button></div></template>
  </n-modal>
</template>
<script setup lang="ts">
import { computed, h, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { invalidateRouteAuth, setRouteAuthUsername } from '../router'
import {
  NAlert,
  NButton,
  NCheckbox,
  NIcon,
  NInput,
  NInputNumber,
  NModal,
  NRadio,
  NRadioGroup,
  NSelect,
  NSpin,
  NSwitch,
  NUpload,
  useDialog,
  useMessage,
  type UploadCustomRequestOptions,
} from 'naive-ui'
import {
  CheckmarkCircle,
  CloudUploadOutline,
  DesktopOutline,
  DownloadOutline,
  MoonOutline,
  SunnyOutline,
  SettingsOutline, ExtensionPuzzleOutline, ShieldCheckmarkOutline, NotificationsOutline, LockClosedOutline, StatsChartOutline, ServerOutline, InformationCircleOutline,
} from '@vicons/ionicons5'
import { api, type GeoDatabaseStatus, type GeoPolicyStatus, type GeoProviderStatus, type GeoProviderInput } from '../api/client'
import type {
  NotifyEmailConfig,
  NotifyTelegramConfig,
  NotifyTestPayload,
  NotifyType,
  NotifyWebhookConfig,
  WebhookProvider,
} from '../api/types'
import AcmeApplyLink from '../components/AcmeApplyLink.vue'
import ConfiguredSecretField from '../components/ConfiguredSecretField.vue'
import { ACME_APPLY_LINKS } from '../constants/acmeApplyLinks'
import FonuCard from '../components/FonuCard.vue'
import McpSettings from '../components/McpSettings.vue'
import NotifyHistory from '../components/NotifyHistory.vue'
import NotifyChannelIcon from '../components/NotifyChannelIcon.vue'
import {notifyChannels as channelOptions,type ChannelKey} from '../constants/notifyChannels'
import NotificationInbox from '../components/NotificationInbox.vue'
import LocalBackups from '../components/LocalBackups.vue'
import SettingsVersionCard from '../components/SettingsVersionCard.vue'
import LoadError from '../components/LoadError.vue'
import PageHeader from '../components/PageHeader.vue'
import StatusBadge from '../components/StatusBadge.vue'
import FieldHelp from '../components/FieldHelp.vue'
import {
  DEFAULT_LOGIN_FAILURE_THRESHOLD,
  DEFAULT_LOGIN_FAILURE_WINDOW_SEC,
  NOTIFY_EVENT_GROUPS,
} from '../constants/notifyEvents'
import {
  DEFAULT_BARK_SERVER,
  DEFAULT_NTFY_SERVER,
  MASKED_SECRET,
} from '../constants/notifyProviders'
import { invalidateAppTimezoneCache } from '../composables/useAppTimezone'
import { useTheme, themePresets } from '../composables/useTheme'
import { isValidAcmeEmail, validateAcmeEmailMessage } from '../utils/acmeEmail'
import { formatBytes, formatDate } from '../utils/format'

const message = useMessage()
const dialog = useDialog()
const router = useRouter()
const route = useRoute()

const categories = [
 {key:'general',label:'常规设置',icon:SettingsOutline,description:'界面外观、时区与自动任务'},
 {key:'account',label:'账户安全',icon:ShieldCheckmarkOutline,description:'管理员账号与后台访问控制'},
 {key:'mcp',label:'MCP 管理',icon:ExtensionPuzzleOutline,description:'管理 AI 客户端、访问权限与 WAF 变更'},
 {key:'notify',label:'通知管理',icon:NotificationsOutline,description:'站内消息、推送设置与发送结果'},
 {key:'acme',label:'ACME 证书',icon:LockClosedOutline,description:'自动续签、DNS 验证及 CA 凭据'},
 {key:'logs',label:'数据管理',icon:StatsChartOutline,description:'数据保留、访问统计与 IP 数据'},
 {key:'backup',label:'备份与恢复',icon:ServerOutline,description:'系统配置导出与恢复'},
 {key:'version',label:'关于 Fonu',icon:InformationCircleOutline,description:'应用介绍、开源项目与版本信息'},
] as const
type SettingsGroup='general'|'notify'|'acme'|'logs'
const saveGroups:SettingsGroup[]=['general','notify','acme','logs']
const SETTINGS_TAB_NAMES = new Set<string>(categories.map(c=>c.key))
const manualOnly = __MANUAL_DEPLOYMENT__
const activeProvider=ref('')
const savedSettings=ref<Record<string,string>>({})
const baseline=ref<Partial<Record<SettingsGroup,Record<string,string>>>>({})
const initialized=ref(false)
const { setThemeMode, themeMode, themeAccent, setThemeAccent, isDark } = useTheme()
const saving = ref(false)
const loading = ref(false)
const pageError = ref('')
const adminUsername = ref('')
const adminAccessLANOnly=ref(false)
const adminAccessAllowed=ref('')
const adminAccessProxies=ref('')
const adminAccessPeer=ref('')
const adminAccessClient=ref('')
const adminAccessSourceWarning=ref('')
const adminAccessLoaded=ref(false)
const adminAccessLoading=ref(false)
const adminAccessSaving=ref(false)
const adminAccessError=ref('')
const adminAccessBaseline=ref('')
function adminAccessDraft(){const split=(v:string)=>v.split(/[\n,，]+/).map(x=>x.trim()).filter(Boolean);return {lan_only:adminAccessLANOnly.value,allowed:split(adminAccessAllowed.value),trusted_proxies:split(adminAccessProxies.value)}}
const adminAccessDirty=computed(()=>adminAccessLoaded.value&&JSON.stringify(adminAccessDraft())!==adminAccessBaseline.value)
function applyAdminAccessConfig(cfg:import('../api/client').AdminAccessConfig){adminAccessLANOnly.value=cfg.lan_only;adminAccessAllowed.value=(cfg.allowed||[]).join('\n');adminAccessProxies.value=(cfg.trusted_proxies||[]).join('\n')}
function applyAdminAccessInfo(info:import('../api/client').AdminAccessInfo){applyAdminAccessConfig(info.config);adminAccessPeer.value=info.peer;adminAccessClient.value=info.client;adminAccessSourceWarning.value=info.source_warning||'';adminAccessBaseline.value=JSON.stringify(adminAccessDraft());adminAccessLoaded.value=true}
function resetAdminAccessDraft(){if(adminAccessBaseline.value)applyAdminAccessConfig(JSON.parse(adminAccessBaseline.value))}
async function loadAdminAccess(){if(adminAccessLoading.value||adminAccessSaving.value)return;adminAccessLoading.value=true;adminAccessError.value='';try{applyAdminAccessInfo(await api.getAdminAccess())}catch(error){adminAccessError.value=error instanceof Error?error.message:'读取后台访问策略失败'}finally{adminAccessLoading.value=false}}
async function saveAdminAccess(){if(!adminAccessDirty.value||adminAccessSaving.value||saving.value)return;adminAccessSaving.value=true;try{applyAdminAccessInfo(await api.saveAdminAccess(adminAccessDraft()));message.success('后台访问控制已保存')}catch(error){message.error(error instanceof Error?error.message:'保存失败')}finally{adminAccessSaving.value=false}}
const accountForm = reactive({new_username:'',current_password:'',new_password:'',confirm_password:''})
const usernameChanged=computed(()=>!!accountForm.new_username.trim()&&accountForm.new_username.trim()!==adminUsername.value)
const passwordMismatch=computed(()=>!!accountForm.confirm_password&&accountForm.new_password!==accountForm.confirm_password)
const accountDirty=computed(()=>usernameChanged.value||!!accountForm.current_password||!!accountForm.new_password||!!accountForm.confirm_password)
const accountReady=computed(()=>!!adminUsername.value&&!!accountForm.current_password&&(usernameChanged.value||!!accountForm.new_password)&&accountForm.new_password===accountForm.confirm_password)
function resetAccountForm(){accountForm.new_username='';accountForm.current_password='';accountForm.new_password='';accountForm.confirm_password=''}
watch(()=>accountForm.new_password,value=>{if(!value)accountForm.confirm_password=''})
const exporting = ref(false)
const restoring = ref(false)
const restorePhase = ref<'upload' | 'check'>('upload')
const restorePercent = ref(0)
const restoreTitle = computed(() => (restorePhase.value === 'upload' ? '正在上传备份' : '正在校验数据库'))
const restoreDetail = computed(() => {
  if (restorePhase.value === 'upload') return `已上传 ${restorePercent.value}%。`
  return '正在检查备份是否完整，数据库较大时需要一些时间。'
})

const form = reactive({
  theme: 'system',
  timezone: 'Asia/Shanghai',
})

const settingsTab = ref('general')
type NotifySection='inbox'|'push'|'history'
const notifySection=ref<NotifySection>('inbox')
const notifySections=[{key:'inbox',label:'消息中心'},{key:'push',label:'推送设置'},{key:'history',label:'推送记录'}] as const
function applyNotifySection(){const value=route.query.section;notifySection.value=value==='push'||value==='history'?value:'inbox'}
function switchNotifySection(section:NotifySection){if(saving.value||notifyTesting.value)return;notifySection.value=section;void router.replace({name:'settings',query:{tab:'notify',section}})}
const categoryTitle=computed(()=>categories.find(c=>c.key===settingsTab.value)?.label || '关于 Fonu')
const categoryDescription=computed(()=>categories.find(c=>c.key===settingsTab.value)?.description || '版本信息与更新日志')
const currentCanSave=computed(()=>settingsTab.value==='account'||(settingsTab.value==='notify'?notifySection.value==='push':saveGroups.includes(settingsTab.value as SettingsGroup)))
const dirtyGroups=computed<Record<string,boolean>>(()=>({...Object.fromEntries(saveGroups.map(group=>[group,initialized.value && JSON.stringify(groupPayload(group))!==JSON.stringify(baseline.value[group]) ])),account:initialized.value&&(accountDirty.value||adminAccessDirty.value)}))
const currentDirty=computed(()=>Boolean(dirtyGroups.value[settingsTab.value]))
const anyDirty=computed(()=>Object.values(dirtyGroups.value).some(Boolean)||adminAccessDirty.value)
function switchTab(tab:string){if(saving.value||restoring.value||geoProviderBusy.value)return;settingsTab.value=tab;if(tab==='notify')notifySection.value='inbox';void router.replace({name:'settings',query:{tab,...(tab==='notify'?{section:'inbox'}:{})}})}
const notifyType = ref<NotifyType>('')
const selectedNotifyType=ref<NotifyType>('webhook')
const notifyEnabled=computed({get:()=>Boolean(notifyType.value),set:(on:boolean)=>{notifyType.value=on?selectedNotifyType.value:''}})
const notifySignature=ref('')
const savedWebhookAppID=ref('')
const savedWebhookAPIBase=ref('')
const savedWebhookSigned=ref(false)

const notifyEventFlags = reactive<Record<string, boolean>>({
  on_public_ip_change:true,
  on_waf_block:true,
  on_waf_ban:true,
  on_ddns_ip_change: true,
  on_ddns_failure: true,
  on_cert_expiry: true,
  on_cert_renew_success: true,
  on_cert_renew_failure: true,
  on_ip_frequent_access: false,
  on_scan:false,
  on_cc:false,
  on_login_failure: false,
  on_maintenance_failure:true,
  on_gateway_publication_failure: true,
})
const totalNotifyCount=NOTIFY_EVENT_GROUPS.reduce((sum,group)=>sum+group.events.length,0)
const enabledNotifyCount=computed(()=>NOTIFY_EVENT_GROUPS.reduce((sum,group)=>sum+group.events.filter(event=>notifyEventFlags[event.key]).length,0))
const notifyIPFrequentThreshold = ref(100)
const notifyIPFrequentWindowSec = ref(60)
const notifyLoginFailureThreshold = ref(DEFAULT_LOGIN_FAILURE_THRESHOLD)
const notifyLoginFailureWindowSec = ref(DEFAULT_LOGIN_FAILURE_WINDOW_SEC)
const notifyTesting = ref(false)
const notifySMTPPassword = ref('')
const notifyWebhookKey = ref('')
const notifyTelegramToken = ref('')
const notifyEmailToText = ref('')
const notifyEmail = reactive({
  host: '',
  port: 587,
  username: '',
  from: '',
  tls: true,
  has_password: false,
})
const savedWebhookProvider=ref<WebhookProvider>('bark')
const notifyWebhook = reactive({
  provider: 'bark' as WebhookProvider,
  app_id:'',agent_id:'',recipient:'',recipient_type:'open_id',api_base:'',signed:false,
  server: DEFAULT_BARK_SERVER,
  topic: '',
  url: '',
  has_secret: false,
})
const isAppMode=computed(()=>notifyWebhook.provider==='wecom_app'||notifyWebhook.provider==='feishu_app')
const selectedChannel=computed<ChannelKey>(()=>selectedNotifyType.value==='email'?'email':selectedNotifyType.value==='telegram'?'telegram':notifyWebhook.provider==='wecom_app'?'wecom':notifyWebhook.provider==='feishu_app'?'feishu':notifyWebhook.provider)
const hasSavedWebhookSecret = computed(() => notifyWebhook.has_secret && notifyWebhook.provider === savedWebhookProvider.value && (!isAppMode.value||(notifyWebhook.app_id.trim()===savedWebhookAppID.value && notifyWebhook.api_base.trim()===savedWebhookAPIBase.value)))
const hasSavedSignature=computed(()=>hasSavedWebhookSecret.value&&savedWebhookSigned.value)
function setWebhookProvider(provider:WebhookProvider){
 if(notifyWebhook.provider===provider)return
 notifyWebhook.provider=provider;notifyWebhookKey.value='';notifySignature.value=''
 Object.assign(notifyWebhook,{app_id:'',agent_id:'',recipient:'',recipient_type:'open_id',api_base:'',signed:false,server:provider==='bark'?DEFAULT_BARK_SERVER:provider==='ntfy'?DEFAULT_NTFY_SERVER:'',topic:'',url:''})
}
function selectChannel(key:ChannelKey){
 if(key===selectedChannel.value)return
 const enabled=notifyEnabled.value
 selectedNotifyType.value=key==='email'||key==='telegram'?key:'webhook'
 if(selectedNotifyType.value==='webhook' && !(key==='wecom'&&notifyWebhook.provider==='wecom_app') && !(key==='feishu'&&notifyWebhook.provider==='feishu_app'))setWebhookProvider(key as WebhookProvider)
 if(enabled)notifyType.value=selectedNotifyType.value
}
function changeNotifyMode(mode:string){const platform=selectedChannel.value;if(platform==='wecom'||platform==='feishu')setWebhookProvider((mode==='app'?platform+'_app':platform) as WebhookProvider)}
function buildWebhookSecret(){
 const primary=resolveSecretInput(notifyWebhookKey.value,hasSavedWebhookSecret.value)
 if(notifyWebhook.signed && !isAppMode.value && (notifyWebhook.provider==='feishu'||notifyWebhook.provider==='dingtalk'))return 'fonu-robot-v1:'+JSON.stringify({primary,signature:resolveSecretInput(notifySignature.value,hasSavedSignature.value)})
 return primary
}
const notifyTelegram = reactive({
  chat_id: '',
  proxy_url: '',
  has_bot_token: false,
})
const ddnsInterval = ref(5)
const localBackupEnabled=ref(false)
const localBackupKeep=ref<number|null>(7)
const certThreshold = ref(30)
const logRetention = ref(30)
const analyticsRetention = ref(30)
const analyticsExcludePrivate = ref(true)
const geoDB = ref<GeoDatabaseStatus | null>(null)
const geoPolicy=ref<GeoPolicyStatus|null>(null)
async function loadGeoPolicy(){try{geoPolicy.value=await api.getGeoPolicyStatus()}catch{geoPolicy.value=null}}
const refreshingGeoDB = ref(false)
const geoDBError = ref('')
const geoDBResult = ref('')
const githubProxy = ref('')
const githubProxySaved = ref('')
const githubProxySaving = ref(false)
const githubProxyOpen = ref(false)
const githubProxyDirty = computed(()=>githubProxy.value.trim()!==githubProxySaved.value)
function showGitHubProxy(value:string){const proxy=(value||'').trim();if(!proxy)return '';return proxy.endsWith('/')?proxy:proxy+'/'}
const providerStatus=ref<GeoProviderStatus|null>(null)
const providerMode=ref<'builtin'|'custom'>('builtin')
const providerSource=ref<'local'|'file'>('local')
const providerIPv4=ref(true),providerIPv6=ref(true)
const providerFile=ref<File|null>(null),providerFileKey=ref(0)
const xdbState=ref<GeoDatabaseStatus|null>(null)
const xdbFamily=ref<'ipv4'|'ipv6'>('ipv4'),xdbFormat=ref('open'),xdbSample=ref('')
const hasCustomXDB=computed(()=>xdbState.value?.ipv4?.source==='custom'||xdbState.value?.ipv6?.source==='custom')
const legacyCIDR=computed(()=>providerStatus.value?.mode==='custom'&&!['generated','local','local_cidr'].includes(providerStatus.value.kind||''))
const activeProviderLabel=computed(()=>providerStatus.value?.mode==='custom'?(providerStatus.value.kind==='generated'?'本地生成 CIDR':legacyCIDR.value?'已保存 CIDR 快照':'导入 CIDR'):hasCustomXDB.value?'本地 XDB（含导入库）':'内置 ip2region')
function clearProviderFile(){providerFile.value=null;providerFileKey.value++}
function selectProviderFile(e:Event){providerFile.value=(e.target as HTMLInputElement).files?.[0]||null;providerTest.value=''}
function changeProviderMode(value:string|number|boolean){if(value!=='builtin'&&value!=='custom')return;providerMode.value=value;providerSource.value='local';providerIPv4.value=true;providerIPv6.value=false;clearProviderFile()}
function changeProviderSource(value:string|number|boolean){if(value!=='local'&&value!=='file')return;providerSource.value=value;clearProviderFile();if(xdbState.value?.ipv4?.source==='custom')xdbFamily.value='ipv4';else if(xdbState.value?.ipv6?.source==='custom')xdbFamily.value='ipv6'}
const providerValid=computed(()=>{
 if(providerSource.value==='file')return !!providerFile.value&&(providerMode.value==='custom'?(providerIPv4.value||providerIPv6.value):providerStatus.value?.mode==='builtin'&&!!xdbSample.value.trim())
 if(providerMode.value==='builtin'&&providerStatus.value?.mode==='builtin'&&hasCustomXDB.value)return xdbState.value?.[xdbFamily.value]?.source==='custom'
 return true
})
const providerTesting=ref(false),providerSaving=ref(false),providerTest=ref('')
const geoProviderBusy=computed(()=>providerTesting.value||providerSaving.value||refreshingGeoDB.value||githubProxySaving.value)
function providerInput():GeoProviderInput{return {kind:providerMode.value==='custom'?'generated':'',url:'',token:'',clear_token:true,timeout_seconds:30,update_hours:24}}
const providerDirty=computed(()=>{
 const st=providerStatus.value;if(!st)return false
 const source=st.mode==='builtin'?(hasCustomXDB.value?'file':'local'):st.kind==='generated'?'local':'file'
 return providerMode.value!==st.mode||providerSource.value!==source||!!providerFile.value
})
function discardProvider(){if(providerStatus.value&&!geoProviderBusy.value){applyProvider(providerStatus.value);providerTest.value=''}}
function updateProviderStatus(st:GeoProviderStatus){if(providerDirty.value)providerStatus.value=st;else applyProvider(st)}
watch([providerMode,providerSource,providerIPv4,providerIPv6,xdbFamily,xdbFormat,xdbSample],()=>{providerTest.value=''})
function applyProvider(st:GeoProviderStatus){providerStatus.value=st;providerMode.value=st.mode;providerSource.value=st.mode==='builtin'?(hasCustomXDB.value?'file':'local'):st.kind==='generated'?'local':'file';providerIPv4.value=st.ipv4_enabled??true;providerIPv6.value=st.ipv6_enabled??true;clearProviderFile();xdbSample.value='';xdbFamily.value=xdbState.value?.ipv4?.source==='custom'?'ipv4':xdbState.value?.ipv6?.source==='custom'?'ipv6':'ipv4';xdbFormat.value=xdbState.value?.[xdbFamily.value]?.format||'open'}
async function testProvider(){
 if(geoProviderBusy.value||!providerValid.value)return
 providerTesting.value=true;providerTest.value=''
 try{const st=providerSource.value==='file'&&providerMode.value==='custom'&&providerFile.value?await api.importGeoCIDR(providerFile.value,providerIPv4.value,providerIPv6.value,true):await api.testGeoProvider({...providerInput(),mode:providerMode.value});providerTest.value='校验成功：本地规则编译通过'+(st.preview?'；规则网段 IPv4 '+st.preview.previous_ipv4+' → '+st.preview.ipv4+'，IPv6 '+st.preview.previous_ipv6+' → '+st.preview.ipv6:'')+'；未应用。'}
 catch(e){providerTest.value=e instanceof Error?e.message:'校验失败'}finally{providerTesting.value=false}
}
async function saveProvider(){
 if(geoProviderBusy.value||!providerDirty.value||!providerValid.value)return
 providerSaving.value=true;providerTest.value=''
 try{
  let st:GeoProviderStatus
  if(providerSource.value==='file'&&providerFile.value){
   if(providerMode.value==='custom')st=await api.importGeoCIDR(providerFile.value,providerIPv4.value,providerIPv6.value)
   else{xdbState.value=await api.importXDB(providerFile.value,xdbFamily.value,xdbFormat.value,xdbSample.value.trim());st=await api.getGeoProvider()}
  }else if(providerMode.value==='builtin'&&providerStatus.value?.mode==='builtin'&&hasCustomXDB.value){
   xdbState.value=await api.restoreXDB(xdbFamily.value);st=await api.getGeoProvider()
  }else st=await api.saveGeoProvider({mode:providerMode.value,...providerInput()})
  applyProvider(st);await loadGeoDB();message.success('IP 数据源已应用')
 }catch(e){providerTest.value=e instanceof Error?e.message:'应用失败';message.error(providerTest.value)}
 finally{providerSaving.value=false}
}
async function loadGeoDB(){
  try{
    const [dbState,providerState,xdb,proxyState]=await Promise.all([api.getGeoDatabase(),api.getGeoProvider(),api.getXDBStatus(),api.getGitHubProxy()]);geoDB.value=dbState;xdbState.value=xdb;updateProviderStatus(providerState);if(!githubProxyOpen.value){githubProxy.value=showGitHubProxy(proxyState.proxy||'');githubProxySaved.value=githubProxy.value}await loadGeoPolicy()
    geoDBError.value=''
  }catch(error){geoDBError.value=error instanceof Error?error.message:'读取数据库状态失败'}
}
function openGitHubProxy(){
  if(githubProxySaving.value||refreshingGeoDB.value)return
  githubProxy.value=githubProxySaved.value
  githubProxyOpen.value=true
}
function closeGitHubProxy(){
  if(githubProxySaving.value)return
  githubProxy.value=githubProxySaved.value
  githubProxyOpen.value=false
}
async function saveGitHubProxy(){
  if(githubProxySaving.value||refreshingGeoDB.value||!githubProxyDirty.value)return
  githubProxySaving.value=true
  try{
    const st=await api.saveGitHubProxy(githubProxy.value.trim())
    githubProxy.value=showGitHubProxy(st.proxy||'')
    githubProxySaved.value=githubProxy.value
    githubProxyOpen.value=false
    message.success('GitHub 代理已保存')
  }catch(error){message.error(error instanceof Error?error.message:'保存 GitHub 代理失败')}
  finally{githubProxySaving.value=false}
}
async function refreshGeoDB(){
  if(geoProviderBusy.value)return
  refreshingGeoDB.value=true;geoDBResult.value=''
  try{
    const result=await api.refreshGeoDatabase()
    geoDB.value=result.status;await loadGeoDB()
    const errors=[result.ipv4_error,result.ipv6_error].filter(Boolean)
    geoDBResult.value=errors.length?errors.join('；'):'内置数据已更新'
    if(errors.length)message.warning(geoDBResult.value);else message.success(geoDBResult.value)
  }catch(error){
    geoDBResult.value=error instanceof Error?error.message:'数据库更新失败'
    message.error(geoDBResult.value)
    await loadGeoDB()
  }finally{refreshingGeoDB.value=false}
}
const acmeEmail = ref('')
const acmeEmailInputStatus = computed(() => {
  const email = acmeEmail.value.trim()
  if (!email) return undefined
  return isValidAcmeEmail(email) ? undefined : 'error'
})
const zerosslApiKey = ref('')
const zerosslHasKey = ref(false)
const zerosslEabKid = ref('')
const zerosslEabKidHasKey = ref(false)
const zerosslEabHmac = ref('')
const zerosslEabHmacHasKey = ref(false)
const googleEabKid = ref('')
const googleEabKidHasKey = ref(false)
const googleEabHmac = ref('')
const googleEabHmacHasKey = ref(false)
const sslcomEabKid = ref('')
const sslcomEabKidHasKey = ref(false)
const sslcomEabHmac = ref('')
const sslcomEabHmacHasKey = ref(false)
const freesslEabKid = ref('')
const freesslEabKidHasKey = ref(false)
const freesslEabHmac = ref('')
const freesslEabHmacHasKey = ref(false)
const freesslDirectoryUrl = ref('')
const freesslAutomationToken = ref('')
const freesslAutomationTokenHasKey = ref(false)
const acmeDnsPropagationTimeout = ref(180)
const acmeDnsDisableAuthNS = ref(false)
const acmeDnsIgnorePropagation = ref(false)
const actalisEabKid = ref('')
const actalisEabKidHasKey = ref(false)
const actalisEabHmac = ref('')
const actalisEabHmacHasKey = ref(false)
const customAcmeDirectoryUrl = ref('')
const customAcmeEabKid = ref('')
const customAcmeEabKidHasKey = ref(false)
const customAcmeEabHmac = ref('')
const customAcmeEabHmacHasKey = ref(false)
const acmeProviders=computed(()=>[
 {key:'zerossl',label:'ZeroSSL',hint:'EAB Kid / Hmac',ready:zerosslEabKidHasKey.value&&zerosslEabHmacHasKey.value,draft:!!(zerosslEabKid.value||zerosslEabHmac.value)},
 {key:'google',label:'Google Trust Services',hint:'EAB Kid / Hmac',ready:googleEabKidHasKey.value&&googleEabHmacHasKey.value,draft:!!(googleEabKid.value||googleEabHmac.value)},
 {key:'sslcom',label:'SSL.com',hint:'EAB Kid / Hmac',ready:sslcomEabKidHasKey.value&&sslcomEabHmacHasKey.value,draft:!!(sslcomEabKid.value||sslcomEabHmac.value)},
 {key:'freessl',label:'FreeSSL',hint:'EAB 或 Automation Token',ready:freesslAutomationTokenHasKey.value||(freesslEabKidHasKey.value&&freesslEabHmacHasKey.value),draft:!!(freesslEabKid.value||freesslEabHmac.value||freesslAutomationToken.value)||freesslDirectoryUrl.value!==String(savedSettings.value.freessl_directory_url??'')},
 {key:'actalis',label:'Actalis',hint:'EAB Kid / Hmac',ready:actalisEabKidHasKey.value&&actalisEabHmacHasKey.value,draft:!!(actalisEabKid.value||actalisEabHmac.value)},
 {key:'custom',label:'自定义 ACME',hint:'Directory URL / 可选 EAB',ready:!!savedSettings.value.custom_acme_directory_url,draft:!!(customAcmeEabKid.value||customAcmeEabHmac.value)||customAcmeDirectoryUrl.value!==String(savedSettings.value.custom_acme_directory_url??'')},
])
const providerTitle=computed(()=>acmeProviders.value.find(item=>item.key===activeProvider.value)?.label || 'ACME 凭据')
const themeOptions = [
  { value: 'system', label: '跟随系统', icon: DesktopOutline },
  { value: 'light', label: '浅色', icon: SunnyOutline },
  { value: 'dark', label: '深色', icon: MoonOutline },
]

const timezoneOptions = [
  { label: 'Asia/Shanghai (UTC+8)', value: 'Asia/Shanghai' },
  { label: 'Asia/Tokyo (UTC+9)', value: 'Asia/Tokyo' },
  { label: 'UTC', value: 'UTC' },
  { label: 'America/New_York (UTC-5/-4)', value: 'America/New_York' },
  { label: 'Europe/London (UTC+0/+1)', value: 'Europe/London' },
]

function selectTheme(mode: string) {
  form.theme = mode
  setThemeMode(mode)
}

function applySettingsToForm(settings: Record<string, string>, group?:SettingsGroup) {
  const applies=(key:SettingsGroup)=>!group||group===key
  if(applies('general')){
    Object.assign(form,{theme:settings.theme ?? themeMode.value,timezone:settings.timezone ?? 'Asia/Shanghai'})
    ddnsInterval.value=Number(settings.ddns_check_interval_minutes??5)
    localBackupEnabled.value=settings.local_backup_enabled==='true'
    localBackupKeep.value=Number(settings.local_backup_keep??7)
  }
  if(applies('notify'))applyNotifySettings(settings)
  if(applies('logs')){
  logRetention.value = Number(settings.log_retention_days ?? 30)
  analyticsRetention.value = Number(settings.analytics_retention_days ?? 30)
  analyticsExcludePrivate.value = settings.analytics_exclude_private_ips !== 'false'
  }
  if(applies('acme')){
  certThreshold.value = Number(settings.cert_renew_threshold_days ?? 30)
  acmeEmail.value = settings.acme_email ?? ''
  zerosslHasKey.value = Boolean(settings.zerossl_api_key?.trim())
  zerosslApiKey.value = ''
  zerosslEabKidHasKey.value = Boolean(settings.zerossl_eab_kid?.trim())
  zerosslEabKid.value = ''
  zerosslEabHmacHasKey.value = Boolean(settings.zerossl_eab_hmac_key?.trim())
  zerosslEabHmac.value = ''
  googleEabKidHasKey.value = Boolean(settings.google_eab_kid?.trim())
  googleEabKid.value = ''
  googleEabHmacHasKey.value = Boolean(settings.google_eab_hmac?.trim())
  googleEabHmac.value = ''
  sslcomEabKidHasKey.value = Boolean(settings.sslcom_eab_kid?.trim())
  sslcomEabKid.value = ''
  sslcomEabHmacHasKey.value = Boolean(settings.sslcom_eab_hmac?.trim())
  sslcomEabHmac.value = ''
  freesslEabKidHasKey.value = Boolean(settings.freessl_eab_kid?.trim())
  freesslEabKid.value = ''
  freesslEabHmacHasKey.value = Boolean(settings.freessl_eab_hmac?.trim())
  freesslEabHmac.value = ''
  freesslDirectoryUrl.value = settings.freessl_directory_url ?? ''
  freesslAutomationTokenHasKey.value = Boolean(settings.freessl_automation_token?.trim())
  freesslAutomationToken.value = ''
  acmeDnsPropagationTimeout.value = Number(settings.acme_dns_propagation_timeout_sec || 180) || 180
  acmeDnsDisableAuthNS.value = settings.acme_dns_disable_auth_ns === '1'
  acmeDnsIgnorePropagation.value = settings.acme_dns_ignore_propagation === '1'
  actalisEabKidHasKey.value = Boolean(settings.actalis_eab_kid?.trim())
  actalisEabKid.value = ''
  actalisEabHmacHasKey.value = Boolean(settings.actalis_eab_hmac?.trim())
  actalisEabHmac.value = ''
  customAcmeDirectoryUrl.value = settings.custom_acme_directory_url ?? ''
  customAcmeEabKidHasKey.value = Boolean(settings.custom_acme_eab_kid?.trim())
  customAcmeEabKid.value = ''
  customAcmeEabHmacHasKey.value = Boolean(settings.custom_acme_eab_hmac?.trim())
  customAcmeEabHmac.value = ''
  }
}

onBeforeUnmount(()=>{disposed=true})

function applyNotifySettings(settings: Record<string, string>) {
  notifyType.value = (settings.notify_type as NotifyType) || ''
  notifySMTPPassword.value = ''
  notifyWebhookKey.value = ''
  notifySignature.value=''
  notifyTelegramToken.value = ''

  try {
    const email = JSON.parse(settings.notify_email_json || '{}') as NotifyEmailConfig
    notifyEmail.host = email.host ?? ''
    notifyEmail.port = email.port ?? 587
    notifyEmail.username = email.username ?? ''
    notifyEmail.from = email.from ?? ''
    notifyEmail.tls = email.tls ?? true
    notifyEmail.has_password = email.has_password ?? false
    notifyEmailToText.value = (email.to ?? []).join('\n')
  } catch {
    notifyEmailToText.value = ''
  }

  try {
    const webhook = JSON.parse(settings.notify_webhook_json || '{}') as NotifyWebhookConfig
    notifyWebhook.provider = webhook.provider ?? 'bark'
    savedWebhookProvider.value=notifyWebhook.provider
    Object.assign(notifyWebhook,{app_id:webhook.app_id??'',agent_id:webhook.agent_id??'',recipient:webhook.recipient??'',recipient_type:webhook.recipient_type??'open_id',api_base:webhook.api_base??'',signed:webhook.signed??false})
    savedWebhookAppID.value=notifyWebhook.app_id.trim()
    savedWebhookAPIBase.value=notifyWebhook.api_base.trim()
    savedWebhookSigned.value=notifyWebhook.signed
    selectedNotifyType.value=notifyType.value||webhook.preferred_type||'webhook'
    notifyWebhook.server = webhook.server ?? (webhook.provider === 'ntfy' ? DEFAULT_NTFY_SERVER : DEFAULT_BARK_SERVER)
    notifyWebhook.topic = webhook.topic ?? ''
    notifyWebhook.url = webhook.url ?? ''
    notifyWebhook.has_secret = webhook.has_secret ?? false
  } catch {
    Object.assign(notifyWebhook,{provider:'bark',app_id:'',agent_id:'',recipient:'',recipient_type:'open_id',api_base:'',signed:false,has_secret:false,server:DEFAULT_BARK_SERVER,topic:'',url:''})
    savedWebhookProvider.value='bark'
    savedWebhookAppID.value='';savedWebhookAPIBase.value='';savedWebhookSigned.value=false
    selectedNotifyType.value=notifyType.value||'webhook'
  }

  try {
    const telegram = JSON.parse(settings.notify_telegram_json || '{}') as NotifyTelegramConfig
    notifyTelegram.chat_id = telegram.chat_id ?? ''
    notifyTelegram.proxy_url = telegram.proxy_url ?? ''
    notifyTelegram.has_bot_token = telegram.has_bot_token ?? false
  } catch {
    notifyTelegram.chat_id = ''
    notifyTelegram.proxy_url = ''
  }

  if (settings.notify_type === undefined && settings.notify_webhook_url) {
    notifyType.value = 'webhook'
    notifyWebhook.provider = 'custom'
    savedWebhookProvider.value='custom'
    notifyWebhook.url = settings.notify_webhook_url
    selectedNotifyType.value='webhook'
  }

  const flagOn = (key: string) => settings[key] !== '0' && settings[key] !== 'false'
  const flagOptIn = (key: string) => settings[key] === '1' || settings[key] === 'true'

  notifyEventFlags.on_public_ip_change=flagOn('notify_on_public_ip_change')
  notifyEventFlags.on_waf_block=flagOn('notify_on_waf_block')
  notifyEventFlags.on_waf_ban=flagOn('notify_on_waf_ban')
  notifyEventFlags.on_maintenance_failure=flagOn('notify_on_maintenance_failure')
  notifyEventFlags.on_scan=flagOptIn('notify_on_scan')
  notifyEventFlags.on_cc=flagOptIn('notify_on_cc')
  const hasNewNotifyEvents =
    settings.notify_on_ddns_ip_change != null ||
    settings.notify_on_ddns_failure != null ||
    settings.notify_on_cert_expiry != null ||
    settings.notify_on_cert_renew_success != null ||
    settings.notify_on_cert_renew_failure != null ||
    settings.notify_on_ip_frequent_access != null ||
    settings.notify_on_login_failure != null ||
    settings.notify_on_gateway_publication_failure != null

  if (hasNewNotifyEvents) {
    notifyEventFlags.on_ddns_ip_change = flagOn('notify_on_ddns_ip_change')
    notifyEventFlags.on_ddns_failure = flagOn('notify_on_ddns_failure')
    notifyEventFlags.on_cert_expiry = flagOn('notify_on_cert_expiry')
    notifyEventFlags.on_cert_renew_success = flagOn('notify_on_cert_renew_success')
    notifyEventFlags.on_cert_renew_failure = flagOn('notify_on_cert_renew_failure')
    notifyEventFlags.on_ip_frequent_access = flagOptIn('notify_on_ip_frequent_access')
    notifyEventFlags.on_login_failure = flagOptIn('notify_on_login_failure')
    notifyEventFlags.on_gateway_publication_failure = flagOn('notify_on_gateway_publication_failure')
  } else {
    const legacyDDNS = flagOn('notify_on_ddns_error')
    const legacyCert = flagOn('notify_on_cert_error')
    notifyEventFlags.on_ddns_failure = legacyDDNS
    notifyEventFlags.on_cert_expiry = legacyCert
    notifyEventFlags.on_cert_renew_failure = legacyCert
    notifyEventFlags.on_ddns_ip_change = true
    notifyEventFlags.on_cert_renew_success = true
    notifyEventFlags.on_gateway_publication_failure = true
    notifyEventFlags.on_ip_frequent_access = false
    notifyEventFlags.on_login_failure = false
  }
  notifyIPFrequentThreshold.value = Number(settings.notify_ip_frequent_threshold || 100)
  notifyIPFrequentWindowSec.value = Number(settings.notify_ip_frequent_window_sec || 60)
  notifyLoginFailureThreshold.value = Number(settings.notify_login_failure_threshold || DEFAULT_LOGIN_FAILURE_THRESHOLD)
  notifyLoginFailureWindowSec.value = Number(settings.notify_login_failure_window_sec || DEFAULT_LOGIN_FAILURE_WINDOW_SEC)
}

function buildNotifyEmailJSON(): string {
  const payload: NotifyEmailConfig = {
    host: notifyEmail.host.trim(),
    port: notifyEmail.port || 587,
    username: notifyEmail.username.trim(),
    from: notifyEmail.from.trim(),
    to: notifyEmailToText.value
      .split('\n')
      .map((line) => line.trim())
      .filter(Boolean),
    tls: notifyEmail.tls,
    has_password: notifyEmail.has_password || Boolean(notifySMTPPassword.value.trim()),
  }
  return JSON.stringify(payload)
}

function buildNotifyWebhookJSON(): string {
  const payload: NotifyWebhookConfig = {
    provider: notifyWebhook.provider,
    app_id:notifyWebhook.app_id.trim(),agent_id:notifyWebhook.agent_id.trim(),recipient:notifyWebhook.recipient.trim(),recipient_type:notifyWebhook.recipient_type,api_base:notifyWebhook.api_base.trim(),signed:notifyWebhook.signed,preferred_type:selectedNotifyType.value,
    server: notifyWebhook.server.trim(),
    key: '',
    topic: notifyWebhook.topic.trim(),
    url: notifyWebhook.url.trim(),
    has_secret: hasSavedWebhookSecret.value || Boolean(notifyWebhookKey.value.trim()),
  }
  return JSON.stringify(payload)
}

function buildNotifyTelegramJSON(): string {
  const payload: NotifyTelegramConfig = {
    chat_id: notifyTelegram.chat_id.trim(),
    proxy_url: notifyTelegram.proxy_url.trim(),
    has_bot_token: notifyTelegram.has_bot_token || Boolean(notifyTelegramToken.value.trim()),
  }
  return JSON.stringify(payload)
}

function resolveSecretInput(value: string, hasExisting: boolean) {
  const trimmed = value.trim()
  if (trimmed) return trimmed
  if (hasExisting) return MASKED_SECRET
  return ''
}

function buildNotifyTestPayload(): NotifyTestPayload {
  return {
    type: notifyType.value,
    email: JSON.parse(buildNotifyEmailJSON()) as NotifyEmailConfig,
    webhook: JSON.parse(buildNotifyWebhookJSON()) as NotifyWebhookConfig,
    telegram: JSON.parse(buildNotifyTelegramJSON()) as NotifyTelegramConfig,
    on_public_ip_change:notifyEventFlags.on_public_ip_change,
    on_waf_block:notifyEventFlags.on_waf_block,
    on_waf_ban:notifyEventFlags.on_waf_ban,
    on_ddns_ip_change: notifyEventFlags.on_ddns_ip_change,
    on_ddns_failure: notifyEventFlags.on_ddns_failure,
    on_cert_expiry: notifyEventFlags.on_cert_expiry,
    on_cert_renew_success: notifyEventFlags.on_cert_renew_success,
    on_cert_renew_failure: notifyEventFlags.on_cert_renew_failure,
    on_ip_frequent_access: notifyEventFlags.on_ip_frequent_access,
    on_scan:notifyEventFlags.on_scan,
    on_cc:notifyEventFlags.on_cc,
    on_login_failure: notifyEventFlags.on_login_failure,
    on_maintenance_failure:notifyEventFlags.on_maintenance_failure,
    on_gateway_publication_failure: notifyEventFlags.on_gateway_publication_failure,
    ip_frequent_threshold: notifyIPFrequentThreshold.value,
    ip_frequent_window_sec: notifyIPFrequentWindowSec.value,
    login_failure_threshold: notifyLoginFailureThreshold.value,
    login_failure_window_sec: notifyLoginFailureWindowSec.value,
    smtp_password: resolveSecretInput(notifySMTPPassword.value, notifyEmail.has_password),
    webhook_secret: buildWebhookSecret(),
    telegram_token: resolveSecretInput(notifyTelegramToken.value, notifyTelegram.has_bot_token),
  }
}

async function testNotify() {
  if(notifyTesting.value||saving.value)return
  if (!notifyType.value) {
    message.warning('请先选择通知方式')
    return
  }
  notifyTesting.value = true
  try {
    const result = await api.testNotify(buildNotifyTestPayload())
    message.success(result.message || '测试通知已发送')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '测试通知失败')
  } finally {
    notifyTesting.value = false
  }
}

function buildSavePayload() {
  const payload: Record<string, string> = {
    theme: form.theme,
    timezone: form.timezone,
    notify_type: notifyType.value,
    notify_email_json: buildNotifyEmailJSON(),
    notify_smtp_password: resolveSecretInput(notifySMTPPassword.value, notifyEmail.has_password),
    notify_webhook_json: buildNotifyWebhookJSON(),
    notify_webhook_secret: buildWebhookSecret(),
    notify_telegram_json: buildNotifyTelegramJSON(),
    notify_telegram_token: resolveSecretInput(notifyTelegramToken.value, notifyTelegram.has_bot_token),
    notify_on_public_ip_change:notifyEventFlags.on_public_ip_change?'1':'0',
    notify_on_waf_block:notifyEventFlags.on_waf_block?'1':'0',
    notify_on_waf_ban:notifyEventFlags.on_waf_ban?'1':'0',
    notify_on_ddns_ip_change: notifyEventFlags.on_ddns_ip_change ? '1' : '0',
    notify_on_ddns_failure: notifyEventFlags.on_ddns_failure ? '1' : '0',
    notify_on_cert_expiry: notifyEventFlags.on_cert_expiry ? '1' : '0',
    notify_on_cert_renew_success: notifyEventFlags.on_cert_renew_success ? '1' : '0',
    notify_on_cert_renew_failure: notifyEventFlags.on_cert_renew_failure ? '1' : '0',
    notify_on_ip_frequent_access: notifyEventFlags.on_ip_frequent_access ? '1' : '0',
    notify_on_scan:notifyEventFlags.on_scan?'1':'0',
    notify_on_cc:notifyEventFlags.on_cc?'1':'0',
    notify_on_login_failure: notifyEventFlags.on_login_failure ? '1' : '0',
    notify_on_maintenance_failure:notifyEventFlags.on_maintenance_failure?'1':'0',
    notify_on_gateway_publication_failure: notifyEventFlags.on_gateway_publication_failure ? '1' : '0',
    notify_ip_frequent_threshold: String(notifyIPFrequentThreshold.value || 100),
    notify_ip_frequent_window_sec: String(notifyIPFrequentWindowSec.value || 60),
    notify_login_failure_threshold: String(notifyLoginFailureThreshold.value || DEFAULT_LOGIN_FAILURE_THRESHOLD),
    notify_login_failure_window_sec: String(notifyLoginFailureWindowSec.value || DEFAULT_LOGIN_FAILURE_WINDOW_SEC),
    ddns_check_interval_minutes: String(ddnsInterval.value),
    local_backup_enabled:String(localBackupEnabled.value),
    local_backup_keep:String(localBackupKeep.value??7),
    cert_renew_threshold_days: String(certThreshold.value),
    log_retention_days: String(logRetention.value),
    analytics_retention_days: String(analyticsRetention.value),
    analytics_exclude_private_ips: analyticsExcludePrivate.value ? 'true' : 'false',
    acme_email: acmeEmail.value.trim(),
  }
  if (notifyType.value === 'webhook' && notifyWebhook.provider === 'custom') {
    payload.notify_webhook_url = notifyWebhook.url.trim()
  }
  const zKid = zerosslEabKid.value.trim()
  if (zKid) {
    payload.zerossl_eab_kid = zKid
  }
  const zHmac = zerosslEabHmac.value.trim()
  if (zHmac) {
    payload.zerossl_eab_hmac_key = zHmac
  }
  const gKid = googleEabKid.value.trim()
  if (gKid) {
    payload.google_eab_kid = gKid
  }
  const gHmac = googleEabHmac.value.trim()
  if (gHmac) {
    payload.google_eab_hmac = gHmac
  }
  const sKid = sslcomEabKid.value.trim()
  if (sKid) {
    payload.sslcom_eab_kid = sKid
  }
  const sHmac = sslcomEabHmac.value.trim()
  if (sHmac) {
    payload.sslcom_eab_hmac = sHmac
  }
  const fKid = freesslEabKid.value.trim()
  if (fKid) {
    payload.freessl_eab_kid = fKid
  }
  const fHmac = freesslEabHmac.value.trim()
  if (fHmac) {
    payload.freessl_eab_hmac = fHmac
  }
  const fDir = freesslDirectoryUrl.value.trim().replace(/`/g, '')
  payload.freessl_directory_url = fDir
  const fAuto = freesslAutomationToken.value.trim()
  if (fAuto) {
    payload.freessl_automation_token = fAuto
  }
  payload.acme_dns_propagation_timeout_sec = String(acmeDnsPropagationTimeout.value || 180)
  payload.acme_dns_disable_auth_ns = acmeDnsDisableAuthNS.value ? '1' : '0'
  payload.acme_dns_ignore_propagation = acmeDnsIgnorePropagation.value ? '1' : '0'
  const aKid = actalisEabKid.value.trim()
  if (aKid) {
    payload.actalis_eab_kid = aKid
  }
  const aHmac = actalisEabHmac.value.trim()
  if (aHmac) {
    payload.actalis_eab_hmac = aHmac
  }
  const cDir = customAcmeDirectoryUrl.value.trim().replace(/`/g, '')
  payload.custom_acme_directory_url = cDir
  const cKid = customAcmeEabKid.value.trim()
  if (cKid) {
    payload.custom_acme_eab_kid = cKid
  }
  const cHmac = customAcmeEabHmac.value.trim()
  if (cHmac) {
    payload.custom_acme_eab_hmac = cHmac
  }
  return payload
}

function groupPayload(group:SettingsGroup):Record<string,string>{
  const belongs=(key:string)=>{
    if(group==='general')return ['theme','timezone','ddns_check_interval_minutes','local_backup_enabled','local_backup_keep'].includes(key)
    if(group==='notify')return key.startsWith('notify_')
    if(group==='logs')return key==='log_retention_days'||key.startsWith('analytics_')
    return key==='cert_renew_threshold_days'||/^(acme_|zerossl_|google_|sslcom_|freessl_|actalis_|custom_acme_)/.test(key)
  }
  return Object.fromEntries(Object.entries(buildSavePayload()).filter(([key])=>belongs(key)))
}
function captureBaseline(group:SettingsGroup){baseline.value={...baseline.value,[group]:groupPayload(group)}}
function discardCurrent(){
  if(!currentCanSave.value||saving.value)return
  if(settingsTab.value==='account'){resetAccountForm();return}
  const group=settingsTab.value as SettingsGroup
  applySettingsToForm(savedSettings.value,group)
  if(group==='general')setThemeMode(form.theme)
  captureBaseline(group)
}
async function loadAdminUsername() {
  const status = await api.authStatus()
  adminUsername.value = status.username ?? ''
  if(!status.username)throw new Error('读取管理员账户失败')
}

async function load() {
  loading.value = true
  pageError.value = ''
  try {
    savedSettings.value=await api.getSettings()
    applySettingsToForm(savedSettings.value)
    // Local theme remains the initial preview; server theme is changed only explicitly.
    form.theme=themeMode.value
    savedSettings.value={...savedSettings.value,theme:form.theme}
    for(const group of saveGroups)captureBaseline(group)
    initialized.value=true
    void loadCategory(settingsTab.value)
  } catch (error) {
    pageError.value = error instanceof Error ? error.message : '请检查 Fonu 服务是否正常运行'
  } finally {
    loading.value = false
  }
}

async function save(){
  if(saving.value||loading.value||!currentCanSave.value||!currentDirty.value)return
  if(settingsTab.value==='account'){await saveAccount();return}
  const group=settingsTab.value as SettingsGroup
  if(group==='acme'){
    const err=acmeEmail.value.trim()?validateAcmeEmailMessage(acmeEmail.value):''
    if(err){message.warning(err);return}
  }
  const draft=groupPayload(group),original=baseline.value[group]||{}
  const changes=Object.fromEntries(Object.entries(draft).filter(([key,value])=>value!==original[key]))
  if(!Object.keys(changes).length)return
  saving.value=true
  try{
    // Notify is a cohesive config; the API resolves unchanged secrets server-side.
    const saved=await api.saveSettings(group==='notify'?draft:changes)
    savedSettings.value=saved
    applySettingsToForm(saved,group)
    if(group==='general'){setThemeMode(form.theme);invalidateAppTimezoneCache()}
    captureBaseline(group)
    message.success('当前分类已保存')
  }catch(error){message.error(error instanceof Error?error.message:'保存失败')}
  finally{saving.value=false}
}

async function saveAccount(){
 if(saving.value||adminAccessSaving.value||!accountReady.value)return
 saving.value=true
 try{
  const result=await api.updateAccount({current_password:accountForm.current_password,...(usernameChanged.value?{new_username:accountForm.new_username.trim()}:{}),...(accountForm.new_password?{new_password:accountForm.new_password}:{})})
  adminUsername.value=result.username
  resetAccountForm()
  if(result.relogin){
   invalidateRouteAuth()
   message.success('密码已更新，请重新登录')
   initialized.value=false
   saving.value=false
   await router.replace({name:'login'})
  }else{setRouteAuthUsername(result.username);message.success('当前分类已保存')}
 }catch(error){message.error(error instanceof Error?error.message:'保存账户失败')}
 finally{saving.value=false}
}

function exportBackup() {
  if(exporting.value||restoring.value)return
  const key=ref(''),loadingKey=ref(false)
  let closed=false
  const clear=()=>{closed=true;key.value=''}
  async function reveal(){
    if(loadingKey.value||closed)return
    loadingKey.value=true
    try{const result=await api.getBackupKey();if(!closed)key.value=result.key}
    catch(e){if(!closed)message.error(e instanceof Error?e.message:'读取密钥失败')}
    finally{loadingKey.value=false}
  }
  function downloadKey(){
    if(!key.value||closed)return
    const url=URL.createObjectURL(new Blob([key.value],{type:'application/octet-stream'}))
    const link=document.createElement('a');link.href=url;link.download='.secret_key';document.body.appendChild(link);link.click();link.remove();window.setTimeout(()=>URL.revokeObjectURL(url),1000)
  }
  dialog.info({
    title:'导出配置',
    content:()=>h('div',{style:'display:grid;gap:12px'},[
      h('p','备份将包含数据库、证书、当前加密密钥和历史配置。恢复时自动读取备份内的密钥，无需打开终端。'),
      h('p',{class:'field-hint'},'加密密钥可另外保存，用于恢复缺少密钥的历史备份。密钥和备份均包含敏感信息，请妥善保管。'),
      key.value?h('div',{style:'display:grid;gap:8px'},[
        h(NInput,{value:key.value,readonly:true,type:'password',showPasswordOn:'click',inputProps:{autocomplete:'off','aria-label':'当前加密密钥'}}),
        h('div',{style:'display:flex;gap:8px;flex-wrap:wrap'},[
          h(NButton,{size:'small',onClick:downloadKey},()=> '下载 .secret_key'),
          h(NButton,{size:'small',onClick:async()=>{try{await navigator.clipboard.writeText(key.value);message.success('密钥已复制')}catch{message.warning('当前浏览器无法自动复制，请显示密钥后手动复制，或下载密钥文件')}}},()=> '复制密钥')
        ])
      ]):h(NButton,{size:'small',loading:loadingKey.value,onClick:reveal},()=> '查看并备份 .secret_key')
    ]),
    positiveText:'导出备份',negativeText:'取消',onClose:clear,onNegativeClick:clear,onPositiveClick:()=>{clear();void runExportBackup()}
  })
}
async function runExportBackup() {
  if(exporting.value||restoring.value)return
  exporting.value = true
  try {
    const warnings=await api.exportBackup()
    if(warnings>0)message.warning('备份已开始下载；'+warnings+' 项凭据无法解密，原始密文仍保留')
    else message.success('备份已开始下载')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '导出失败')
  } finally {
    exporting.value = false
  }
}

async function restoreLocal(name:string){
 if(restoring.value||exporting.value)return
 restoring.value=true;restorePhase.value='check'
 try{const result=await api.restoreLocalBackup(name);restoring.value=false;initialized.value=false;await router.push({name:'login',state:{restored:true,restoreIgnored:result.ignored||[]}})}
 catch(e){message.error(e instanceof Error?e.message:'恢复失败')}
 finally{restoring.value=false}
}
function restoreRequest({ file, onFinish, onError }: UploadCustomRequestOptions) {
  const raw = file.file
  if(restoring.value||exporting.value){onError();return}
  if (!raw) {
    message.error('请选择备份文件')
    onError()
    return
  }
  if(!/\.(tar\.gz|tgz)$/i.test(raw.name)||raw.size===0||raw.size>511*1024*1024){message.warning('请选择非空的 tar.gz / tgz 备份文件（最大 511 MiB）');onError();return}
  const originalKey=ref('')
  dialog.warning({
    title: '恢复配置',
    content: () => h('div', {style:'display:grid;gap:12px'}, [
      h('p', '文件：'+raw.name+'（'+(raw.size/1024/1024).toFixed(2)+' MiB）。将校验备份并覆盖当前数据库、证书和历史配置，完成后需要重新登录。'),
      h('div', [
        h('p', '原始加密密钥（可选）'),
        h(NInput, {value:originalKey.value, 'onUpdate:value':(v:string)=>{originalKey.value=v}, type:'password', maxlength:4096, placeholder:'旧应用的 .secret_key 或 session_secret', inputProps:{autocomplete:'off','aria-label':'原始加密密钥'}}),
        h('p', {class:'field-hint'}, '通常留空即可。旧备份缺少密钥或校验不匹配时填写导出时的原始密钥；请勿使用新安装生成的密钥。建议使用可信的本地连接。')
      ]),
      h(NAlert,{type:'info',bordered:false},()=> '匹配到原始密钥后，无法解密的个别凭据将自动忽略，恢复完成后列出需要重新配置的项目。')
    ]),
    positiveText: '恢复',
    negativeText: '取消',
    onNegativeClick: () => {
      originalKey.value='';onError()
    },
    onPositiveClick: () => {
      const key=originalKey.value.trim()
      originalKey.value=''
      void runRestore(raw, onFinish, onError, key)
    },
  })
}

async function runRestore(
  raw: File,
  onFinish: () => void,
  onError: () => void,
  originalKey = '',
) {
  restorePhase.value = 'upload'
  restorePercent.value = 0
  restoring.value = true
  try {
    const result=await api.restoreBackup(raw, (percent) => {
      restorePercent.value = percent
      if (percent >= 100) restorePhase.value = 'check'
    }, originalKey)
    onFinish()
    restoring.value = false
    initialized.value=false
    await router.push({ name: 'login', state: { restored: true, restoreIgnored:result.ignored||[] } })
  } catch (error) {
    message.error(error instanceof Error ? error.message : '恢复失败')
    onError()
    restoring.value = false
  }
}

function applySettingsTab(tab: unknown) {
  if (typeof tab === 'string' && SETTINGS_TAB_NAMES.has(tab)) {
    settingsTab.value = tab
  } else settingsTab.value='general'
}

let adminLoaded=false,adminLoading=false,disposed=false
async function loadCategory(tab:string){
 if(disposed||!initialized.value)return
 if(tab==='logs')void loadGeoDB()
 if(tab==='account'&&!adminAccessLoaded.value)void loadAdminAccess()
 if(tab==='account'&&!adminLoaded&&!adminLoading){
  adminLoading=true
  try{await loadAdminUsername();adminLoaded=true}
  catch(error){message.error(error instanceof Error?error.message:'读取管理员账户失败')}
  finally{adminLoading=false}
 }
}
watch(settingsTab,tab=>{void loadCategory(tab)})
watch(() => route.query.tab, applySettingsTab)
watch(() => [route.query.tab,route.query.section],applyNotifySection)
onBeforeRouteLeave(()=>{if(saving.value||restoring.value||geoProviderBusy.value||adminAccessSaving.value)return false;if(!initialized.value||(!anyDirty.value&&!providerDirty.value&&!githubProxyDirty.value))return true;return new Promise<boolean>(resolve=>dialog.warning({title:'离开系统设置？',content:'尚有未保存的设置，离开后将丢失草稿。',positiveText:'离开',negativeText:'继续编辑',onPositiveClick:()=>{if(dirtyGroups.value.general)setThemeMode(savedSettings.value.theme||'system');resolve(true)},onNegativeClick:()=>resolve(false),onClose:()=>resolve(false),onMaskClick:()=>resolve(false)}))})

onMounted(() => {
  applySettingsTab(route.query.tab)
  applyNotifySection()
  void load()
})
</script>

<style scoped src="./settingsWorkspace.css"/>
<style scoped>
.account-workspace{width:100%;min-width:0;container-type:inline-size;display:grid;gap:16px}.admin-access-actions{display:flex;justify-content:flex-end;gap:8px;flex-wrap:wrap;margin-top:12px}
.account-workspace{grid-template-columns:repeat(auto-fit,minmax(min(100%,480px),1fr));align-items:start}
.account-stack{display:grid;gap:16px;min-width:0;container-type:inline-size}
.account-workspace .settings-fields{margin:14px 0}
.account-fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;align-items:start;min-width:0}
.account-error{color:var(--fonu-error);font-size:12px;margin:8px 0 0}
@container(max-width:480px){.account-fields{grid-template-columns:minmax(0,1fr)}}
</style>
