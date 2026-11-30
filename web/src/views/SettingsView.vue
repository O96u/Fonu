<template>
  <PageHeader :title="'系统设置'" :description="'管理应用配置与运行环境'">
  </PageHeader>
  <LoadError v-if="pageError" :message="pageError" @retry="load" />
  <n-spin v-else :show="loading">
    <div class="settings-workspace">
      <nav class="settings-navigation" :style="{ '--settings-columns': categories.length }" :aria-label="'设置分类'">
        <button v-for="item in categories" :key="item.key" type="button" class="settings-nav-item" :class="{'is-active':settingsTab===item.key}" :aria-current="settingsTab===item.key?'page':undefined" :disabled="saving || restoring || changingUsername || changingPassword || geoProviderBusy" :data-testid="'settings-tab-'+item.key" @click="switchTab(item.key)">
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
          <div class="settings-field"><div class="settings-field__row"><span class="settings-field__label">自动本地备份</span><n-switch v-model:value="localBackupEnabled"/></div><p class="field-hint">开启并保存后，每 24 小时自动保存一份备份到本机。关闭后不删除已保存的备份。</p></div>
          <div v-if="localBackupEnabled" class="settings-field"><div class="settings-field__row"><span class="settings-field__label">自动备份保留数量 <FieldHelp title="自动备份保留数量" description="仅清理超出保留数量的自动备份，不删除手动备份。建议另外保留离线备份。"/></span><n-input-number v-model:value="localBackupKeep" :min="1" :max="30" class="settings-field__input"/></div><p class="field-hint">仅清理超出数量的自动备份，不影响手动备份。</p></div>

        </div>
      </FonuCard></div>
        <div v-else-if="settingsTab==='account'" class="account-workspace" data-testid="account-workspace">
          <FonuCard title="管理员账户" subtitle="管理登录身份">
            <div class="account-identity"><div class="account-avatar"><n-icon :component="ShieldCheckmarkOutline"/></div><div><strong>{{adminUsername || '—'}}</strong><small>管理员</small></div><n-button size="small" :disabled="!adminUsername || changingPassword || changingUsername" @click="openUsernameEditor">修改用户名</n-button></div>
            <p class="field-hint">修改用户名需要验证当前密码。</p>
            <div class="account-security-note"><n-icon :component="LockClosedOutline"/><div><strong>账户验证</strong><p class="field-hint">用户名及密码修改均由服务端验证当前密码；修改密码后需要重新登录。</p></div></div>
          </FonuCard>
          <FonuCard title="修改密码" subtitle="更新管理员登录凭据">
            <div class="account-password-form settings-fields">
              <div class="settings-field"><div class="settings-field__label">当前密码</div><n-input v-model:value="passwordForm.old_password" type="password" show-password-on="click" placeholder="输入当前密码" :input-props="{autocomplete:'current-password','aria-label':'当前密码'}"/></div>
              <div class="settings-field"><div class="settings-field__label">新密码 <FieldHelp title="新密码" description="建议使用足够长、独立且不与其他服务重复的密码，避免常见单词或个人信息。"/></div><n-input v-model:value="passwordForm.new_password" type="password" show-password-on="click" placeholder="输入新密码" :input-props="{autocomplete:'new-password','aria-label':'新密码'}"/><p class="field-hint">建议使用长且独立的密码或密码管理器生成的密码。</p></div>
              <div class="settings-field"><div class="settings-field__label">确认新密码</div><n-input v-model:value="passwordForm.confirm_password" type="password" show-password-on="click" placeholder="再次输入新密码" :status="passwordMismatch?'error':undefined" :input-props="{autocomplete:'new-password','aria-label':'确认新密码'}"/><p v-if="passwordMismatch" class="account-error" role="alert">两次输入的新密码不一致</p></div>
              <div class="account-actions"><n-button :disabled="changingPassword || changingUsername || !passwordDirty" @click="resetPasswordForm">清空</n-button><n-button type="primary" :loading="changingPassword" :disabled="!passwordReady || changingUsername || changingPassword" @click="changePassword">更新密码</n-button></div>
            </div>
          </FonuCard>
          <n-modal :show="showUsernameEditor" preset="card" title="修改用户名" :mask-closable="false" :closable="!changingUsername" :close-on-esc="!changingUsername" style="width:min(460px,calc(100vw - 24px))" @update:show="value=>{if(!value)closeUsernameEditor()}">
            <div class="settings-fields"><div class="settings-field"><div class="settings-field__label">新用户名</div><n-input v-model:value="usernameForm.new_username" placeholder="输入新用户名" :input-props="{autocomplete:'username','aria-label':'新用户名'}"/></div><div class="settings-field"><div class="settings-field__label">当前密码</div><n-input v-model:value="usernameForm.password" type="password" show-password-on="click" placeholder="验证当前密码" :input-props="{autocomplete:'current-password','aria-label':'验证当前密码'}"/></div></div>
            <template #footer><div class="account-actions"><n-button :disabled="changingUsername" @click="closeUsernameEditor">取消</n-button><n-button type="primary" :loading="changingUsername" :disabled="!usernameChanged || !usernameForm.password || changingUsername || changingPassword" @click="changeUsername">保存用户名</n-button></div></template>
          </n-modal>
        </div>
        <div v-else-if="settingsTab==='notify'" class="settings-grid settings-grid--single"><FonuCard title="通知" subtitle="告警通道与事件（仅可启用一种方式）">
        <div class="security-form notify-form"><div class="notify-channel">
          <div class="settings-field">
            <div class="settings-field__label">通知渠道</div><p class="field-hint">选择一种通知方式</p>
            <div class="notify-channel-grid">
              <button v-for="item in channelOptions" :key="item.key" type="button" class="notify-channel-choice" :class="{'is-active':selectedChannel===item.key}" :aria-pressed="selectedChannel===item.key" :data-testid="'notify-channel-'+item.key" @click="selectChannel(item.key)">
                <span class="notify-channel-icon" :style="{color:item.color}"><n-icon :component="item.icon" /></span><span>{{item.label}}</span>
              </button>
            </div>
          </div>
          <div class="form-switch-row"><div class="form-switch-row__text"><div class="form-switch-row__label">启用通知</div><div class="form-switch-row__hint">关闭后保留配置，不再推送告警</div></div><n-switch v-model:value="notifyEnabled" data-testid="notify-enabled" /></div>
          <div class="notify-config-panel">
          <h3>{{channelOptions.find(item=>item.key===selectedChannel)?.label}} 配置</h3>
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

          <div class="notify-test-row"><n-button :loading="notifyTesting" :disabled="!notifyEnabled" @click="testNotify">测试通知</n-button><p class="field-hint">使用当前表单发送测试消息，无需保存；正式事件仍按已保存的设置发送</p></div>
          </div></div><div class="notify-events" :class="{'notify-events-disabled':!notifyEnabled}">
            <div class="notify-events__title">告警事件</div>
            <div v-for="group in NOTIFY_EVENT_GROUPS" :key="group.title" class="notify-event-group">
              <div class="notify-event-group__title">{{ group.title }}</div>
              <div class="form-switch-list">
                <template v-for="event in group.events" :key="event.key">
                  <div class="form-switch-row">
                    <div class="form-switch-row__text">
                      <div class="form-switch-row__label">{{ event.label }}</div>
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


        </div>
      </FonuCard><NotifyHistory/></div>
        <div v-else-if="settingsTab==='acme'" class="settings-grid settings-grid--single"><FonuCard title="续签策略" subtitle="自动检查与续签">
            <div class="settings-fields">
              <div class="settings-field">
                <div class="settings-field__row">
                  <span class="settings-field__label">证书续签检查（天） <FieldHelp title="证书续签检查（天）" description="证书距离到期不足此天数时进入自动续签检查；不表示每隔此天数重新签发。"/></span>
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
              <span class="settings-field__label">日志保留天数 <FieldHelp title="日志保留天数" description="超过保留期的历史日志会被清理；较长保留期增加磁盘占用。WAF 日志单独在 WAF 防护设置。"/></span>
              <n-input-number v-model:value="logRetention" :min="1" :max="365" class="settings-field__input" />
            </div>
            <p class="field-hint">按天清理 SQLite 中的访问日志及已轮转的系统、FRP 日志归档；系统日志另受最多 10 份归档的限制。</p>
          </div></div></FonuCard><FonuCard title="访问统计" subtitle="SQLite 入库与仪表盘口径">
        <div class="settings-fields">
          <div class="settings-field">
            <div class="settings-field__row">
              <span class="settings-field__label">统计保留天数 <FieldHelp title="统计保留天数" description="控制历史统计数据的保留范围，与访问日志记录的保留期独立。"/></span>
              <n-input-number v-model:value="analyticsRetention" :min="1" :max="365" class="settings-field__input" />
            </div>
            <p class="field-hint">超过保留天数的访问统计记录将被自动清理（默认 30 天）。首页可选时间范围随此设置变化，与日志文件保留天数独立；延长保留时间不会恢复已删除的数据。</p>
          </div>
          <div class="form-switch-row">
            <div class="form-switch-row__text">
              <div class="form-switch-row__label">UV 排除内网 IP</div>
              <div class="form-switch-row__hint">独立 IP 统计不包含内网/本机地址</div>
            </div>
            <n-switch v-model:value="analyticsExcludePrivate" />
          </div>
          <p class="field-hint">旧版本访问日志仅用于历史查询和升级迁移；新访问事件直接批量写入 SQLite。</p>
        </div>
      </FonuCard>
      <FonuCard title="IP 数据" subtitle="管理访问统计与地域访问控制使用的 IP 数据">
        <div class="settings-fields">
          <div class="settings-field" data-testid="geo-provider">
            <div class="settings-field__label">IP 数据来源</div>
            <n-radio-group v-model:value="providerMode" :disabled="geoProviderBusy||!providerStatus">
              <n-radio value="builtin">内置 ip2region（默认）</n-radio>
              <n-radio value="custom">自定义 IP 数据服务</n-radio>
            </n-radio-group>
            <p class="field-hint">访问日志、地图统计和地域访问控制共用有效数据快照。网关请求不访问远程服务。</p>
            <template v-if="providerMode==='custom'">
              <n-input v-model:value="providerURL" :disabled="geoProviderBusy" placeholder="http://192.168.1.100:8080/regions" :input-props="{'aria-label':'IP 数据服务地址'}"/>
              <n-input v-model:value="providerToken" type="password" show-password-on="click" :disabled="geoProviderBusy||providerClearToken" :placeholder="providerStatus?.has_token?'已配置，留空保留原 Token':'认证 Token（可选）'"/>
              <n-switch v-if="providerStatus?.has_token" v-model:value="providerClearToken" :disabled="geoProviderBusy"/> <span v-if="providerStatus?.has_token" class="field-hint">清除现有 Token</span>
              <div class="settings-field__row"><span>请求超时（秒）</span><n-input-number v-model:value="providerTimeout" :min="5" :max="120" :disabled="geoProviderBusy"/></div>
              <div class="settings-field__row"><span>更新周期（小时）</span><n-input-number v-model:value="providerHours" :min="1" :max="168" :disabled="geoProviderBusy"/></div>
              <p class="field-hint">服务须提供 GET JSON 地域 CIDR 快照，包含 version 与 rows。仅使用可信服务，建议 HTTPS；不会发送访客 IP。<a href="https://github.com/O96u/Fonu/blob/v3/docs/ip-geolocation.md" target="_blank" rel="noopener noreferrer">接口说明</a></p>
            </template>
            <div style="display:flex;gap:8px;flex-wrap:wrap">
              <n-button v-if="providerMode==='custom'" size="small" :loading="providerTesting" :disabled="geoProviderBusy||!providerURL.trim()" @click="testProvider">测试连接</n-button>
              <n-button size="small" type="primary" :loading="providerSaving" :disabled="geoProviderBusy||!providerStatus||(providerMode==='custom'&&!providerURL.trim())" @click="saveProvider">保存并应用数据源</n-button>
              <n-button size="small" :loading="refreshingGeoDB" :disabled="geoProviderBusy||geoDB?.updating" @click="refreshGeoDB">立即更新当前数据</n-button>
            </div>
            <p v-if="providerTest" class="field-hint" aria-live="polite">{{ providerTest }}</p>
            <p v-if="providerStatus?.error" class="field-hint">{{providerStatus.error}}</p>
            <p v-if="providerStatus" class="field-hint">当前生效：{{providerStatus.mode==='custom'?'自定义服务':'内置 ip2region'}}<template v-if="providerStatus.version"> · 数据版本 {{providerStatus.version}}</template></p>
            <p v-else class="field-hint">{{geoDBError||'正在读取当前生效的数据源…'}}</p>
          </div>
          <div class="china-cidr-panel">
            <div class="settings-field__row china-cidr-panel__head"><span class="settings-field__label">数据能力</span></div>
            <div v-if="geoDB" class="geo-db-families">
              <div v-for="family in (['ipv4','ipv6'] as const)" :key="family" class="geo-db-family">
                <strong>{{family.toUpperCase()}}</strong>
                <StatusBadge :kind="geoDB[family]?.ready?'success':'warning'" :text="geoDB[family]?.ready?'已就绪':'未就绪'" />
                <p class="field-hint">{{geoDB[family]?.source==='remote'?'自定义服务':geoDB[family]?.source==='custom'?'历史本地库':'内置 ip2region'}} · {{geoDB[family]?.district?'区县字段可用':'无区县字段'}}</p>
                <p v-if="geoDB[family]?.ready" class="field-hint">国家 / 省 / 市 · {{geoDB[family]?.isp===false?'无运营商字段':'运营商字段可用'}}</p>
                <p v-if="geoDB[family]?.updated_at" class="field-hint">数据更新时间：{{formatDate(geoDB[family].updated_at)}}</p>
                <p v-if="geoDB[family]?.selection_error" class="field-hint">{{geoDB[family].selection_error}}</p>
              </div>
            </div>
            <p v-else class="field-hint">{{geoDBError||'正在读取数据状态…'}}</p>
            <p v-if="geoDBResult" class="field-hint" aria-live="polite">{{geoDBResult}}</p>
          </div>
          <details v-if="providerStatus?.mode!=='custom'">
            <summary>仅归属地查询 API（可选，不参与地域防护）</summary>
            <div class="settings-field">
              <n-radio-group :value="analyticsGeoRemote?'api':'local'" @update:value="analyticsGeoRemote=$event==='api'">
                <n-radio value="local">使用当前本地数据</n-radio><n-radio value="api">自定义批量查询</n-radio>
              </n-radio-group>
              <template v-if="analyticsGeoRemote">
                <n-input v-model:value="analyticsGeoRemoteURL" placeholder="http://192.168.1.100:8080/batch"/>
                <n-button size="small" :loading="geoTesting" :disabled="!analyticsGeoRemoteURL.trim()" @click="testGeoConnection">测试查询</n-button>
                <p v-if="geoTestResult" class="field-hint">{{geoTestResult}}</p>
                <div class="form-switch-row"><span>失败时回退本地</span><n-switch v-model:value="analyticsGeoFallback"/></div>
                <p class="field-hint">兼容 ip-api 批量接口，保存普通设置后生效。公网访客 IP 会发送到该服务。自定义地域数据源启用时不使用此查询选项。</p>
              </template>
            </div>
          </details>
          <div class="china-cidr-panel" data-testid="geo-policy-status">
            <div class="settings-field__row"><strong>当前生效地域规则</strong><n-button size="small" @click="loadGeoPolicy">刷新状态</n-button></div>
            <template v-if="geoPolicy?.state==='running'">
              <p class="field-hint">已发布版本 {{geoPolicy.revision}} · {{geoPolicy.region_policies||0}} 组独立网段规则</p>
              <p class="field-hint">IPv4 {{geoPolicy.region_cidrs_v4||0}} 个网段 · IPv6 {{geoPolicy.region_cidrs_v6||0}} 个网段</p>
              <p v-if="geoPolicy.published_at" class="field-hint">最近网关发布：{{formatDate(geoPolicy.published_at)}}</p>
            </template>
            <p v-else class="field-hint">尚未读取有效规则状态。</p>
            <p class="field-hint">内置库每 24 小时更新，自定义服务按配置周期更新。只有成功校验并发布的规则才会生效。</p>
            <router-link :to="{name:'security',query:{tab:'access'}}">配置全局地域策略</router-link>
          </div>
        </div>
      </FonuCard></div>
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
        <n-alert type="warning" :bordered="false" class="backup-warning">备份包含账号数据和敏感凭据，请妥善保管，不要上传到不受信任的服务。</n-alert><p class="field-hint data-note">恢复前会先确认。完成后会退出登录，请使用备份中的账号重新登录。</p>
      </FonuCard><LocalBackups :disabled="restoring||exporting" @restore="restoreLocal"/></div>
        <div v-else class="settings-grid settings-grid--single"><SettingsVersionCard /></div>
      </fieldset>
      <div v-if="currentCanSave" class="save-bar" data-testid="settings-save-bar">
        <div><strong>{{ currentDirty?'当前分类有未保存修改':'当前配置已保存' }}</strong><small>仅保存当前分类，其他分类草稿保持不变。</small></div>
        <div class="save-bar-actions"><n-button :disabled="!currentDirty || saving" @click="discardCurrent">取消修改</n-button><n-button type="primary" :loading="saving" :disabled="!currentDirty || saving || loading" @click="save">保存设置</n-button></div>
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
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import {
  NAlert,
  NButton,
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
  MailOutline, ChatbubbleEllipsesOutline, PaperPlaneOutline, SendOutline, NotificationsCircleOutline, LinkOutline, TerminalOutline,
  CheckmarkCircle,
  CloudUploadOutline,
  DesktopOutline,
  DownloadOutline,
  MoonOutline,
  SunnyOutline,
  SettingsOutline, ShieldCheckmarkOutline, NotificationsOutline, LockClosedOutline, StatsChartOutline, ServerOutline, InformationCircleOutline,
} from '@vicons/ionicons5'
import { api, type GeoDatabaseStatus, type GeoPolicyStatus, type GeoProviderStatus } from '../api/client'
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
import NotifyHistory from '../components/NotifyHistory.vue'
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
import { formatDate } from '../utils/format'

const message = useMessage()
const dialog = useDialog()
const router = useRouter()
const route = useRoute()

const categories = [
 {key:'general',label:'常规设置',icon:SettingsOutline,description:'界面外观、时区与自动任务'},
 {key:'account',label:'账户安全',icon:ShieldCheckmarkOutline,description:'管理员用户名与密码'},
 {key:'notify',label:'通知管理',icon:NotificationsOutline,description:'通知通道、告警事件与测试'},
 {key:'acme',label:'ACME 证书',icon:LockClosedOutline,description:'自动续签、DNS 验证及 CA 凭据'},
 {key:'logs',label:'数据管理',icon:StatsChartOutline,description:'数据保留、访问统计与 IP 数据'},
 {key:'backup',label:'备份与恢复',icon:ServerOutline,description:'系统配置导出与恢复'},
 {key:'version',label:'关于 Fonu',icon:InformationCircleOutline,description:'当前版本、发布说明与版本更新'},
] as const
type SettingsGroup='general'|'notify'|'acme'|'logs'
const saveGroups:SettingsGroup[]=['general','notify','acme','logs']
const SETTINGS_TAB_NAMES = new Set<string>(categories.map(c=>c.key))
const activeProvider=ref('')
const savedSettings=ref<Record<string,string>>({})
const baseline=ref<Partial<Record<SettingsGroup,Record<string,string>>>>({})
const initialized=ref(false)
const { setThemeMode, themeMode, themeAccent, setThemeAccent, isDark } = useTheme()
const saving = ref(false)
const loading = ref(false)
const pageError = ref('')
const changingPassword = ref(false)
const changingUsername = ref(false)
const adminUsername = ref('')
const usernameForm = reactive({ new_username: '', password: '' })
const showUsernameEditor=ref(false)
function openUsernameEditor(){usernameForm.new_username=adminUsername.value;usernameForm.password='';showUsernameEditor.value=true}
function closeUsernameEditor(){if(changingUsername.value)return;showUsernameEditor.value=false;usernameForm.new_username=adminUsername.value;usernameForm.password=''}
const usernameChanged = computed(
  () => usernameForm.new_username.trim() !== '' && usernameForm.new_username.trim() !== adminUsername.value,
)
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

const passwordForm = reactive({ old_password: '', new_password: '', confirm_password: '' })
const passwordMismatch=computed(()=>!!passwordForm.confirm_password&&passwordForm.new_password!==passwordForm.confirm_password)
const passwordDirty=computed(()=>!!(passwordForm.old_password||passwordForm.new_password||passwordForm.confirm_password))
const passwordReady=computed(()=>!!passwordForm.old_password&&!!passwordForm.new_password&&passwordForm.new_password===passwordForm.confirm_password)
function resetPasswordForm(){passwordForm.old_password='';passwordForm.new_password='';passwordForm.confirm_password=''}
const settingsTab = ref('general')
const categoryTitle=computed(()=>categories.find(c=>c.key===settingsTab.value)?.label || '关于 Fonu')
const categoryDescription=computed(()=>categories.find(c=>c.key===settingsTab.value)?.description || '版本信息与更新日志')
const currentCanSave=computed(()=>saveGroups.includes(settingsTab.value as SettingsGroup))
const dirtyGroups=computed<Record<string,boolean>>(()=>Object.fromEntries(saveGroups.map(group=>[group,initialized.value && JSON.stringify(groupPayload(group))!==JSON.stringify(baseline.value[group]) ])))
const currentDirty=computed(()=>Boolean(dirtyGroups.value[settingsTab.value]))
const anyDirty=computed(()=>Object.values(dirtyGroups.value).some(Boolean)||usernameChanged.value||!!usernameForm.password||!!passwordForm.old_password||!!passwordForm.new_password||!!passwordForm.confirm_password)
function switchTab(tab:string){if(saving.value||restoring.value||changingUsername.value||changingPassword.value||geoProviderBusy.value)return;settingsTab.value=tab;void router.replace({name:'settings',query:{tab}})}
const notifyType = ref<NotifyType>('')
const selectedNotifyType=ref<NotifyType>('webhook')
const notifyEnabled=computed({get:()=>Boolean(notifyType.value),set:(on:boolean)=>{notifyType.value=on?selectedNotifyType.value:''}})
const channelOptions=[
 {key:'wecom',label:'企业微信',icon:ChatbubbleEllipsesOutline,color:'#1484ef'},
 {key:'dingtalk',label:'钉钉',icon:SendOutline,color:'#1688ff'},
 {key:'feishu',label:'飞书',icon:PaperPlaneOutline,color:'#16a6a0'},
 {key:'telegram',label:'Telegram',icon:PaperPlaneOutline,color:'#229ed9'},
 {key:'bark',label:'Bark',icon:NotificationsCircleOutline,color:'#64748b'},
 {key:'ntfy',label:'ntfy',icon:TerminalOutline,color:'#30998c'},
 {key:'gotify',label:'Gotify',icon:NotificationsOutline,color:'#48a1c7'},
 {key:'email',label:'邮件 SMTP',icon:MailOutline,color:'var(--fonu-text-secondary)'},
 {key:'custom',label:'自定义 Webhook',icon:LinkOutline,color:'var(--fonu-text-secondary)'},
] as const
type ChannelKey=typeof channelOptions[number]['key']
const notifySignature=ref('')
const savedWebhookAppID=ref('')
const savedWebhookAPIBase=ref('')
const savedWebhookSigned=ref(false)

const notifyEventFlags = reactive<Record<string, boolean>>({
  on_ddns_ip_change: true,
  on_ddns_failure: true,
  on_cert_expiry: true,
  on_cert_renew_success: true,
  on_cert_renew_failure: true,
  on_ip_frequent_access: false,
  on_scan:false,
  on_cc:false,
  on_login_failure: false,
  on_gateway_publication_failure: true,
})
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
const analyticsGeoRemote = ref(false)
const analyticsGeoRemoteURL = ref('')
const analyticsGeoFallback = ref(true)
const geoDB = ref<GeoDatabaseStatus | null>(null)
const geoPolicy=ref<GeoPolicyStatus|null>(null)
async function loadGeoPolicy(){try{geoPolicy.value=await api.getGeoPolicyStatus()}catch{geoPolicy.value=null}}
const refreshingGeoDB = ref(false)
const geoDBError = ref('')
const geoDBResult = ref('')
const providerStatus=ref<GeoProviderStatus|null>(null)
const providerMode=ref<'builtin'|'custom'>('builtin')
const providerURL=ref('')
const providerToken=ref('')
const providerClearToken=ref(false)
const providerTimeout=ref(30)
const providerHours=ref(24)
const providerTesting=ref(false)
const providerSaving=ref(false)
const providerTest=ref('')
const geoProviderBusy=computed(()=>providerTesting.value||providerSaving.value||refreshingGeoDB.value)
function providerInput(){return {url:providerURL.value.trim(),token:providerToken.value,clear_token:providerClearToken.value,timeout_seconds:providerTimeout.value||30,update_hours:providerHours.value||24}}
function applyProvider(st:GeoProviderStatus){providerStatus.value=st;providerMode.value=st.mode;providerURL.value=st.url||'';providerTimeout.value=st.timeout_seconds;providerHours.value=st.update_hours;providerToken.value='';providerClearToken.value=false}
async function testProvider(){
 if(geoProviderBusy.value)return
 providerTesting.value=true;providerTest.value=''
 try{const st=await api.testGeoProvider(providerInput());providerTest.value='校验成功：IPv4 '+st.ipv4+' 段，IPv6 '+st.ipv6+' 段；区县 '+(st.district_v4||st.district_v6?'可用':'不可用')+'；未应用。'}
 catch(e){providerTest.value=e instanceof Error?e.message:'连接失败'}finally{providerTesting.value=false}
}
async function saveProvider(){
 if(geoProviderBusy.value)return
 providerSaving.value=true;providerTest.value=''
 try{applyProvider(await api.saveGeoProvider({mode:providerMode.value,...providerInput()}));await loadGeoDB();message.success('IP 数据源已应用')}
 catch(e){providerTest.value=e instanceof Error?e.message:'应用失败';message.error(providerTest.value)}
 finally{providerSaving.value=false}
}
async function loadGeoDB(){
  try{
    geoDB.value=await api.getGeoDatabase();applyProvider(await api.getGeoProvider());await loadGeoPolicy()
    geoDBError.value=''
  }catch(error){geoDBError.value=error instanceof Error?error.message:'读取数据库状态失败'}
}
async function refreshGeoDB(){
  if(geoProviderBusy.value)return
  refreshingGeoDB.value=true;geoDBResult.value=''
  try{
    if(providerStatus.value?.mode==='custom'){applyProvider(await api.refreshGeoProvider());await loadGeoDB();geoDBResult.value='自定义数据已更新并发布';message.success(geoDBResult.value);return}
    const result=await api.refreshGeoDatabase()
    geoDB.value=result.status;await loadGeoPolicy()
    const errors=[result.ipv4_error,result.ipv6_error].filter(Boolean)
    geoDBResult.value=errors.length?errors.join('；'):'内置数据已更新'
    if(errors.length)message.warning(geoDBResult.value);else message.success(geoDBResult.value)
  }catch(error){
    geoDBResult.value=error instanceof Error?error.message:'数据库更新失败'
    message.error(geoDBResult.value)
    await loadGeoDB()
  }finally{refreshingGeoDB.value=false}
}
const geoTesting = ref(false)
const geoTestResult = ref('')
watch(analyticsGeoRemoteURL,()=>{geoTestResult.value=''})
async function testGeoConnection(){
  if(geoTesting.value)return
  geoTesting.value=true
  geoTestResult.value=''
  try{
    const result=await api.testGeoAPI(analyticsGeoRemoteURL.value.trim())
    geoTestResult.value='IPv4：'+(result.ipv4||'未返回')+'；IPv6：'+(result.ipv6||'未返回')
    message.success('API 连接成功（未保存配置）')
  }catch(error){message.error(error instanceof Error?error.message:'连接失败')}
  finally{geoTesting.value=false}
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
  analyticsGeoRemote.value = settings.analytics_geo_mode === 'api'
  analyticsGeoFallback.value = settings.analytics_geo_remote_fallback !== 'false'
  analyticsGeoRemoteURL.value =
    settings.analytics_geo_remote_url ??
    'http://ip-api.com/batch?fields=status,country,regionName,city,query&lang=zh-CN'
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
    on_ddns_ip_change: notifyEventFlags.on_ddns_ip_change,
    on_ddns_failure: notifyEventFlags.on_ddns_failure,
    on_cert_expiry: notifyEventFlags.on_cert_expiry,
    on_cert_renew_success: notifyEventFlags.on_cert_renew_success,
    on_cert_renew_failure: notifyEventFlags.on_cert_renew_failure,
    on_ip_frequent_access: notifyEventFlags.on_ip_frequent_access,
    on_scan:notifyEventFlags.on_scan,
    on_cc:notifyEventFlags.on_cc,
    on_login_failure: notifyEventFlags.on_login_failure,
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
    notify_on_ddns_ip_change: notifyEventFlags.on_ddns_ip_change ? '1' : '0',
    notify_on_ddns_failure: notifyEventFlags.on_ddns_failure ? '1' : '0',
    notify_on_cert_expiry: notifyEventFlags.on_cert_expiry ? '1' : '0',
    notify_on_cert_renew_success: notifyEventFlags.on_cert_renew_success ? '1' : '0',
    notify_on_cert_renew_failure: notifyEventFlags.on_cert_renew_failure ? '1' : '0',
    notify_on_ip_frequent_access: notifyEventFlags.on_ip_frequent_access ? '1' : '0',
    notify_on_scan:notifyEventFlags.on_scan?'1':'0',
    notify_on_cc:notifyEventFlags.on_cc?'1':'0',
    notify_on_login_failure: notifyEventFlags.on_login_failure ? '1' : '0',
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
    analytics_geo_mode: analyticsGeoRemote.value ? 'api' : 'local',
    analytics_geo_remote_url: analyticsGeoRemoteURL.value.trim(),
    analytics_geo_remote_fallback: analyticsGeoFallback.value ? 'true' : 'false',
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
  const group=settingsTab.value as SettingsGroup
  applySettingsToForm(savedSettings.value,group)
  if(group==='general')setThemeMode(form.theme)
  captureBaseline(group)
}
async function loadAdminUsername() {
  const status = await api.authStatus()
  adminUsername.value = status.username ?? ''
  usernameForm.new_username = adminUsername.value
  usernameForm.password = ''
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

async function changeUsername() {
  if(changingUsername.value||changingPassword.value)return
  const newUsername = usernameForm.new_username.trim()
  if (!newUsername) {
    message.warning('请填写登录用户名')
    return
  }
  if (!usernameForm.password) {
    message.warning('修改用户名需填写当前密码')
    return
  }
  changingUsername.value = true
  try {
    await api.changeUsername(usernameForm.password, newUsername)
    adminUsername.value = newUsername
    usernameForm.new_username = newUsername
    usernameForm.password = ''
    showUsernameEditor.value=false
    message.success('用户名已更新')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '更新用户名失败')
  } finally {
    changingUsername.value = false
  }
}

async function changePassword() {
  if(changingUsername.value||changingPassword.value)return
  if (!passwordForm.old_password || !passwordForm.new_password) {
    message.warning('请填写当前密码和新密码')
    return
  }
  if (passwordForm.new_password !== passwordForm.confirm_password) {
    message.warning('两次输入的新密码不一致')
    return
  }
  changingPassword.value = true
  try {
    await api.changePassword(passwordForm.old_password, passwordForm.new_password)
    passwordForm.old_password = ''
    passwordForm.new_password = ''
    passwordForm.confirm_password = ''
    message.success('密码已更新，请重新登录')
    initialized.value=false
    await router.replace({ name: 'login' })
  } catch (error) {
    message.error(error instanceof Error ? error.message : '更新密码失败')
  } finally {
    changingPassword.value = false
  }
}

async function exportBackup() {
  if(exporting.value||restoring.value)return
  exporting.value = true
  try {
    await api.exportBackup()
    message.success('备份已开始下载')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '导出失败')
  } finally {
    exporting.value = false
  }
}

async function restoreLocal(name:string){
 if(restoring.value||exporting.value)return
 restoring.value=true;restorePhase.value='check'
 try{await api.restoreLocalBackup(name);restoring.value=false;initialized.value=false;await router.push({name:'login',state:{restored:true}})}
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
  dialog.warning({
    title: '恢复配置',
    content: '文件：'+raw.name+'（'+(raw.size/1024/1024).toFixed(2)+' MiB）。将校验备份并覆盖当前数据库、证书和历史配置，完成后需要重新登录。',
    positiveText: '恢复',
    negativeText: '取消',
    onNegativeClick: () => {
      onError()
    },
    onPositiveClick: () => {
      void runRestore(raw, onFinish, onError)
    },
  })
}

async function runRestore(
  raw: File,
  onFinish: () => void,
  onError: () => void,
) {
  restorePhase.value = 'upload'
  restorePercent.value = 0
  restoring.value = true
  try {
    await api.restoreBackup(raw, (percent) => {
      restorePercent.value = percent
      if (percent >= 100) restorePhase.value = 'check'
    })
    onFinish()
    restoring.value = false
    initialized.value=false
    await router.push({ name: 'login', state: { restored: true } })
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
 if(tab==='account'&&!adminLoaded&&!adminLoading){
  adminLoading=true
  try{await loadAdminUsername();adminLoaded=true}
  catch(error){message.error(error instanceof Error?error.message:'读取管理员账户失败')}
  finally{adminLoading=false}
 }
}
watch(settingsTab,tab=>{if(tab!=='account'){closeUsernameEditor();resetPasswordForm()}void loadCategory(tab)})
watch(() => route.query.tab, applySettingsTab)
onBeforeRouteLeave(()=>{if(saving.value||restoring.value||geoProviderBusy.value)return false;if(!initialized.value||!anyDirty.value)return true;return new Promise<boolean>(resolve=>dialog.warning({title:'离开系统设置？',content:'尚有未保存的设置，离开后将丢失草稿。',positiveText:'离开',negativeText:'继续编辑',onPositiveClick:()=>{if(dirtyGroups.value.general)setThemeMode(savedSettings.value.theme||'system');resolve(true)},onNegativeClick:()=>resolve(false),onClose:()=>resolve(false),onMaskClick:()=>resolve(false)}))})

onMounted(() => {
  applySettingsTab(route.query.tab)
  void load()
})
</script>

<style scoped src="./settingsWorkspace.css"/>
<style scoped>
.account-workspace{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.35fr);gap:14px;align-items:start;max-width:1080px;width:100%}
.account-identity{display:flex;align-items:center;gap:12px;flex-wrap:wrap;padding:8px 0 12px}.account-avatar{display:grid;place-items:center;width:42px;height:42px;border-radius:10px;background:var(--fonu-brand-soft);color:var(--fonu-brand-text);font-size:24px}.account-identity>div:nth-child(2){flex:1;min-width:0;display:grid;gap:3px;overflow-wrap:anywhere}.account-identity small{color:var(--fonu-text-secondary);font-size:12px}.account-security-note{display:flex;gap:10px;align-items:flex-start;border-top:1px solid var(--fonu-border);padding-top:14px;margin-top:16px}.account-security-note>.n-icon{font-size:18px;color:var(--fonu-brand-text)}.account-security-note strong{font-size:13px}.account-password-form{max-width:100%}.account-actions{display:flex;justify-content:flex-end;gap:8px;flex-wrap:wrap;padding-top:8px}.account-error{color:var(--fonu-error);font-size:12px;margin:0}
@media(max-width:900px){.account-workspace{grid-template-columns:minmax(0,1fr);max-width:620px}}
</style>
