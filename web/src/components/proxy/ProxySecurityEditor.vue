<template>
  <div class="security-section">
              <div class="security-header" v-if="section!=='waf'">
                <div class="security-header__row">
                  <div class="security-header__status">
                    <span class="security-header__status-label">已启用</span>
                    <div v-if="activeSecurityFeatures.length" class="security-header__tags">
                      <n-tag
                        v-for="tag in activeSecurityFeatures"
                        :key="tag"
                        size="small"
                        round
                        :bordered="false"
                      >
                        {{ tag }}
                      </n-tag>
                    </div>
                    <span v-else class="security-header__empty">暂无</span>
                  </div>
                  <n-button type="primary" size="tiny" class="security-header__preset" @click="emit('preset')">
                    <template #icon><n-icon :component="FlashOutline" :size="14" /></template>
                    一键推荐
                  </n-button>
                </div>
                <p class="security-header__note" v-if="section==='access'">
                  IP 策略依赖正确的客户端 IP。主动配置的白名单豁免地域限制、WAF 拦截和自动封禁；黑名单、认证及限流仍优先执行。
                </p>
              </div>

              <n-collapse :expanded-names="securityExpanded" @update:expanded-names="updateExpanded" class="security-collapse">
                <n-collapse-item title="Web 应用防火墙（WAF）" name="waf" v-if="section==='waf'">
                  <div class="security-panel">
                    <div class="security-option"><div class="security-option__text"><div class="security-option__label">防护模式 <FieldHelp title="防护模式" description="继承全局、关闭、仅检测或检测并拦截。关闭 WAF 不影响独立访问控制。"/></div><div class="security-option__hint">实际生效：{{wafModeLabel(resolveWAFMode(form.waf_mode,globalMode))}}</div></div><n-select class="waf-policy-select" aria-label="防护模式" :value="form.waf_mode" :options="wafOptions" @update:value="emit('patch',{waf_mode:$event as ProxySecurityDraft['waf_mode']})"/></div>
                    <div v-if="resolveWAFMode(form.waf_mode,globalMode)!=='off'" class="security-option"><div class="security-option__text"><div class="security-option__label">防护规则组 <FieldHelp title="防护规则组" description="定义检测等级、异常评分、请求体检测及攻击防护规则。"/></div><div v-if="activeProfile" class="security-option__hint">拦截 PL{{activeProfile.paranoia}} · 检测 PL{{activeProfile.detection_paranoia||activeProfile.paranoia}} · 入站阈值 {{activeProfile.inbound_threshold}} · 检测 {{formatBody(activeProfile.body_limit_kib)}} · {{activeProfile.overflow==='partial'?'部分检测':'超限拒绝（拦截模式）'}}{{activeProfile.http_policy?' · HTTP 策略兼容':''}}{{activeProfile.detect_only_rules?.length?' · '+activeProfile.detect_only_rules.length+' 条仅检测':''}}{{activeProfile.response_inspection?' · 响应检测（有限范围）':''}}</div></div><n-select class="waf-policy-select" aria-label="防护规则组" :value="form.waf_profile_id" :options="profileOptions" :loading="profilesLoading" @update:value="emit('patch',{waf_profile_id:$event as string})"/></div>
                    <div class="security-option"><div class="security-option__text"><div class="security-option__label">网关请求体大小上限 <FieldHelp title="网关请求体大小上限" description="独立于 WAF，限制整个请求体（包括文件与表单）。超限返回 413。可在反代服务的请求防护中修改。"/></div><div class="security-option__hint">在反代服务的请求防护中修改</div></div><span>{{formatGatewayLimit(form.max_body_mb||50)}}{{form.max_body_mb?'':'（默认）'}}</span></div><p v-if="profilesError" class="security-option__hint">{{profilesError}} <n-button text type="primary" @click="loadProfiles">重试</n-button></p>
                    <details v-if="resolveWAFMode(form.waf_mode,globalMode)!=='off'" class="waf-advanced" :open="advancedOpen" @toggle="onAdvancedToggle"><summary>高级兼容与误拦截处理 <small>{{form.waf_exceptions.length}} 条例外</small></summary><p class="security-option__hint">正常情况下无需配置。只有确认正常业务被误拦截，或上传受限时才调整。</p>
                    <div class="waf-event-suggestions"><strong>当前服务的应用兼容排查</strong><n-select size="small" v-model:value="compatApp" :options="compatApps" aria-label="选择应用兼容策略"/><p class="security-option__hint">{{compatHints[compatApp]}}</p><template v-if="compatApp==='media'||compatApp==='movie'">
                      <ProxyDraftInput v-model:value="compatPath" :label="compatApp==='media'?'已核实的 API 前缀':'已核实的接口路径'" :placeholder="compatApp==='media'?'/应用名/api/v1/业务模块（填写真实英文路径）':'精确接口路径，不含查询串'"/>
                      <ProxyDraftInput v-if="compatApp==='movie'" v-model:value="compatField" label="实际参数名" placeholder="已核实的参数名，不填参数值"/>
                      <n-button size="small" @click="addScopedDraft">{{compatApp==='media'?'生成路径仅检测草稿':'生成两条字段例外草稿'}}</n-button>
                    </template>
                    <n-button v-for="item in fieldTemplates" :key="item.id" size="small" :disabled="form.waf_exceptions.length>=16||!availableRule(item.id)" @click="appendException({exact:true,path:item.path,method:'POST',rule_id:String(item.id),variable:'ARGS',field:item.field})">{{item.id}} · {{item.field}}</n-button>
                    <p class="security-option__hint">仅生成当前服务的草稿。请核对实际业务，保存后生效。字段例外会跳过指定字段的对应规则检测。</p></div><n-form-item><template #label>大文件上传路径 <FieldHelp title="大文件上传路径" description="每行一个精确路径，禁止根路径和通配符。请求体上限及默认超限行为由规则组决定。仅指定 POST、PUT、PATCH 路径可在前缀检测后流式转发，后续内容未检测；原有请求大小限制继续生效。"/></template>
                      <ProxyDraftInput type="textarea" :rows="2" :value="form.waf_large_body_paths_text" @update:value="emit('patch',{waf_large_body_paths_text:$event})" placeholder="/api/upload"/>
                    </n-form-item>
                    <div class="security-option__hint">仅在需要时配置，超限后续内容不经 WAF 检测。</div>
                    <div class="waf-exception-head"><strong>规则例外（{{form.waf_exceptions.length}} / 16） <FieldHelp title="规则例外（Rule Exclusions）" description="精确到当前服务、请求方法、路径和规则 ID；优先选择检测变量及字段名，留空变量才排除整条规则。字段必须是实际名称，不是脱敏占位符。其余防护、访问控制及请求体限制继续生效。"/></strong><n-button size="small" :disabled="form.waf_exceptions.length>=16" @click="addException">添加例外</n-button></div><p v-if="!form.waf_exceptions.length" class="security-option__hint">暂无例外，正常情况下保持为空。</p><div v-if="eventRuleIds?.length" class="waf-event-suggestions"><p class="security-option__hint">来自所选事件的规则编号。先核对日志的命中变量、实际字段和真实业务路径；优先排除单个字段，其次指定变量，最后才考虑整条规则。脱敏路径不可直接作为例外；填写从可信应用核实的实际路径，并保留请求方法限制。930130 优先核查 REQUEST_FILENAME，911100 优先核查 REQUEST_METHOD。不会自动保存或关闭防护。</p><n-button v-for="id in eventRuleIds" :key="id" size="small" :disabled="form.waf_exceptions.length>=16||!eventDraft(id)" @click="useEventRule(id)">生成 {{id}} 草稿</n-button><p class="security-option__hint">仅当规则仍启用且命中方法、变量可确认时生成；路径或字段隐藏、目标不唯一时，请核实后手动添加。</p></div>
                    <div v-for="(entry,index) in form.waf_exceptions" :key="index" class="waf-exception-row">
                      <template v-if="entry.path.endsWith('/**') && entry.rule_id==='930130' && entry.method==='GET' && entry.variable==='REQUEST_FILENAME'">
                       <p class="security-option__hint" style="grid-column:1/-1;overflow-wrap:anywhere">GET · {{entry.path}} · 930130 仅检测。规则仍记录命中，计入检测分，不计入拦截分。请删除后重新添加以调整范围。</p>
                      </template>
                      <template v-else>
                      <n-form-item label="精确路径"><ProxyDraftInput :value="entry.path" label="例外路径" placeholder="/api/example" @update:value="patchException(index,'path',$event)"/></n-form-item>
                      <n-form-item label="请求方法"><n-select aria-label="例外请求方法" :value="entry.method||''" :options="exceptionMethods" @update:value="patchException(index,'method',$event)"/></n-form-item>
                      <n-form-item label="规则 ID"><n-select filterable aria-label="例外规则 ID" :value="entry.rule_id||null" :options="exceptionRuleOptions" placeholder="搜索规则 ID 或文件" @update:value="patchException(index,'rule_id',$event||'')"/></n-form-item>
                      <n-form-item label="排除变量"><n-select :value="entry.variable||''" :options="exceptionVariableOptions(entry.rule_id,entry.variable)" @update:value="changeExceptionVariable(index,$event)" aria-label="例外变量"/></n-form-item>
                      <n-form-item v-if="fieldVariables.includes(entry.variable||'')" :label="entry.exact?'字段名（必填）':'字段名（留空为整个变量）'"><ProxyDraftInput :value="entry.field||''" label="例外字段名" placeholder="实际字段名" @update:value="patchException(index,'field',$event)"/></n-form-item>
                      <p class="security-option__hint" style="grid-column:1/-1">范围：当前服务 · {{entry.method||'全部请求方法（范围较宽）'}} · {{entry.path||'待填写精确路径'}} · 规则 {{entry.rule_id||'待选择'}} · {{entry.variable||'整条规则（范围较宽）'}}{{entry.field?':'+entry.field:''}}。其他规则继续生效。</p>
                      </template>
                      <n-button size="small" type="error" quaternary @click="removeException(index)">删除</n-button>
                    </div>
                    </details>
                  </div>
                </n-collapse-item>
                <n-collapse-item title="IP 访问控制" name="ip" v-if="section==='access'">
                  <div class="security-panel">
                    <RegionPolicyEditor :value="form.region_policy" allow-inherit @update:value="emit('patch',{region_policy:$event})"/>

                    <div class="security-option">
                      <div class="security-option__text">
                        <div class="security-option__label">黑名单模式 <FieldHelp title="黑名单模式" description="支持 IP 与 CIDR，每行一个。黑名单优先于白名单及地域豁免。"/></div>
                        <div class="security-option__hint">拒绝指定 IP</div>
                      </div>
                      <n-switch :value="form.ip_blacklist_mode" @update:value="emit('patch', { ip_blacklist_mode: Boolean($event) })" size="small" />
                    </div>
                    <div v-if="form.ip_blacklist_mode" class="security-panel__fields">
                      <n-form-item label="IP 黑名单">
                        <ProxyDraftInput
                          :value="form.ip_blacklist_text" @update:value="emit('patch', { ip_blacklist_text: $event })"
                          type="textarea"
                          :rows="2"
                          placeholder="每行一个 IP 或 CIDR"
                        />
                      </n-form-item>
                    </div>

                    <div class="security-option">
                      <div class="security-option__text">
                        <div class="security-option__label">仅允许白名单访问 <FieldHelp title="仅允许白名单访问" description="开启后仅允许本服务名单中的 IP 或 CIDR；全局白名单不扩大服务的访问资格。关闭时名单仍提供地域及 WAF 豁免。黑名单始终优先。"/></div>
                        <div class="security-option__hint">仅允许指定 IP</div>
                      </div>
                      <n-switch :value="form.ip_whitelist_mode" @update:value="emit('patch', { ip_whitelist_mode: Boolean($event) })" size="small" />
                    </div>
                    <div class="security-panel__fields">
                      <n-form-item><template #label>IP 白名单 <FieldHelp title="IP 白名单" description="仅匹配已验证的客户端 IP。主动配置的名单豁免地域及 WAF 拦截，系统内置私网地域豁免不会自动豁免 WAF。请避免信任整段公网、共享 NAT 网关或 CDN 出口。"/></template>
                        <ProxyDraftInput
                          label="IP 白名单" :value="form.ip_whitelist_text" @update:value="emit('patch', { ip_whitelist_text: $event })"
                          type="textarea"
                          :rows="2"
                          placeholder="每行一个 IP 或 CIDR"
                        />
                      </n-form-item>
                      <n-form-item label="白名单 WAF 处理"><n-select :value="form.ip_whitelist_waf" :options="[{label:'继承全局',value:'inherit'},{label:'仅检测，不拦截',value:'detect'},{label:'完全跳过检测',value:'off'}]" @update:value="emit('patch',{ip_whitelist_waf:$event as ProxySecurityDraft['ip_whitelist_waf']})"/></n-form-item>
                      <p class="security-option__hint">服务名单命中时使用本服务处理方式；仅命中全局名单时使用全局方式。WAF 关闭时不会因名单重新开启检测。仅检测保留规则命中，内部仍可能评分；不执行评分阻断或自动封禁。</p>
                      <p v-if="form.ip_whitelist_text.trim()" class="security-option__hint">注意：NAT 回流可能把多个客户端映射为路由器 IP；只有确认公网请求不会共享该 IP 时才加入名单。完全跳过不会产生 WAF 日志。</p>
                    </div>
                  </div>
                </n-collapse-item>

                <n-collapse-item title="访问认证" name="auth" v-if="section==='access'">
                  <div class="security-panel">
                  <div class="security-option">
                    <div class="security-option__text">
                      <div class="security-option__label">Basic Auth <FieldHelp title="Basic Auth" description="凭据仅用于当前独立规则，不与其他服务共享。"/></div>
                      <div class="security-option__hint">浏览器弹窗认证</div>
                    </div>
                    <n-switch :value="form.basic_auth_enabled" @update:value="emit('patch', { basic_auth_enabled: Boolean($event) })" size="small" />
                  </div>
                  <div v-if="form.basic_auth_enabled" class="security-fields-grid">
                    <n-form-item label="用户名">
                      <ProxyDraftInput label="代理认证用户名" autocomplete="off" :value="form.basic_auth_username" @update:value="emit('patch', { basic_auth_username: $event })" placeholder="用户名" />
                    </n-form-item>
                    <n-form-item>
                      <template #label>
                        <span class="proxy-secret-label">
                          密码
                          <n-tag
                            v-if="hasPassword"
                            size="small"
                            type="success"
                            :bordered="false"
                          >
                            {{ CONFIGURED_SECRET_TAG }}
                          </n-tag>
                        </span>
                      </template>
                      <ProxyDraftInput
                        :value="form.basic_auth_password" @update:value="emit('patch', { basic_auth_password: $event })"
                        type="password"
                        label="认证密码" autocomplete="new-password"
                        :placeholder="
                          hasPassword
                            ? CONFIGURED_SECRET_PLACEHOLDER
                            : '至少 8 位'
                        "
                      />
                    </n-form-item>
                  </div>
                  </div>
                </n-collapse-item>

                <n-collapse-item title="流量控制" name="traffic" v-if="section==='access'">
                  <div class="security-panel">
                  <n-form-item label="高频访问提醒">
                    <n-select :value="form.frequent_access_threshold===0?'inherit':form.frequent_access_threshold===-1?'off':'custom'" :options="[{label:'继承全局',value:'inherit'},{label:'关闭此服务提醒',value:'off'},{label:'自定义阈值',value:'custom'}]" @update:value="emit('patch',{frequent_access_threshold:$event==='inherit'?0:$event==='off'?-1:300})" />
                  </n-form-item>
                  <n-form-item v-if="form.frequent_access_threshold>0" label="统计窗口内单 IP 请求次数">
                    <n-input-number :value="form.frequent_access_threshold" :min="10" :max="10000" @update:value="emit('patch',{frequent_access_threshold:$event??300})" />
                  </n-form-item>
                  <div class="security-hint">沿用全局提醒开关及统计窗口；自定义时仅统计当前服务。关闭仅影响高频访问提醒，不改变 WAF、扫描、CC、限流或封禁。</div>
                  <div class="security-option">
                    <div class="security-option__text">
                      <div class="security-option__label">请求限流 <FieldHelp title="请求限流" description="按客户端 IP 限制平均请求速率及突发请求。限流独立于 WAF。"/></div>
                      <div class="security-option__hint">超限返回 429</div>
                    </div>
                    <n-switch :value="form.rate_limit_enabled" @update:value="emit('patch', { rate_limit_enabled: Boolean($event) })" size="small" />
                  </div>
                  <div v-if="form.rate_limit_enabled" class="security-fields-grid">
                    <n-form-item><template #label>每秒请求数 <FieldHelp title="每秒请求数" description="每客户端 IP 的平均请求速率。限流独立于 WAF，即使仅检测也可能拒绝请求。"/></template>
                      <n-input-number :value="form.rate_limit_rate" @update:value="emit('patch', { rate_limit_rate: $event ?? 0 })" :min="1" :max="10000" class="w-full" />
                    </n-form-item>
                    <n-form-item label="突发上限">
                      <n-input-number :value="form.rate_limit_burst" @update:value="emit('patch', { rate_limit_burst: $event ?? 0 })" :min="1" :max="100000" class="w-full" />
                    </n-form-item>
                  </div>

                  <div class="security-option">
                    <div class="security-option__text">
                      <div class="security-option__label">连接数限制 <FieldHelp title="连接数限制" description="按客户端 IP 限制并发请求，与 WAF 模式独立。"/></div>
                      <div class="security-option__hint">限制每 IP 并发</div>
                    </div>
                    <n-switch :value="form.conn_limit_enabled" @update:value="emit('patch', { conn_limit_enabled: Boolean($event) })" size="small" />
                  </div>
                  <div v-if="form.conn_limit_enabled" class="security-panel__fields">
                    <n-form-item><template #label>最大连接数 <FieldHelp title="最大连接数" description="每客户端 IP 的并发请求限制，与 WAF 模式独立。"/></template>
                      <n-input-number :value="form.conn_limit_max" @update:value="emit('patch', { conn_limit_max: $event ?? 0 })" :min="1" :max="10000" class="conn-limit-input" />
                    </n-form-item>
                  </div>
                  </div>
                </n-collapse-item>

                <n-collapse-item title="上游代理设置" name="advanced" v-if="section==='proxy'">
                  <div class="security-panel">
                  <div class="security-option">
                    <div class="security-option__text">
                      <div class="security-option__label">忽略后端 TLS 证书 <FieldHelp title="忽略后端 TLS 证书" description="默认验证上游 TLS 证书。仅在明确接受自签证书或中间人攻击风险时启用。"/></div>
                      <div class="security-option__hint">关闭上游证书验证（有风险）</div>
                    </div>
                    <n-switch :value="form.proxy_ssl_verify_off" @update:value="emit('patch', { proxy_ssl_verify_off: Boolean($event) })" size="small" />
                  </div>
                  <div class="security-option">
                    <div class="security-option__text">
                      <div class="security-option__label">使用目标 Host 头 <FieldHelp title="使用目标 Host 头" description="1Panel、LitePan 等校验来源的应用可能因此拒绝请求。"/></div>
                      <div class="security-option__hint">将 Host 改为上游地址</div>
                    </div>
                    <n-switch :value="form.proxy_host_upstream" @update:value="emit('patch', { proxy_host_upstream: Boolean($event) })" size="small" />
                  </div>
                  <div class="security-option"><div class="security-option__text"><div class="security-option__label">仅 TLS 1.3 <FieldHelp title="仅 TLS 1.3" description="启用时只允许 TLS 1.3；关闭时兼容 TLS 1.2。"/></div><div class="security-option__hint">旧客户端可能无法连接</div></div><n-switch :value="form.tls_min_13_only" :disabled="!form.https_enabled" @update:value="emit('patch',{tls_min_13_only:$event})" size="small"/></div>
                  </div>
                </n-collapse-item>
                <n-collapse-item title="请求防护" name="request" v-if="section==='proxy'">
                  <div class="security-panel">
                    <div class="security-option"><div class="security-option__text"><div class="security-option__label">敏感路径保护 <FieldHelp title="敏感路径保护" description="保护 .env、.git、.svn 等敏感路径，不影响 .well-known。"/></div><div class="security-option__hint">阻止访问敏感路径</div></div><n-switch :value="form.block_sensitive_paths" @update:value="emit('patch',{block_sensitive_paths:$event})" size="small"/></div>
                    <n-form-item label="允许的 HTTP 请求方法（留空不限制）"><n-select multiple clearable :value="form.allowed_methods" :options="methodOptions" @update:value="emit('patch',{allowed_methods:$event})" placeholder="默认允许所有方法"/></n-form-item>
                    <div class="security-option__hint">WebDAV、API 等服务需要额外方法，请勿盲目限制。</div>
                    <div class="security-option"><div class="security-option__text"><div class="security-option__label">网关请求体大小上限 <FieldHelp title="网关请求体大小上限" description="独立于 WAF，限制整个请求体（含文件及表单附加数据）。0 使用默认 50 MB，最大 1024 GB。这里 1 GB = 1024 MB，1 MB = 1024 × 1024 字节；切换单位不改变限制。"/></div><div class="security-option__hint">0 使用默认 50 MB，超限返回 HTTP 413</div></div><div class="gateway-limit-control" data-testid="gateway-body-limit"><n-input-number :value="gatewayLimitValue" :min="0" :max="gatewayUnit==='GB'?1024:1048576" :precision="gatewayUnit==='GB'?10:0" :step="1" @update:value="updateGatewayLimit"/><n-select v-model:value="gatewayUnit" :options="[{label:'MB',value:'MB'},{label:'GB',value:'GB'}]" aria-label="网关请求体单位"/></div></div>
                  </div>
                </n-collapse-item>
                <n-collapse-item title="安全响应头" name="headers" v-if="section==='proxy'">
                  <div class="security-panel">
                    <div class="security-option"><div class="security-option__text"><div class="security-option__label">基础安全响应头 <FieldHelp title="基础安全响应头" description="设置 X-Content-Type-Options、Referrer-Policy，不强制 HTTPS。"/></div><div class="security-option__hint">增加基础响应头</div></div><n-switch :value="form.safe_headers" @update:value="emit('patch',{safe_headers:$event})" size="small"/></div>
                    <div class="security-option"><div class="security-option__text"><div class="security-option__label">严格 HTTPS 与嵌入保护 <FieldHelp title="严格 HTTPS 与嵌入保护" description="兼容旧版安全响应头：HSTS（含子域名）、X-Frame-Options。按需开启。"/></div><div class="security-option__hint">可能影响 HTTP 子域名及嵌入页面</div></div><n-switch :value="form.security_headers" @update:value="emit('patch',{security_headers:$event})" size="small" :disabled="!form.https_enabled"/></div>
                  </div>
                </n-collapse-item>
              </n-collapse>
              </div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api } from '../../api/client'
import type { WAFProfileState } from '../../api/types'
import { NButton,NIcon,NTag,NCollapse,NCollapseItem,NSwitch,NFormItem,NInputNumber,NSelect,useMessage } from 'naive-ui'
import {safeEventPath,safeEventField,eventFieldVariables} from '../../composables/proxy/wafEventDraft'
import ProxyDraftInput from './ProxyDraftInput.vue'
import FieldHelp from '../FieldHelp.vue'
import RegionPolicyEditor from '../RegionPolicyEditor.vue'
import { FlashOutline } from '@vicons/ionicons5'
import { CONFIGURED_SECRET_PLACEHOLDER, CONFIGURED_SECRET_TAG } from '../../constants/secretField'
import {resolveWAFMode,wafModeLabel,type ProxySecurityDraft} from '../../composables/proxy/securityDraft'
const props=defineProps<{
  form: ProxySecurityDraft & { https_enabled: boolean }
  activeSecurityFeatures: string[]
  securityExpanded: string[]
  hasPassword: boolean
  section:'proxy'|'access'|'waf'
  globalMode?:string
  eventRuleIds?:number[]
  eventTargets?:Record<string,{variable:string;field:string}>
  eventPath?:string
   eventMethod?:string
}>()
const emit = defineEmits<{
  patch: [value: Partial<ProxySecurityDraft>]
  'update:securityExpanded': [value: string[]]
  preset: []
}>()
const gatewayUnit=ref<'MB'|'GB'>(props.form.max_body_mb>=1024&&props.form.max_body_mb%1024===0?'GB':'MB')
const gatewayLimitValue=computed(()=>props.form.max_body_mb/(gatewayUnit.value==='GB'?1024:1))
function updateGatewayLimit(value:number|null){
 if(value===null||!Number.isFinite(value))return
 const mb=Math.round(value*(gatewayUnit.value==='GB'?1024:1))
 if(mb>=0&&mb<=1048576)emit('patch',{max_body_mb:mb})
}
function formatGatewayLimit(mb:number){return mb>=1024&&mb%1024===0?mb/1024+' GB':mb+' MB'}
const message=useMessage()
const advancedOpen=ref(!!props.eventRuleIds?.length||props.form.waf_exceptions.length>0||!!props.form.waf_large_body_paths_text.trim())
watch(()=>props.eventRuleIds,ids=>{if(ids?.length)advancedOpen.value=true})
const exceptionRuleOptions=computed(()=>{const options=(profiles.value?.files||[]).filter(f=>!f.locked&&!activeProfile.value?.disabled_files?.includes(f.name)).flatMap(f=>(f.rule_ids||[]).filter(id=>!f.rules?.find(r=>r.id===id)?.control).map(id=>{const rule=f.rules?.find(r=>r.id===id);return {label:`${id} · ${rule?.message||f.name}${rule?.paranoia?' · PL'+rule.paranoia:''}`,value:String(id)}}));for(const e of props.form.waf_exceptions){if(e.rule_id&&!options.some(o=>o.value===e.rule_id))options.push({label:`${e.rule_id} · 待核实`,value:e.rule_id})}return options})
const exceptionMethods=[{label:'全部方法（范围较宽）',value:''},...['GET','HEAD','POST','PUT','PATCH','DELETE','OPTIONS','PROPFIND','PROPPATCH','MKCOL','COPY','MOVE','LOCK','UNLOCK'].map(value=>({label:value,value}))]
function eventDraft(id:number){
 if(!profiles.value||!activeProfile.value)return null
 const file=profiles.value.files.find(f=>!f.locked&&f.active&&!activeProfile.value?.disabled_files?.includes(f.name)&&f.rule_ids?.includes(id))
 if(!file||file.rules?.find(r=>r.id===id)?.control)return null
 const method=exceptionMethods.find(option=>option.value&&option.value===props.eventMethod)?.value
 const target=props.eventTargets?.[String(id)]
 const variable=target?.variable
 if(!method||!variable||!exceptionVariableOptions(String(id)).some(o=>o.value===variable))return null
 const path=safeEventPath(props.eventPath),field=safeEventField(variable,target.field)
 if(!path||!field)return null
 return {path,method,rule_id:String(id),variable,field,exact:true}
}
function appendException(entry:{exact?:boolean;path:string;method?:string;rule_id:string;variable?:string;field?:string}){
 if(props.form.waf_exceptions.length>=16)return
 const key=(e:typeof entry)=>JSON.stringify([e.path.trim(),e.method||'',e.rule_id,e.variable||'',e.field?.trim()||''])
 if(props.form.waf_exceptions.some(e=>key(e)===key(entry))){message.warning('已存在相同例外或草稿，请先核实现有配置');return}
 emit('patch',{waf_exceptions:[...props.form.waf_exceptions,entry]})
}
function useEventRule(id:number){
 const entry=eventDraft(id)
 if(!entry){message.warning('无法确认命中方法、变量或规则状态，请手动核实后添加例外');return}
 appendException(entry)
}
const compatApp=ref(props.eventRuleIds?.includes(930120)?'movie':props.eventRuleIds?.includes(932260)?'comment':props.eventPath==='/api/send'?'analytics':'media')
const compatPath=ref(''),compatField=ref('')
watch(compatApp,()=>{compatPath.value='';compatField.value=''})
const compatApps=[{label:'fnOS / 飞牛影视 / 飞牛音乐',value:'media'},{label:'MoviePilot',value:'movie'},{label:'Umami',value:'analytics'},{label:'Twikoo',value:'comment'},{label:'WebDAV / Nextcloud',value:'webdav'},{label:'Vaultwarden / REST API',value:'rest'},{label:'图床 / 文件上传',value:'upload'}]
const compatHints:Record<string,string>={
 media:'仅适用于已确认误报的 GET 接口。填入至少三级、含 /api/ 的前缀。下级无点号的常规路径命中 930130 只记录，单独命中将放行。请尽量缩小范围。',
 movie:'核实 GET 请求中同时触发 930120 和 931100 的同一个参数。每条可能计 5 分，单独处理一条仍可能被拦截。只在业务已校验目标地址及文件范围后使用。',
 analytics:'核对统计上报和查询接口中的实际 URL、path 或 JSON 字段；不要放行整个 /api/send。',
 comment:'核对评论 API 中真正触发规则的文本字段；保留 SQL 注入及 XSS 检测。',
 webdav:'使用独立 WebDAV 规则组兼容扩展方法、内容类型和请求头；仅为明确的上传路径配置超限处理。',
 rest:'若 GET 命中 931100，请先核实实际 URL 参数和服务端用途，保留其他字段检测。仅在 911100 命中时排查方法限制。',
 upload:'为独立规则组选择合适的请求体检测上限，或明确配置精确上传路径。不要整体关闭请求体检查。'
}
const fieldTemplates=computed(()=>compatApp.value==='analytics'?[
 {id:932235,path:'/api/send',field:'json.payload.url'},
 {id:931100,path:'/api/send',field:'json.payload.referrer'}
]:compatApp.value==='comment'?[{id:932260,path:'/',field:'json.url'}]:[])
function availableRule(id:number){return exceptionRuleOptions.value.some(o=>o.value===String(id))}
function addScopedDraft(){
 const media=compatApp.value==='media'
 const path=compatPath.value.trim(),field=compatField.value.trim()
 if(!/^[/][A-Za-z0-9_./-]{1,255}$/.test(path)||path.includes('//')||path.split('/').some(p=>p==='.'||p==='..')){
  message.warning('请填写有效的真实业务路径，不含查询、编码或通配符');return
 }
 if(media){
  if(!availableRule(930130)||activeProfile.value?.detect_only_rules?.includes(930130)){message.warning('请使用启用 930130 且未将其设为规则组仅检测的策略');return}
  if(!path.includes('/api/')||path.split('/').length<4||path.endsWith('/')||path.includes('/.')||path.length>253){message.warning('请输入至少三级、包含 /api/ 的业务前缀，末尾不加斜杠');return}
  if(props.form.waf_exceptions.length>=16){message.warning('当前服务例外已满');return}
  appendException({path:path+'/**',method:'GET',rule_id:'930130',variable:'REQUEST_FILENAME'})
  return
 }
 if(!/^[A-Za-z0-9_.$-]{1,64}$/.test(field)){message.warning('需要已核实的真实参数名');return}
 const ids=[930120,931100]
 if(!ids.every(availableRule)){message.warning('请核对两条规则是否已启用');return}
 const old=props.form.waf_exceptions
 const entries=ids.map(id=>({exact:true,path,method:'GET',rule_id:String(id),variable:'ARGS',field}))
  .filter(e=>!old.some(o=>o.rule_id===e.rule_id&&o.path.trim()===path&&o.method==='GET'&&o.variable==='ARGS'&&o.field?.trim()===field))
 if(!entries.length||old.length+entries.length>16){message.warning('已有相同草稿或剩余例外名额不足');return}
 emit('patch',{waf_exceptions:[...old,...entries]})
}
function onAdvancedToggle(event:Event){advancedOpen.value=(event.target as HTMLDetailsElement).open}
const profiles=ref<WAFProfileState|null>(null),profilesLoading=ref(false),profilesError=ref('')
function addException(){if(props.form.waf_exceptions.length<16)emit('patch',{waf_exceptions:[...props.form.waf_exceptions,{path:'',rule_id:''}]})}
const fieldVariables=eventFieldVariables
const exceptionVariables=[{label:'整条规则（范围较宽）',value:''},...fieldVariables.map(value=>({label:value,value})),...['ARGS_NAMES','REQUEST_COOKIES_NAMES','REQUEST_HEADERS_NAMES','REQUEST_BODY','REQUEST_URI','REQUEST_FILENAME','REQUEST_METHOD'].map(value=>({label:value,value}))]
function exceptionVariableOptions(id:string,selected?:string){
 const rule=profiles.value?.files.flatMap(f=>f.rules||[]).find(r=>String(r.id)===id)
 const options=exceptionVariables.filter(o=>!o.value||!rule?.targets?.length||rule.targets.includes(o.value))
 if(selected&&!options.some(o=>o.value===selected))options.push({label:selected+' · 待核实',value:selected})
 return options
}
function changeExceptionVariable(index:number,variable:string){emit('patch',{waf_exceptions:props.form.waf_exceptions.map((e,i)=>i===index?{...e,variable,field:''}:e)})}
function patchException(index:number,key:'path'|'rule_id'|'field'|'method',value:string){emit('patch',{waf_exceptions:props.form.waf_exceptions.map((e,i)=>i===index?{...e,[key]:value,...(key==='rule_id'?{variable:'',field:''}:{})}:e)})}
function removeException(index:number){emit('patch',{waf_exceptions:props.form.waf_exceptions.filter((_,i)=>i!==index)})}
const activeProfile=computed(()=>profiles.value?.config.profiles.find(p=>p.id===(props.form.waf_profile_id||profiles.value?.config.default_id)))
const profileOptions=computed(()=>{
 const options=[{label:'继承全局规则组',value:''},...(profiles.value?.config.profiles||[]).map(p=>({label:p.name,value:p.id}))]
 if(props.form.waf_profile_id&&!options.some(o=>o.value===props.form.waf_profile_id))options.push({label:props.form.waf_profile_id+'（当前绑定）',value:props.form.waf_profile_id})
 return options
})
async function loadProfiles(){
 if(profilesLoading.value)return
 profilesLoading.value=true;profilesError.value=''
 try{const result=await api.getWAFProfiles();if(!result?.config?.profiles)throw Error('规则组数据不可用');profiles.value=result}catch(e){profilesError.value=e instanceof Error?e.message:'读取规则组失败'}finally{profilesLoading.value=false}
}
onMounted(()=>{if(props.section==='waf')void loadProfiles()})
watch(()=>props.section,section=>{if(section==='waf'&&!profiles.value)void loadProfiles()})
function formatBody(k:number){return k>=1024?Number((k/1024).toFixed(3))+' MiB':k+' KiB'}
const wafOptions=[{label:'继承全局',value:'inherit'},{label:'关闭',value:'off'},{label:'仅检测',value:'detect'},{label:'检测并拦截',value:'block'}]
const methodOptions=['GET','HEAD','POST','PUT','PATCH','DELETE','OPTIONS','PROPFIND','PROPPATCH','MKCOL','COPY','MOVE','LOCK','UNLOCK','REPORT','SEARCH'].map(value=>({label:value,value}))
function updateExpanded(value: string | number | (string | number)[] | null | undefined) {
  emit('update:securityExpanded', (value == null ? [] : Array.isArray(value) ? value : [value]).map(String))
}
</script>
<style scoped>
.security-section {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.security-header {
  padding: 14px 16px 16px;
  border-radius: 10px;
  background: var(--fonu-bg);
  border: 1px solid var(--fonu-border);
}

.security-header__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-3);
}

.security-header__preset {
  flex-shrink: 0;
  font-weight: 500;
}

.security-header__status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1;
}

.security-header__status-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--fonu-text-secondary);
  flex-shrink: 0;
}

.security-header__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.security-header__empty {
  font-size: 13px;
  color: var(--fonu-text-muted);
}

.security-header__note {
  margin: 14px 0 0;
  padding-top: 14px;
  border-top: 1px solid var(--fonu-border);
  font-size: 12px;
  color: var(--fonu-text-muted);
  line-height: 1.6;
}

.security-collapse {
  width: 100%;
  border: 1px solid var(--fonu-border);
  border-radius: 10px;
  overflow: hidden;
  background: var(--fonu-surface);
}

.security-collapse :deep(.n-collapse-item) {
  margin: 0 !important;
  border: none !important;
  border-radius: 0 !important;
}

.security-collapse :deep(.n-collapse-item + .n-collapse-item) {
  border-top: 1px solid var(--fonu-border) !important;
}

.security-collapse :deep(.n-collapse-item__header) {
  padding: 12px 14px !important;
  min-height: 44px;
  box-sizing: border-box;
  font-weight: 600;
  background: var(--fonu-bg);
}

.security-collapse :deep(.n-collapse-item:first-child > .n-collapse-item__header) {
  padding-top: 12px !important;
}

.security-collapse :deep(.n-collapse-item__content-inner) {
  padding: 0 14px 14px;
}

.security-panel {
  padding-top: 2px;
}

.security-panel__fields {
  padding: 8px 0 16px;
  margin-bottom: 0;
}

.security-panel__fields :deep(.n-form-item) {
  margin-bottom: 0;
}

.security-panel__fields :deep(.n-form-item-label) {
  padding-bottom: 6px;
}

.security-panel__fields:last-child {
  border-bottom: none;
  margin-bottom: 0;
  padding-bottom: 6px;
}

.security-panel .security-fields-grid {
  padding: 8px 0 16px;
  margin-bottom: 0;
}

.security-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-3);
  padding: 12px 0;
}

.security-panel .security-option + .security-option,
.security-panel__fields + .security-option,
.security-fields-grid + .security-option {
  border-top: 1px solid var(--fonu-border);
}

.security-option__label {
  font-size: 14px;
  font-weight: 500;
  color: var(--fonu-text);
}

.security-option__hint {
  margin-top: 2px;
  font-size: 12px;
  color: var(--fonu-text-muted);
  line-height: 1.45;
}

.security-fields-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--fonu-space-3);
  padding: 4px 0 8px;
}

.conn-limit-input {
  width: 160px;
}

.w-full {
  width: 100%;
}

.proxy-secret-label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.security-section{padding:0!important;min-width:0;text-align:left}.security-header{background:var(--fonu-bg-muted);border:1px solid var(--fonu-border);border-radius:8px;padding:12px}.security-option{flex-wrap:wrap;gap:8px}.security-option__text{min-width:0;flex:1 1 180px}.security-panel__fields{min-width:0}.security-collapse :deep(.n-collapse-item__header){background:var(--fonu-surface)}.security-panel :deep(.n-select){width:100%;min-width:0}@container proxy-editor(max-width:520px){.security-fields-grid{grid-template-columns:1fr}}
.waf-exception-head{display:flex;justify-content:space-between;align-items:center;gap:8px}.waf-exception-row{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));align-items:center;gap:8px;border-bottom:1px solid var(--fonu-border);padding:8px 0}.waf-exception-row .n-form-item{min-width:0}.waf-exception-row>button{grid-column:2;justify-self:end}@container proxy-editor(max-width:380px){.waf-exception-row{grid-template-columns:minmax(0,1fr) minmax(75px,1fr)}.waf-exception-row>button{grid-column:2;justify-self:end}}
.waf-advanced{border-top:1px solid var(--fonu-border);padding-top:10px}.waf-advanced summary{cursor:pointer;font-weight:600;line-height:1.8}.waf-advanced summary small{margin-left:8px;color:var(--fonu-text-secondary);font-weight:400}.waf-advanced[open] summary{margin-bottom:8px}
.waf-event-suggestions{display:flex;flex-wrap:wrap;gap:6px;margin:8px 0}.waf-event-suggestions p{flex-basis:100%}
.security-panel :deep(.waf-policy-select){width:230px;max-width:100%;flex:0 1 230px}@container proxy-editor(max-width:420px){.security-panel :deep(.waf-policy-select){width:100%;flex-basis:100%}}
.gateway-limit-control{display:grid;grid-template-columns:minmax(0,1fr) 76px;gap:8px;flex:0 1 230px;width:230px;max-width:100%;min-width:0}.gateway-limit-control :deep(.n-input-number){width:100%;min-width:0}@container proxy-editor(max-width:420px){.gateway-limit-control{width:100%;flex-basis:100%}}
</style>
