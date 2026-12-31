<template>
  <PageHeader
    title="证书管理"
    description="通过 ACME 自动申请、续签，或导入已有证书，用于为域名提供安全的 HTTPS 访问"
  >
    <template #actions>
      <n-button @click="openImport">导入证书</n-button>
      <!-- full-only -->
      <n-button data-testid="ssh-host-manager" @click="showSSHHosts=true">远程部署</n-button>
      <!-- /full-only -->
      <n-button type="primary" @click="openApply">
        <template #icon><n-icon :component="AddOutline" :size="18" /></template>
        申请证书
      </n-button>
    </template>
  </PageHeader>

  <LoadError v-if="loadError" :message="loadError" @retry="load" />

  <template v-else>
    <div class="stats-row">
      <button v-for="stat in certificateStats" :key="stat.key" type="button" class="stat-card stat-filter" :aria-pressed="statusFilter === stat.key" @click="statusFilter = statusFilter === stat.key ? 'all' : stat.key">
        <span class="stat-filter__label"><n-icon :component="stat.icon" :class="'stat-card__icon stat-card__icon--' + stat.tone" />{{ stat.label }}</span>
        <strong :class="'stat-card__value stat-card__value--' + stat.tone">{{ stat.count }}</strong>
      </button>
    </div>

    <FonuCard flush class="cert-panel" title="证书列表" :subtitle="`显示 ${filteredRecords.length} / ${records.length} 张证书`">
      <div class="cert-toolbar">
        <n-input
          v-model:value="searchQuery"
          size="small"
          placeholder="搜索证书名称或关联域名..."
          clearable
          class="cert-toolbar__search"
        >
          <template #prefix>
            <n-icon :component="SearchOutline" />
          </template>
        </n-input>
        <n-select
          v-model:value="statusFilter"
          size="small"
          :options="statusFilterOptions"
          class="cert-toolbar__filter"
        />
        <n-select
          v-model:value="issuerFilter"
          size="small"
          :options="issuerFilterOptions"
          class="cert-toolbar__filter"
        />
        <div class="cert-toolbar__spacer" />
      </div>

      <div v-if="loading" class="cert-loading">
        <n-spin size="medium" />
      </div>

      <div v-else-if="filteredRecords.length > 0" class="cert-table-wrap">
        <div class="cert-wide"><n-data-table
          class="cert-table"
          :columns="columns"
          :data="filteredRecords"
          :pagination="false"
          :bordered="false"
          size="small"
          :scroll-x="1040"
        /></div>
        <div class="cert-narrow">
          <article v-for="row in filteredRecords" :key="row.id" class="cert-mobile-card">
            <div class="cert-mobile-head"><strong>{{ row.name?.trim() || certDisplayName(row.domain) }}</strong><n-tag size="small" round :bordered="false" :type="certLifeTagType(certLifeStatus(row))">{{ certLifeLabel(certLifeStatus(row)) }}</n-tag></div>
            <div class="cert-mobile-domains">{{ (row.domains?.length ? row.domains : [row.domain]).join(' · ') }}</div>
            <div class="cert-mobile-grid"><div><small>颁发机构</small>{{ caLabel(row.acme_ca) }}</div><div><small>有效期</small>{{ row.expires_at ? formatDate(row.expires_at) : '-' }}</div><div><small>自动续签</small><span v-if="row.acme_ca === 'imported'">—</span><n-switch v-else size="small" :aria-label="'自动续签：'+row.domain" :value="row.auto_renew" :loading="renewPolicySaving === row.domain" :disabled="!!renewPolicySaving" @update:value="(v: boolean) => setAutoRenew(row, v)" /></div><div><small>剩余有效期</small>{{remainingTime(row)}}</div></div>
            <div v-if="row.last_error||row.export_credential_error" class="cert-mobile-error">{{row.last_error||row.export_credential_error}}</div>
            <div class="cert-mobile-actions"><n-button size="small" quaternary @click="editCert(row)">详情</n-button><n-button v-if="row.acme_ca !== 'imported'" size="small" quaternary @click="confirmRenew(row)">续签</n-button><n-button v-if="row.expires_at" size="small" quaternary @click="downloadCert(row, 'zip')">下载</n-button><n-button size="small" quaternary type="error" @click="confirmDelete(row)">删除</n-button></div>
          </article>
        </div>
      </div>

      <EmptyState
        v-else-if="records.length === 0"
        title="还没有证书"
        description="申请证书时选择 DNS API 完成验证即可；本地测试也可直接导入已有证书。"
      >
        <template #action>
          <div class="cert-empty-actions">
            <n-button @click="openImport">导入证书</n-button>
            <n-button type="primary" @click="openApply">
              <template #icon><n-icon :component="AddOutline" :size="18" /></template>
              申请证书
            </n-button>
          </div>
        </template>
      </EmptyState>

      <EmptyState
        v-else
        title="没有匹配的证书"
        description="试试调整搜索关键词或筛选条件。"
      />
    </FonuCard>

  </template>

  <!-- 申请（三步向导） -->
  <n-modal
    v-model:show="showApply"
    preset="card"
    class="apply-cert-modal"
    :mask-closable="applyStep === 4 && applyFinished"
    :close-on-esc="applyStep !== 4 || applyFinished"
    :style="{ width: applyModalWidth, maxHeight: 'calc(100dvh - 32px)', display: 'flex', flexDirection: 'column' }"
    :segmented="{ content: true, footer: 'soft' }"
    :content-style="applyModalContentStyle"
    @after-leave="afterApplyLeave"
  >
    <template #header>
      <div class="modal-header">
        <div class="modal-header__title">{{ applyReplaceDomain ? "修改申请配置并重新签发" : "申请证书" }}</div>
        <div class="modal-header__desc">通过 DNS-01 验证自动申请证书，证书归属于域名而非 DNS 服务商</div>
      </div>
    </template>

    <div class="apply-modal-scroll">
    <div class="apply-steps">
      <div class="apply-step" :class="{ 'apply-step--active': applyStep === 1, 'apply-step--done': applyStep > 1 }">
        <span class="apply-step__dot">1</span>
        <span class="apply-step__label">填写信息</span>
      </div>
      <div class="apply-step__line" :class="{ 'apply-step__line--done': applyStep > 1 }" />
      <div class="apply-step" :class="{ 'apply-step--active': applyStep === 2, 'apply-step--done': applyStep > 2 }">
        <span class="apply-step__dot">2</span>
        <span class="apply-step__label">DNS 验证</span>
      </div>
      <div class="apply-step__line" :class="{ 'apply-step__line--done': applyStep > 2 }" />
      <div class="apply-step" :class="{ 'apply-step--active': applyStep === 3, 'apply-step--done': applyStep > 3 }"><span class="apply-step__dot">3</span><span class="apply-step__label">{{ manualOnly ? '续签设置' : '部署配置' }}</span></div>
      <div class="apply-step__line" :class="{ 'apply-step__line--done': applyStep > 3 }" />
      <div class="apply-step" :class="{ 'apply-step--active': applyStep === 4, 'apply-step--done': applyFinished && applyResult?.ok }">
        <span class="apply-step__dot">4</span>
        <span class="apply-step__label">申请结果</span>
      </div>
    </div>

    <n-form v-if="applyStep === 1" label-placement="top" class="cert-form">
      <n-form-item label="证书名称" :show-feedback="false" required>
        <n-input v-model:value="applyCertName" placeholder="仅用于本地识别，可自定义" />
      </n-form-item>

      <n-form-item label="域名" :show-feedback="false" required>
        <n-input
          v-model:value="applyDomainsText"
          class="domains-input"
          type="textarea"
          :rows="5"
          :autosize="{ minRows: 5, maxRows: 12 }"
          placeholder="每行一个，支持通配符 *.example.com&#10;example.com&#10;*.example.com&#10;api.example.com"
          @update:value="syncCertNameFromDomains"
        />
      </n-form-item>

      <n-form-item
        label="账户邮箱"
        :feedback="applyEmailFieldFeedback"
        :show-feedback="!!applyEmailFieldFeedback"
        :validation-status="applyEmailValidationStatus"
      >
        <n-input
          v-model:value="applyEmail"
          placeholder="留空使用续签设置中的默认邮箱"
        />
      </n-form-item>

      <n-form-item label="颁发机构" :show-feedback="false">
        <div class="ca-field">
          <div class="ca-cards">
            <button
              v-for="opt in applyCAOptions"
              :key="opt.value"
              type="button"
              class="ca-card"
              :class="{ 'ca-card--active': applyCA === opt.value }"
              @click="applyCA = opt.value"
            >
              <span class="ca-card__check" aria-hidden="true" />
              <div class="ca-card__logo">
                <CustomAcmeCaIcon v-if="opt.value === 'custom'" class="ca-card__custom-icon" />
                <img
                  v-else-if="caLogo(opt.value)"
                  :src="caLogo(opt.value)"
                  :alt="caCardTitle(opt.value)"
                />
                <span v-else class="ca-card__fallback">{{ caCardTitle(opt.value) }}</span>
              </div>
              <div class="ca-card__text">
                <div class="ca-card__title">{{ caCardTitle(opt.value) }}</div>
                <div class="ca-card__sub">{{ caCardSub(opt.value) }}</div>
              </div>
            </button>
          </div>
          <p v-if="applyCA === 'zerossl' && (!zerosslEabKid || !zerosslEabHmac)" class="ca-hint ca-hint--warn">
            使用 ZeroSSL 需配置 EAB Kid 和 Hmac。
            <router-link class="ca-hint__link" :to="{ name: 'settings', query: { tab: 'acme' } }">前往设置</router-link>
            <span class="ca-hint__sep">·</span>
            <a class="ca-hint__link" :href="ACME_APPLY_LINKS.zerossl.url" target="_blank" rel="noopener noreferrer">申请 EAB</a>
          </p>
          <p v-if="applyCA === 'google' && (!googleEabKid || !googleEabHmac)" class="ca-hint ca-hint--warn">
            使用 Google Trust Services 需配置 EAB Kid 和 Hmac。
            <router-link class="ca-hint__link" :to="{ name: 'settings', query: { tab: 'acme' } }">前往设置</router-link>
            <span class="ca-hint__sep">·</span>
            <a class="ca-hint__link" :href="ACME_APPLY_LINKS.google.url" target="_blank" rel="noopener noreferrer">申请说明</a>
          </p>
          <p v-if="applyCA === 'sslcom' && (!sslcomEabKid || !sslcomEabHmac)" class="ca-hint ca-hint--warn">
            使用 SSL.com 需配置 EAB Kid 和 Hmac。
            <router-link class="ca-hint__link" :to="{ name: 'settings', query: { tab: 'acme' } }">前往设置</router-link>
            <span class="ca-hint__sep">·</span>
            <a class="ca-hint__link" :href="ACME_APPLY_LINKS.sslcom.url" target="_blank" rel="noopener noreferrer">申请 EAB</a>
          </p>
          <p v-if="applyCA === 'freessl' && (!freesslEabKid || !freesslEabHmac)" class="ca-hint ca-hint--warn">
            使用 FreeSSL 需配置 EAB Kid 和 Hmac。
            <router-link class="ca-hint__link" :to="{ name: 'settings', query: { tab: 'acme' } }">前往设置</router-link>
            <span class="ca-hint__sep">·</span>
            <a class="ca-hint__link" :href="ACME_APPLY_LINKS.freessl.url" target="_blank" rel="noopener noreferrer">申请 EAB</a>
          </p>
          <p v-if="applyCA === 'buypass'" class="ca-hint">
            Buypass 不支持通配符，单张证书最多 5 个域名
          </p>
          <p v-if="applyCA === 'letsencrypt-staging'" class="ca-hint">
            Let's Encrypt 测试环境（Staging），证书不受浏览器信任，仅用于联调验证流程
          </p>
          <p v-if="applyCA === 'buypass-test'" class="ca-hint">
            Buypass 测试环境，证书不受浏览器信任，仅用于联调验证流程
          </p>
          <p v-if="applyCA === 'actalis' && (!actalisEabKid || !actalisEabHmac)" class="ca-hint ca-hint--warn">
            使用 Actalis 需配置 EAB Kid 和 Hmac。
            <router-link class="ca-hint__link" :to="{ name: 'settings', query: { tab: 'acme' } }">前往设置</router-link>
            <span class="ca-hint__sep">·</span>
            <a class="ca-hint__link" :href="ACME_APPLY_LINKS.actalis.url" target="_blank" rel="noopener noreferrer">申请 EAB</a>
          </p>
          <p v-if="applyCA === 'actalis'" class="ca-hint">
            Actalis 免费套餐仅支持单域名，不支持通配符
          </p>
          <p v-if="applyCA === 'custom' && !customAcmeDirectoryUrl" class="ca-hint ca-hint--warn">
            使用自定义 ACME 需填写 Directory URL。
            <router-link class="ca-hint__link" :to="{ name: 'settings', query: { tab: 'acme' } }">前往设置</router-link>
          </p>
          <p v-if="applyCA === 'custom'" class="ca-hint">
            兼容任意 ACME v2 服务器；如需 EAB 账户绑定，可在「设置」中配置
          </p>
        </div>
      </n-form-item>

      <n-alert v-if="applyError" type="error" :bordered="false" class="form-alert" :title="applyError" />
    </n-form>

    <div v-else-if="applyStep === 2" class="verify-step">
      <p class="verify-step__intro">
        填写 DNS 服务商 API 凭证完成 DNS-01 验证，无需先创建 DDNS 同步任务。也可选用已保存的凭证。
      </p>

      <n-radio-group v-model:value="applyDnsMode" name="apply-dns-mode" class="verify-mode">
        <n-radio value="inline">填写 DNS Token（推荐）</n-radio>
        <n-radio value="saved">使用已保存的凭证</n-radio>
      </n-radio-group>

      <div v-if="applyDnsMode === 'inline'" class="verify-inline">
        <n-form label-placement="top" class="cert-form">
          <n-form-item label="DNS 服务商">
            <n-select v-model:value="applyInlineProvider" :options="applyProviderOptions" />
          </n-form-item>
          <n-form-item v-if="applyInlineProvider === 'dnspod'" label="Token ID">
            <n-input v-model:value="applyInlineTokenId" placeholder="DNSPod ID" />
          </n-form-item>
          <n-form-item :label="applyInlineCredentialLabel">
            <n-input
              v-model:value="applyInlineToken"
              type="password"
              show-password-on="click"
              :placeholder="applyInlineCredentialPlaceholder"
            />
          </n-form-item>
          <n-form-item v-if="applyInlineNeedsSecret" :label="applyInlineSecretLabel">
            <n-input
              v-model:value="applyInlineSecret"
              type="password"
              show-password-on="click"
              :placeholder="applyInlineSecretPlaceholder"
            />
          </n-form-item>
          <div class="verify-inline__save">
            <n-checkbox v-model:checked="applySaveDnsProfile">保存为 DNS 凭证（仅用于证书验证，不参与 DDNS 同步）</n-checkbox>
            <n-input
              v-if="applySaveDnsProfile"
              v-model:value="applyDnsProfileRemark"
              placeholder="凭证备注（选填）"
              size="small"
            />
          </div>
        </n-form>
      </div>

      <div v-else>
        <div v-if="applyDdnsConfigs.length === 0" class="verify-empty">
          <p>还没有可用的 DNS 凭证。</p>
          <p class="verify-empty__sub">请使用「填写 DNS Token」，或在 DDNS 页面添加并启用任务。</p>
        </div>
        <div v-else class="verify-options">
          <button
            v-for="cfg in applyDdnsConfigs"
            :key="cfg.id"
            type="button"
            class="verify-option"
            :class="{ 'verify-option--active': applyDdnsConfigId === cfg.id }"
            @click="selectVerificationChannel(cfg)"
          >
            <span class="provider-logo" :class="{ 'provider-logo--dnshe': cfg.provider === 'dnshe' }">
              <img :src="providerIcon(cfg.provider)" :alt="providerLabel(cfg.provider)" />
            </span>
            <div class="verify-option__body">
              <div class="verify-option__title">
                {{ providerLabel(cfg.provider) }}
                <n-tag v-if="cfg.acme_only" size="tiny" :bordered="false" type="info">仅证书</n-tag>
              </div>
              <div class="verify-option__sub">
                {{ cfg.acme_only ? 'DNS 凭证' : `上次同步 ${formatRelativeTime(cfg.last_updated_at) || '从未'}` }}
              </div>
              <div class="verify-option__zones">{{ ddnsTaskSummary(cfg) }}</div>
            </div>
            <span class="verify-option__check" />
          </button>
        </div>
      </div>

      <n-alert v-if="applyError" type="error" :bordered="false" class="form-alert" :title="applyError" />
    </div>

    <div v-else-if="applyStep === 3" class="deployment-step">
      <div class="apply-auto-renew"><div><div class="apply-auto-renew__title">自动续签 <FieldHelp title="自动续签" description="根据系统设置的续签阈值检查证书，符合条件时自动续签。不影响手动续签。"/></div><div class="apply-auto-renew__sub">证书临近到期时自动续签。</div></div><n-switch v-model:value="applyAutoRenew" size="small" /></div>
      <n-alert v-if="applyReplaceDomain" type="info">保留现有证书{{ manualOnly ? '' : '和部署配置' }}，签发成功后替换。请保留主域名及原有域名，可新增域名或更换 CA。</n-alert>
      <CertExportFields v-else v-model:form="applyExportForm" v-bind="certExportFieldProps" />
      <n-alert v-if="applyError" type="error" :bordered="false" class="form-alert" :title="applyError" />
    </div>
    <div v-else class="apply-done-step">
      <p v-if="!applyFinished" class="apply-done-step__hint">
        DNS 验证与证书签发可能需要 1～3 分钟，请保持窗口打开
      </p>

      <p v-if="applyJobId && !applyFinished" class="apply-done-step__hint">已运行 {{applyElapsed}} 秒 · {{applyStatusHint || "任务执行中"}} · 总时限 30 分钟</p>
      <div class="apply-log-box" :class="{ paused: !applyStreaming }">
        <div
          v-for="(line, i) in applyLogLines"
          :key="i"
          class="apply-log-line"
          :class="`apply-log-line--${line.level}`"
        >
          {{ line.text }}
        </div>
        <div v-if="applyLogLines.length === 0 && !applyFinished" class="apply-log-empty">等待日志输出…</div>
      </div>

      <n-result
        v-if="applyFinished && applyResult?.ok"
        status="success"
        title="证书申请成功"
        class="apply-result"
      >
        <div class="apply-result-detail">
          <div><span class="apply-result-k">证书目录</span><code>{{ applyResult.cert_dir || '-' }}</code></div>
          <div><span class="apply-result-k">证书文件</span><code>{{ applyResult.cert_path || '-' }}</code></div>
          <div><span class="apply-result-k">私钥文件</span><code>{{ applyResult.key_path || '-' }}</code></div>
          <div><span class="apply-result-k">到期时间</span>{{ formatDate(applyResult.expires_at) }}</div>
        </div>
      </n-result>

      <n-result
        v-else-if="applyFinished && applyResult && !applyResult.ok"
        status="error"
        title="证书申请失败"
        :description="applyResult.error || '未知错误'"
        class="apply-result"
      />
    </div>
    </div>

    <template #footer>
      <n-space v-if="applyStep === 1" :key="1" justify="end">
        <n-button @click="showApply = false">取消</n-button>
        <n-button type="primary" @click="goApplyStep2">下一步</n-button>
      </n-space>
      <n-space v-else-if="applyStep === 2" :key="2" justify="end">
        <n-button @click="goApplyStep1">上一步</n-button>
        <n-button type="primary" :disabled="!canSubmitApply" @click="applyStep = 3; applyError = ''">下一步</n-button>
      </n-space>
      <n-space v-else-if="applyStep === 3" :key="3" justify="end">
        <n-button @click="applyStep = 2; applyError = ''">上一步</n-button>
        <n-button type="primary" :loading="applying" :disabled="!canSubmitApply" @click="submitApply">开始申请</n-button>
      </n-space>
      <n-space v-else-if="applyStep === 4" :key="4" justify="end">
        <template v-if="!applyFinished">
          <n-button @click="showApply=false">后台运行</n-button>
          <n-button type="error" :loading="applyCancelBusy" :disabled="applyCancelRequested" @click="cancelApplyJob">{{applyCancelRequested?'正在取消…':'取消申请'}}</n-button>
        </template>
        <template v-else>
          <n-button v-if="!applyResult?.ok && !applyRestored" @click="applyStep=1;applyError=''">修改配置</n-button>
          <n-button v-if="!applyResult?.ok && !applyRestored" type="primary" :loading="applying" @click="submitApply">重新申请</n-button>
          <n-button @click="showApply = false">完成</n-button>
        </template>
      </n-space>
    </template>
  </n-modal>

  <!-- full-only -->
  <SSHHostManager v-model:show="showSSHHosts" @changed="sshHosts=$event" @certificate="openAssociatedCertificate"/>
  <!-- /full-only -->
  <!-- 导入 -->
  <n-modal
    v-model:show="showImport"
    :mask-closable="!importing" :close-on-esc="!importing" :closable="!importing"
    preset="card"
    :style="{ width: 'min(640px, 92vw)', maxHeight: 'calc(100dvh - 32px)', display: 'flex', flexDirection: 'column' }"
    :segmented="{ content: true, footer: 'soft' }"
    :content-style="{ paddingTop: '8px', minHeight: '0', overflowY: 'auto' }"
  >
    <template #header>
      <div class="modal-header">
        <div class="modal-header__title">导入证书</div>
        <div class="modal-header__desc">提供证书与私钥后，自动解析域名、通配符和到期时间</div>
      </div>
    </template>

    <n-form label-placement="top" class="cert-form" :disabled="importing">
      <n-form-item label="导入方式" :show-feedback="false">
        <n-radio-group v-model:value="importMode" class="ca-buttons" :disabled="importing||bundleReading">
          <n-radio-button value="file">文件导入</n-radio-button>
          <n-radio-button value="paste">粘贴 PEM</n-radio-button>
          <n-radio-button value="path">本机路径</n-radio-button>
        </n-radio-group>
      </n-form-item>

      <template v-if="importMode==='file'">
        <label class="import-file-drop" @dragover.prevent @drop.prevent="dropBundleFiles">
          <n-icon :component="CloudUploadOutline" :size="24"/>
          <strong>{{bundleReading?'正在读取文件…':'点击上传或拖拽证书文件'}}</strong>
          <small>PEM / CRT / CER / KEY / DER / ZIP / PFX / P12 · 支持多选</small>
          <input type="file" multiple class="file-input" :disabled="importing||bundleReading" data-testid="certificate-bundle-file" @change="readBundleFiles"/>
        </label>
        <div v-for="(file,i) in bundleFiles" :key="i" class="bundle-file-row"><span>{{file.name}}</span><n-button size="tiny" quaternary :disabled="importing||bundleReading" @click="removeBundleFile(i)">移除</n-button></div>
        <n-form-item v-if="bundleFiles.some(f=>/\.(pfx|p12)$/i.test(f.name))" label="PFX / P12 容器密码（无密码可留空）" :show-feedback="false"><n-input v-model:value="bundlePassword" type="password" show-password-on="click" :disabled="importing"/></n-form-item>
        <n-alert v-if="bundleReadError" type="error">{{bundleReadError}} <n-button text size="small" @click="bundleReadError=''">忽略此次上传</n-button></n-alert>
        <small v-if="bundleWarnings.length" class="bundle-warnings">{{bundleWarnings.join('；')}}</small>
        <div v-if="bundlePairs.filter(p=>!p.error).length>1" class="bundle-file-row"><strong>选择要导入的证书</strong><n-button text size="small" :disabled="importing" @click="selectedPairs=bundlePairs.map((p,i)=>p.error||bundleImported.includes(i)?-1:i).filter(i=>i>=0)">全选可导入</n-button></div>
        <div v-for="(pair,i) in bundlePairs" :key="i" class="bundle-pair">
          <n-checkbox :checked="selectedPairs.includes(i)" :disabled="!!pair.error||bundleImported.includes(i)||importing" @update:checked="checked=>selectBundlePair(i,checked)"><strong>{{pair.info.Domains.join('、')}}</strong></n-checkbox>
          <small>{{pair.info.issuer||'未知颁发机构'}} · {{pair.info.Wildcard?'通配符证书 · ':''}}生效 {{formatDate(pair.info.not_before)}} · 到期 {{formatDate(pair.info.ExpiresAt)}}</small>
          <n-tag size="small" :type="bundleImported.includes(i)?'success':pair.error||bundleFailures[i]?'error':Date.parse(pair.info.ExpiresAt)<=Date.now()||Date.parse(pair.info.not_before)>Date.now()?'warning':'success'">{{bundleImported.includes(i)?'已导入':pair.error||bundleFailures[i]||(Date.parse(pair.info.ExpiresAt)<=Date.now()?'已过期 · 私钥匹配':Date.parse(pair.info.not_before)>Date.now()?'尚未生效 · 私钥匹配':'私钥匹配')}}</n-tag>
        </div>
      </template>
      <template v-else-if="importMode === 'paste'">
        <n-form-item label="证书 (PEM)" required :show-feedback="false">
          <div class="pem-field">
            <n-input
              v-model:value="importForm.certificate"
              class="pem-input"
              type="textarea"
              :rows="4"
              placeholder="-----BEGIN CERTIFICATE-----，包含中间证书"
            />
            <input ref="certFileInput" type="file" accept=".pem,.crt,.cer" class="file-input" @change="onCertFile" />
            <n-button text type="primary" size="small" class="pem-field__file" @click="certFileInput?.click()">
              <template #icon>
                <n-icon :component="CloudUploadOutline" :size="16" />
              </template>
              从文件读取
            </n-button>
          </div>
        </n-form-item>
        <n-form-item label="私钥 (PEM)" required :show-feedback="false">
          <div class="pem-field">
            <n-input
              v-model:value="importForm.private_key"
              class="pem-input"
              type="textarea"
              :rows="4"
              placeholder="-----BEGIN PRIVATE KEY-----"
            />
            <input ref="keyFileInput" type="file" accept=".pem,.key" class="file-input" @change="onKeyFile" />
            <n-button text type="primary" size="small" class="pem-field__file" @click="keyFileInput?.click()">
              <template #icon>
                <n-icon :component="CloudUploadOutline" :size="16" />
              </template>
              从文件读取
            </n-button>
          </div>
        </n-form-item>
      </template>

      <template v-else>
        <n-form-item label="证书文件路径">
          <DirectoryPathInput v-model:value="importForm.cert_path" file-mode placeholder="/vol1/certs/fullchain.pem"/>
        </n-form-item>
        <n-form-item
          label="私钥文件路径"
          feedback="填写 Fonu 服务可访问的路径，导入后会复制到证书目录"
          :show-feedback="true"
        >
          <DirectoryPathInput v-model:value="importForm.key_path" file-mode placeholder="/vol1/certs/privatekey.pem"/>
        </n-form-item>
      </template>

      <div class="import-preview">
        <n-alert v-if="importResult" type="warning">{{importResult}}</n-alert>
        <small v-if="previewBusy">正在自动校验证书…</small>
        <n-alert v-if="previewError" type="error">{{previewError}} <n-button text size="small" :disabled="importing" @click="previewImport">重试</n-button></n-alert>
        <n-alert v-if="importMode!=='file'&&importPreview" :type="Date.parse(importPreview.ExpiresAt)<=Date.now()?'warning':'success'">
          <strong>{{importPreview.Domains.join('、')}}</strong><div>私钥匹配 · {{importPreview.issuer||'未知颁发机构'}}</div><div>生效 {{formatDate(importPreview.not_before)}} · 到期 {{formatDate(importPreview.ExpiresAt)}}</div><div v-if="Date.parse(importPreview.not_before)>Date.now()">证书尚未生效</div>
        </n-alert>
      </div>
      <!-- full-only -->
      <details class="import-deployment"><summary>部署设置（可选）</summary><CertExportFields v-model:form="importExportForm" v-bind="certExportFieldProps"/></details>
      <!-- /full-only -->
    </n-form>
    <template #footer>
      <n-space justify="end">
        <n-button :disabled="importing" @click="showImport = false">取消</n-button>
        <n-button type="primary" :loading="importing" :disabled="!canImport" @click="submitImport">{{importMode==='file'&&selectedPairs.length>1?'导入 '+selectedPairs.length+' 张证书':'导入证书'}}</n-button>
      </n-space>
    </template>
  </n-modal>

  <n-modal
    :show="showCertEdit" @update:show="v=>{if(!v)closeCertDetail()}" :mask-closable="!editSaving && !editExportSyncing"
    preset="card"
    title="证书详情"
    :content-style="{ minHeight: '0', overflowY: 'auto' }"
    :style="{ width: 'min(760px, 96vw)', maxHeight: 'calc(100dvh - 32px)', display: 'flex', flexDirection: 'column' }"
    :segmented="{ content: true, footer: 'soft' }"
  >
    <n-form label-placement="top" :disabled="editSaving || editExportSyncing">
      <section v-if="renewalDetail" class="cert-detail-section">
        <h3>基本信息</h3>
        <div class="renewal-detail-row"><span>关联域名</span><strong>{{ (renewalDetail.domains?.length ? renewalDetail.domains : [renewalDetail.domain]).join("、") }}</strong></div>
        <div class="renewal-detail-row"><span>颁发机构 / 来源</span><strong>{{ caLabel(renewalDetail.acme_ca) }}</strong></div>
        <n-button v-if="!editCertImported && renewalDetail.cert_path" size="small" :disabled="editDirty || pendingRenewal(renewalDetail)" @click="openReapply(renewalDetail)">修改申请配置 / 重新签发</n-button>
        <div class="renewal-detail-row"><span>到期时间</span><strong>{{ renewalTime(renewalDetail.expires_at) }}</strong></div>
        <div class="renewal-detail-row"><span>剩余有效期</span><strong>{{ remainingTime(renewalDetail) }}</strong></div>
      </section>
      <n-form-item label="证书名称" :show-feedback="false">
        <n-input v-model:value="editCertName" placeholder="本地识别用" data-testid="certificate-detail-name" />
      </n-form-item>

      <template v-if="editCertImported">
        <n-form-item label="证书 (PEM)" :show-feedback="false">
          <div class="pem-field">
            <n-input
              v-model:value="editImportCert"
              class="pem-input"
              type="textarea"
              :rows="3"
              placeholder="留空表示不更换，需包含中间证书"
            />
            <input
              ref="editCertFileInput"
              type="file"
              accept=".pem,.crt,.cer"
              class="file-input"
              @change="onEditCertFile"
            />
            <n-button text type="primary" size="small" class="pem-field__file" @click="editCertFileInput?.click()">
              <template #icon>
                <n-icon :component="CloudUploadOutline" :size="16" />
              </template>
              从文件读取
            </n-button>
          </div>
        </n-form-item>
        <n-form-item label="私钥 (PEM)" :show-feedback="false">
          <div class="pem-field">
            <n-input
              v-model:value="editImportKey"
              class="pem-input"
              type="textarea"
              :rows="3"
              placeholder="留空表示不更换"
            />
            <input
              ref="editKeyFileInput"
              type="file"
              accept=".pem,.key"
              class="file-input"
              @change="onEditKeyFile"
            />
            <n-button text type="primary" size="small" class="pem-field__file" @click="editKeyFileInput?.click()">
              <template #icon>
                <n-icon :component="CloudUploadOutline" :size="16" />
              </template>
              从文件读取
            </n-button>
          </div>
        </n-form-item>
      </template>

    <section v-if="renewalDetail" class="renewal-detail cert-detail-section" data-testid="certificate-renewal-detail">
      <h3>自动续签状态</h3>
      <div class="renewal-detail-row"><strong>{{renewalDetail.domain}}</strong><n-tag size="small" :type="pendingRenewal(renewalDetail)||renewalDetail.renewal?.issue_error?'warning':'default'">{{renewalLabel(renewalDetail)}}</n-tag></div>
      <div class="renewal-detail-row"><span>自动续签</span><strong v-if="renewalDetail.acme_ca==='imported'">手动更换</strong><n-switch v-else size="small" :value="renewalDetail.auto_renew" :loading="renewPolicySaving===renewalDetail.domain" :disabled="editDirty || !!renewPolicySaving || editSaving || editExportSyncing" @update:value="(v:boolean)=>{if(renewalDetail)setAutoRenew(renewalDetail,v)}"/></div>
      <div v-if="renewalDetail.acme_ca!=='imported'" class="renewal-detail-row"><span>续签阈值</span><strong>到期前 {{thresholdFor(renewalDetail)}} 天</strong></div>
      <div class="renewal-detail-row"><span>上次检查</span><span>{{renewalTime(renewalDetail.renewal?.last_checked_at)}}</span></div>
      <div class="renewal-detail-row"><span>下次检查 / 重试（预计）</span><span>{{renewalTime(renewalDetail.renewal?.next_attempt_at??renewalDetail.renewal?.next_check_at)}}</span></div>
      <div class="renewal-detail-row"><span>最近签发</span><span>{{renewalTime(renewalDetail.renewal?.issued_at??renewalDetail.last_renew_at)}}</span></div>
      <div v-if="renewalDetail.acme_ca!=='imported'" class="renewal-detail-row"><span>DNS 凭据</span><span>{{renewalDetail.renewal?.issue_stage==='credentials'?'需要检查':renewalDetail.dns_config_id?'已关联（非在线验证）':'自动匹配（旧证书兼容）'}}</span></div>
      <n-alert v-if="renewalDetail.renewal?.issue_error" type="warning" :bordered="false">{{renewalDetail.renewal.issue_error}}</n-alert>
      <n-alert v-if="renewalDetail.export_credential_error" type="warning" :bordered="false">{{renewalDetail.export_credential_error}}</n-alert>
      <div v-if="renewalDetail.renewal?.issued_at" class="renewal-stages">
        <div v-for="stage in renewalStages" :key="stage.label">
          <div class="renewal-detail-row"><span>{{stage.label}}</span><n-tag size="small" :type="stage.value==='ok'?'success':stage.value==='failed'||stage.value==='pending'?'warning':'default'">{{stageLabel(stage.value)}}</n-tag></div>
          <small v-if="stage.error">{{stage.error}}</small>
        </div>
      </div>
      <small>正常每小时检查，失败阶段独立退避重试；任务队列或 CA 限流可能延后。状态为配置发布结果，不代表外网实际握手已验证。</small>
      <div class="renewal-detail-actions"><n-button size="small" :disabled="editSaving || editExportSyncing" @click="refreshRenewalDetail">刷新状态</n-button><n-button v-if="pendingRenewal(renewalDetail)" size="small" type="primary" :loading="renewingDomain===renewalDetail.domain" :disabled="editDirty || editSaving || editExportSyncing" @click="confirmRenew(renewalDetail)">重试未完成阶段</n-button></div>
    </section>
      <div v-if="!editCertImported" class="cert-dns-binding">
        <div class="cert-dns-binding__head"><span>DNS 验证凭证</span><n-button size="tiny" quaternary @click="editDNSChanging = !editDNSChanging; editDNSConfig = editDNSOriginal">{{ editDNSChanging ? '取消更换' : '更换' }}</n-button></div>
        <span v-if="!editDNSChanging" class="cert-dns-binding__value">{{ editDNSLabel }}</span>
        <n-select v-else v-model:value="editDNSConfig" :options="[{label:'自动匹配（旧证书兼容）',value:0}, ...applyDdnsConfigs.map(c => ({label: (c.remark || providerLabel(c.provider)) + ' · ' + c.root_domain,value:c.id}))]" />
      </div>
      <!-- full-only -->
      <n-alert v-if="editHasUnreadableSSH" type="warning" :bordered="false">
        旧 SSH 部署凭据无法解密。请重新填写需要使用的凭据；确认后才会替换旧密文，不影响证书或 DNS 凭据。
        <n-checkbox v-model:checked="replaceUnreadableSSH">确认替换无法解密的 SSH 凭据</n-checkbox>
      </n-alert>
      <div v-if="renewalDetail" class="renewal-detail-row"><span>部署状态</span><strong>{{deploymentLabel(renewalDetail)}}</strong></div>
      <CertExportFields
        :certificate-domain="editCertDomain"
        v-model:form="editExportForm"
        :source-dir="editCertSourceHint"
        show-sync-status
        v-bind="certExportFieldProps"
      />
      <n-alert v-if="targetsError" type="warning">部署目标读取失败：{{targetsError}} <n-button text @click="refreshDeploymentHistory(editCertDomain)">重试</n-button></n-alert>
      <details v-if="deploymentTargets.length" class="deployment-history"><summary>部署目标状态</summary><div v-for="target in deploymentTargets" :key="target.channel+target.target" class="deployment-history-row"><span style="overflow-wrap:anywhere">{{target.target}}</span><n-tag size="small" :type="target.ok?'success':'error'">{{target.ok?'成功':'失败'}}</n-tag><small>{{target.detail||formatDate(target.updated_at)}}</small></div></details>
      <div class="deployment-history"><div class="deployment-history__head"><strong>部署历史（最近 5 条）</strong><n-button size="tiny" quaternary :loading="historyLoading" title="刷新部署历史" aria-label="刷新部署历史" @click="refreshDeploymentHistory(editCertDomain)"><template #icon><n-icon :component="RefreshOutline" /></template></n-button></div><p v-if="historyLoading">正在读取部署记录…</p><p v-else-if="historyError">{{ historyError }} <n-button text @click="refreshDeploymentHistory(editCertDomain)">重试</n-button></p><p v-else-if="!deploymentHistory.length">暂无部署记录</p><div v-for="event in deploymentHistory" :key="event.id" class="deployment-history-row"><span>{{ formatDate(event.created_at) }}</span><span>{{ event.channel === 'ssh' ? 'SSH' : '本地' }} · {{ event.operation === 'remove' ? '移除' : '同步' }}</span><n-tag size="small" :type="event.ok ? 'success' : 'error'">{{ event.ok ? '成功' : '失败' }}</n-tag><small v-if="event.detail" class="deployment-event-detail">{{event.detail}}</small><small v-else-if="!event.ok" class="deployment-event-detail">历史记录未保存失败原因</small></div></div>
      <!-- /full-only -->
      <CertExportFields v-if="manualOnly" v-model:form="editExportForm" v-bind="certExportFieldProps" />
    </n-form>
    <template #footer>
      <n-alert v-if="!manualOnly && editDirty" type="info" :bordered="false">配置尚未保存，请先保存修改再部署。</n-alert>
      <div class="cert-edit-footer">
        <!-- full-only -->
        <n-button
          quaternary
          type="primary"
          :loading="editExportSyncing"
          :disabled="editDirty || editSaving || (!editExportForm.enabled && !editExportForm.ssh.enabled && !(renewalDetail && pendingRenewal(renewalDetail)))"
          @click="syncEditCertExport"
        >
          立即部署
        </n-button>
        <!-- /full-only -->
        <n-space>
          <n-button :disabled="editSaving || editExportSyncing" @click="closeCertDetail">关闭</n-button>
          <n-button type="primary" :loading="editSaving" :disabled="!editDirty || editExportSyncing" @click="saveCertEdit">保存修改</n-button>
        </n-space>
      </div>
    </template>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, reactive, ref, watch, type VNode } from 'vue'
import { useRoute } from 'vue-router'
const noticeRoute=useRoute()
import {
  NAlert,
  NModal,
  NRadio,
  NCheckbox,
  NButton,
  NDataTable,
  NForm,
  NFormItem,
  NIcon,
  NInput,
  NRadioButton,
  NRadioGroup,
  NResult,
  NSelect,
  NSpace,
  NSwitch,
  NSpin,
  NTag,
  useDialog,
  useMessage,
  type DataTableColumns,
} from 'naive-ui'
import {
  AddOutline,
  AlertCircleOutline,
  CheckmarkCircleOutline,
  CloseCircleOutline,
  CloudUploadOutline,
  FolderOpenOutline,
  SearchOutline,
  RefreshOutline,
} from '@vicons/ionicons5'
import { api, asList } from '../api/client'
import type {
  CertificateCAOption,
  CertificateJobDone,
  CertificateJobEvent,
  CertificateRecord,
  CertExportPathHints,
  DDNSConfig,
} from '../api/types'
import CustomAcmeCaIcon from '../components/icons/CustomAcmeCaIcon.vue'
import EmptyState from '../components/EmptyState.vue'
import FonuCard from '../components/FonuCard.vue'
import FieldHelp from '../components/FieldHelp.vue'
import LoadError from '../components/LoadError.vue'
import PageHeader from '../components/PageHeader.vue'
import actalisLogo from '../assets/brand/ca/actalis.svg'
import buypassLogo from '../assets/brand/ca/buypass.png'
import freesslLogo from '../assets/brand/ca/freessl.svg'
import googleLogo from '../assets/brand/ca/google.svg'
import letsencryptLogo from '../assets/brand/ca/letsencrypt.png'
import sslcomLogo from '../assets/brand/ca/sslcom.svg'
import zerosslLogo from '../assets/brand/ca/zerossl.png'
import aliyunIcon from '../assets/brand/dns/aliyun.png'
import cloudflareIcon from '../assets/brand/dns/cloudflare.png'
import dnspodIcon from '../assets/brand/dns/dnspod.png'
import tencentcloudIcon from '../assets/brand/dns/tencentcloud.png'
import volcengineIcon from '../assets/brand/dns/volcengine.png'
import huaweicloudIcon from '../assets/brand/dns/huaweicloud.png'
import baiducloudIcon from '../assets/brand/dns/baiducloud.svg'
import dnsheIcon from '../assets/brand/dns/dnshe.png'
import CertExportFields from '../components/CertExportFields.vue'
import SSHHostManager from '../components/SSHHostManager.vue'
import DirectoryPathInput from '../components/DirectoryPathInput.vue'
import type {SSHHostRecord,CertImportPreview} from '../api/types'
import {readImportArchive} from '../utils/importArchive'
import {
  emptyExportForm,
  exportPayload,
  loadExportFormFromSettings,
  type CertExportFormModel,
} from '../utils/certExportForm'
import { ACME_APPLY_LINKS } from '../constants/acmeApplyLinks'
import { isValidAcmeEmail, validateAcmeEmailMessage } from '../utils/acmeEmail'
import { formatDate, formatRelativeTime } from '../utils/format'
import { certSourceDir } from '../utils/certStorageNames'
import { renderTableRowActions } from '../utils/tableActions'

type ImportMode = 'file' | 'paste' | 'path'

const message = useMessage()
const dialog = useDialog()
const records = ref<CertificateRecord[]>([])
const renewalThreshold=ref(30)
const manualOnly = __MANUAL_DEPLOYMENT__
const renewalDetail=computed(()=>records.value.find(row=>row.domain===editCertDomain.value))
const renewalStages = computed(() => {
  const state = renewalDetail.value?.renewal
  if (!state) return []
  const stages = [
    {label:'证书签发', value:'ok', error:''},
    {label:'网关热更新', value:state.gateway, error:state.gateway_error},
  ]
  if (!manualOnly) stages.push(
    {label:'本地证书部署', value:state.local, error:state.local_error},
    {label:'SSH 证书部署', value:state.ssh, error:state.ssh_error},
  )
  return stages
})
function pendingRenewal(row:CertificateRecord){const st=row.renewal;return !!st&&(!!st.issued_at&&!st.completed_at||[st.gateway,st.local,st.ssh].some(v=>v==='pending'||v==='failed'))}
function thresholdFor(row:CertificateRecord){return row.renewal?.threshold_days||renewalThreshold.value}
function remainingTime(row:CertificateRecord){if(!row.expires_at)return '—';const delta=Date.parse(row.expires_at)-Date.now();if(!Number.isFinite(delta))return '—';if(delta<=0)return '已过期';const hours=Math.floor(delta/3600000);if(hours===0)return '剩余不足 1 小时';if(hours<24)return '剩余 '+hours+' 小时';const days=Math.floor(hours/24);return '剩余 '+days+' 天'+(hours%24?' '+hours%24+' 小时':'')}
function renewalLabel(row:CertificateRecord){
 const st=row.renewal
 if(pendingRenewal(row))return '待同步'
 if(row.acme_ca==='imported')return '手动更换'
 if(!row.auto_renew)return '已关闭'
 if(st?.issue_error)return '等待重试'
 if(row.expires_at&&Date.parse(row.expires_at)-Date.now()<=thresholdFor(row)*86400000)return '进入续签期'
 return st?.completed_at?'上次续签成功':'等待检查'
}
function stageLabel(v?:string){return v==='ok'?'成功':v==='failed'?'失败，待重试':v==='pending'?'待处理':v==='skipped'?'未配置':'未记录'}
function renewalTime(value?:string){return value?formatDate(value):'—'}
async function refreshRenewalDetail(){try{records.value=asList(await api.listCertificates())}catch(error){message.error(error instanceof Error?error.message:'读取续签状态失败')}}

const loading = ref(false)
const downloadingDomain = ref('')
const loadError = ref('')
const showCertEdit = ref(false)
const editCertDomain = ref('')
const replaceUnreadableSSH=ref(false)
const editHasUnreadableSSH=computed(()=>!!records.value.find(row=>row.domain===editCertDomain.value)?.export_credential_error)
const editDNSConfig = ref(0)
const editDNSChanging = ref(false)
const editDNSOriginal = ref(0)
const editDNSLabel = computed(() => {
  if (!editDNSOriginal.value) return '自动匹配（旧证书兼容）'
  const cfg = applyDdnsConfigs.value.find(c => c.id === editDNSOriginal.value)
  return cfg ? (cfg.remark || providerLabel(cfg.provider)) + ' · ' + cfg.root_domain : '已关联凭证 #' + editDNSOriginal.value + '（未列出）'
})
const historyLoading = ref(false)
const deploymentHistory = ref<{id:number;channel:string;operation:string;ok:boolean;created_at:string;detail?:string}[]>([])
const historyError = ref('')
const targetsError=ref('')
let historyRequest=0
const editCertName = ref('')
const editCertSourceHint = ref('')
const editCertImported = ref(false)
const applyAutoRenew = ref(true)
const renewPolicySaving = ref('')
const editImportCert = ref('')
const editImportKey = ref('')
const editCertFileInput = ref<HTMLInputElement | null>(null)
const editKeyFileInput = ref<HTMLInputElement | null>(null)
const editSaving = ref(false)
const editExportSyncing = ref(false)
const applying = ref(false)
const renewingDomain = ref('')
const importing = ref(false)
const showImport = ref(false)
const showApply = ref(false)

const applyExportForm = reactive<CertExportFormModel>(emptyExportForm())
const importExportForm = reactive<CertExportFormModel>(emptyExportForm())
const editExportForm = reactive<CertExportFormModel>(emptyExportForm())
const editBaseline=ref('')
function editSnapshot(){return JSON.stringify({name:editCertName.value.trim(),dns:editDNSConfig.value,export:manualOnly ? undefined : exportPayload(editExportForm),cert:editImportCert.value,key:editImportKey.value,repair:replaceUnreadableSSH.value})}
const editDirty=computed(()=>editSnapshot()!==editBaseline.value)
function openAssociatedCertificate(domain:string){const row=records.value.find(r=>r.domain===domain);if(!row){message.warning('未找到关联证书，请刷新列表');return}if(showCertEdit.value&&(editDirty.value||editSaving.value||editExportSyncing.value)){message.warning('请先保存或关闭当前证书详情');return}showSSHHosts.value=false;editCert(row)}
const certExportHints = ref<CertExportPathHints | null>(null)

const showSSHHosts=ref(false)
const sshHosts=ref<SSHHostRecord[]>([])
async function loadSSHHosts(){try{sshHosts.value=asList(await api.listSSHHosts())}catch{sshHosts.value=[]}}
const certExportFieldProps = computed(() => ({
  hosts:sshHosts.value,
  onManageHosts:()=>{showSSHHosts.value=true},
  deployKind: certExportHints.value?.deploy_kind ?? 'generic',
  runAsRoot: certExportHints.value?.run_as_root ?? false,
  suggestedExportTargets: certExportHints.value?.suggested_export_targets ?? [],
}))

const applyModalWidth = computed(() => {
  if (applyStep.value === 4) return 'min(720px, 96vw)'
  if (applyStep.value === 1 || applyStep.value === 3) return 'min(820px, 94vw)'
  return 'min(640px, 92vw)'
})

const applyModalContentStyle = computed(() => ({
  paddingTop: '4px',
  paddingBottom: '4px',
  minHeight: '0',
  flex: '1 1 auto',
  overscrollBehavior: 'contain' as const,
  overflowY: 'auto' as const,
}))
const caOptions = ref<CertificateCAOption[]>([])
const applyCAOptions = [
  { value: 'letsencrypt', label: "Let's Encrypt" },
  { value: 'letsencrypt-staging', label: "Let's Encrypt 测试" },
  { value: 'zerossl', label: 'ZeroSSL' },
  { value: 'google', label: 'Google Trust Services' },
  { value: 'sslcom', label: 'SSL.com' },
  { value: 'freessl', label: 'FreeSSL / LiteSSL' },
  { value: 'buypass', label: 'Buypass' },
  { value: 'buypass-test', label: 'Buypass 测试' },
  { value: 'actalis', label: 'Actalis' },
  { value: 'custom', label: '自定义 ACME' },
]
const applyCA = ref('letsencrypt')
const zerosslApiKey = ref('')
const zerosslEabKid = ref('')
const zerosslEabHmac = ref('')
const googleEabKid = ref('')
const googleEabHmac = ref('')
const sslcomEabKid = ref('')
const sslcomEabHmac = ref('')
const freesslEabKid = ref('')
const freesslEabHmac = ref('')
const actalisEabKid = ref('')
const actalisEabHmac = ref('')
const customAcmeDirectoryUrl = ref('')
const applyEmail = ref('')
const savedAcmeEmail = ref('')
const applyCertName = ref('')
const applyDomainsText = ref('')
const applyStep = ref<1 | 2 | 3 | 4>(1)
const applyDdnsConfigId = ref<number | null>(null)
const applyDnsMode = ref<'inline' | 'saved'>('inline')
const applyInlineProvider = ref('cloudflare')
const applyInlineToken = ref('')
const applyInlineTokenId = ref('')
const applyInlineSecret = ref('')
const applySaveDnsProfile = ref(false)
const applyDnsProfileRemark = ref('')
const applyError = ref('')
const applyLogLines = ref<{ level: string; text: string }[]>([])
const applyResult = ref<CertificateJobDone | null>(null)
const applyFinished = ref(false)
const applyStreaming = ref(false)
let applyEventSource: EventSource | null = null
const applyJobId=ref('')
const applyReplaceDomain=ref('')
const applyCancelBusy=ref(false)
const applyCancelRequested=ref(false)
const applyRestored=ref(false)
const applyElapsed=ref(0)
const applyStatusHint=ref('')
let applyStatusTimer: ReturnType<typeof setTimeout>|undefined
let applyStatusGeneration=0
const applySessionKey='fonu.certificate.activeJob'
function rememberApplyJob(id:string){try{if(id)sessionStorage.setItem(applySessionKey,id);else sessionStorage.removeItem(applySessionKey)}catch{/* storage unavailable */}}
function savedApplyJob(){try{return sessionStorage.getItem(applySessionKey)||''}catch{return ''}}
const ddnsConfigs = ref<DDNSConfig[]>([])
const applyDdnsConfigs = computed(() => ddnsConfigs.value)
const applyProviderOptions = computed(() =>
  Object.entries(providerMap).map(([value, meta]) => ({ value, label: meta.label })),
)
const applyInlineNeedsSecret = computed(
  () =>
    applyInlineProvider.value === 'alidns' ||
    applyInlineProvider.value === 'tencentcloud' ||
    applyInlineProvider.value === 'volcengine' ||
    applyInlineProvider.value === 'huaweicloud' ||
    applyInlineProvider.value === 'baiducloud' ||
    applyInlineProvider.value === 'dnshe',
)
const applyInlineCredentialLabel = computed(() => {
  switch (applyInlineProvider.value) {
    case 'dnspod':
      return 'Token'
    case 'alidns':
      return 'AccessKey ID'
    case 'tencentcloud':
      return 'SecretId'
    case 'volcengine':
      return 'AccessKey ID'
    case 'baiducloud':
    case 'huaweicloud':
      return 'Access Key ID'
    case 'dnshe':
      return 'API Key'
    default:
      return 'API Token'
  }
})
const applyInlineCredentialPlaceholder = computed(() => {
  switch (applyInlineProvider.value) {
    case 'cloudflare':
      return 'Cloudflare API Token（需含 Zone DNS 编辑权限）'
    default:
      return '请填写凭证'
  }
})
const applyInlineSecretLabel = computed(() => {
  switch (applyInlineProvider.value) {
    case 'alidns':
      return 'AccessKey Secret'
    case 'tencentcloud':
      return 'SecretKey'
    case 'volcengine':
      return 'Secret Access Key'
    case 'baiducloud':
    case 'huaweicloud':
      return 'Secret Access Key'
    case 'dnshe':
      return 'API Secret'
    default:
      return 'Secret'
  }
})
const applyInlineSecretPlaceholder = computed(() => applyInlineSecretLabel.value)
const canSubmitApply = computed(() => {
  if (applyDnsMode.value === 'saved') {
    return applyDdnsConfigs.value.length > 0 && applyDdnsConfigId.value != null
  }
  if (applyInlineProvider.value === 'dnspod') {
    return applyInlineTokenId.value.trim() !== '' && applyInlineToken.value.trim() !== ''
  }
  if (applyInlineNeedsSecret.value && applyInlineProvider.value !== 'dnspod') {
    return applyInlineToken.value.trim() !== '' && applyInlineSecret.value.trim() !== ''
  }
  return applyInlineToken.value.trim() !== ''
})
const certFileInput = ref<HTMLInputElement | null>(null)
const keyFileInput = ref<HTMLInputElement | null>(null)
const importMode = ref<ImportMode>('file')
const bundleFiles=ref<{name:string;data:string;size:number}[]>([])
const bundlePairs=ref<Awaited<ReturnType<typeof api.previewCertificateBundle>>['pairs']>([])
const selectedPairs=ref<number[]>([]),bundleWarnings=ref<string[]>([])
const bundleImported=ref<number[]>([]),bundleFailures=ref<Record<number,string>>({}),importResult=ref('')
const bundlePassword=ref(''),bundleReadError=ref(''),bundleReading=ref(false)
let bundleRevision=0
let previewTimer:ReturnType<typeof setTimeout>|undefined
let importSession=0
const importPreview=ref<CertImportPreview|null>(null)
const previewBusy=ref(false)
const previewError=ref('')
let previewRevision=0
const importForm = ref({
  certificate: '',
  private_key: '',
  cert_path: '',
  key_path: '',
})
const searchQuery = ref('')
const statusFilter = ref('all')
const issuerFilter = ref('all')

const statusFilterOptions = [
  { label: '全部状态', value: 'all' },
  { label: '正常', value: 'ok' },
  { label: '即将过期', value: 'expiring' },
  { label: '已过期', value: 'expired' },
  { label: '异常', value: 'error' },
]

const providerMap: Record<string, { label: string; icon: string }> = {
  cloudflare: { label: 'Cloudflare', icon: cloudflareIcon },
  dnspod: { label: 'DNSPod', icon: dnspodIcon },
  alidns: { label: '阿里云 DNS', icon: aliyunIcon },
  tencentcloud: { label: '腾讯云 DNS', icon: tencentcloudIcon },
  volcengine: { label: '火山引擎 DNS', icon: volcengineIcon },
  huaweicloud: { label: '华为云 DNS', icon: huaweicloudIcon },
  baiducloud: { label: '百度云 DNS', icon: baiducloudIcon },
  dnshe: { label: 'DNSHE', icon: dnsheIcon },
}

const caLogoMap: Record<string, string> = {
  letsencrypt: letsencryptLogo,
  'letsencrypt-staging': letsencryptLogo,
  zerossl: zerosslLogo,
  buypass: buypassLogo,
  'buypass-test': buypassLogo,
  google: googleLogo,
  sslcom: sslcomLogo,
  freessl: freesslLogo,
  actalis: actalisLogo,
}

const caCardMeta: Record<string, { title: string; sub: string }> = {
  letsencrypt: { title: "Let's Encrypt", sub: '免费 · 自动续期' },
  'letsencrypt-staging': { title: "Let's Encrypt 测试", sub: '测试环境 · 不进信任链' },
  zerossl: { title: 'ZeroSSL', sub: '免费 · 稳定' },
  buypass: { title: 'Buypass', sub: '免费 · 不支持通配符' },
  'buypass-test': { title: 'Buypass 测试', sub: '测试环境 · 不进信任链' },
  google: { title: 'Google Trust', sub: '免费 · 大厂背书' },
  sslcom: { title: 'SSL.com', sub: '免费 · 备用' },
  freessl: { title: 'FreeSSL', sub: '免费 · 国内速度好' },
  actalis: { title: 'Actalis', sub: '免费 · 单域名 · 90 天' },
  custom: { title: '自定义 ACME', sub: '任意 ACME v2 服务器' },
}

function providerLabel(v: string) {
  return providerMap[v]?.label ?? v
}

function providerIcon(v: string) {
  return providerMap[v]?.icon ?? ''
}

function caCardTitle(value: string) {
  return caCardMeta[value]?.title ?? caOptions.value.find((o) => o.value === value)?.label ?? value
}

function caCardSub(value: string) {
  return caCardMeta[value]?.sub ?? 'ACME 证书'
}

function caLogo(value: string) {
  return caLogoMap[value] ?? ''
}

function ddnsManagedZones(cfg: DDNSConfig): string[] {
  const zones = new Set<string>()
  const add = (zone?: string) => {
    const value = zone?.trim().toLowerCase().replace(/^\*\./, '')
    if (value) zones.add(value)
  }
  add(cfg.root_domain)
  for (const name of cfg.record_names ?? []) {
    add(name)
  }
  if (zones.size === 0 && cfg.record_name) {
    add(cfg.record_name)
  }
  return [...zones]
}

function ddnsRecordCount(cfg: DDNSConfig) {
  if (cfg.domain_records?.length) return cfg.domain_records.length
  if (cfg.record_names?.length) return cfg.record_names.length
  return cfg.record_name ? 1 : 0
}

function ddnsTaskSummary(cfg: DDNSConfig) {
  const zones = ddnsManagedZones(cfg)
  const zone = zones[0] ?? cfg.root_domain
  if (!zone) return '未配置域名'
  const count = ddnsRecordCount(cfg)
  return count > 0 ? `${zone}（共 ${count} 条记录）` : zone
}

type CertLifeStatus = 'ok' | 'expiring' | 'expired' | 'error'

function certLifeStatus(row: CertificateRecord): CertLifeStatus {
  if (!row.expires_at || !Number.isFinite(Date.parse(row.expires_at))) return 'error'
  const remaining=Date.parse(row.expires_at)-Date.now()
  if(remaining<=0)return 'expired'
  if(row.status==='error'||row.export_credential_error||pendingRenewal(row)||row.auto_renew&&row.renewal?.issue_error||row.export?.enabled&&row.export.last_error||row.export?.ssh?.enabled&&row.export.ssh.last_error)return 'error'
  if(remaining<=thresholdFor(row)*86400000)return 'expiring'
  return 'ok'
}

function certLifeLabel(status: CertLifeStatus) {
  if (status === 'expiring') return '即将过期'
  if (status === 'expired') return '已过期'
  if (status === 'error') return '异常'
  return '正常'
}

function certLifeTagType(status: CertLifeStatus): 'success' | 'warning' | 'error' | 'default' {
  if (status === 'expiring') return 'warning'
  if (status === 'expired' || status === 'error') return 'error'
  return 'success'
}

function certDisplayName(domain: string) {
  const base = domain.replace(/^\*\./, '').split('.')[0]
  return base || domain
}

function certSubtitle(row: CertificateRecord) {
  const domains = row.domains?.length ? row.domains : [row.domain]
  if (row.wildcard || domains.some((d) => d.startsWith('*.'))) return '通配符证书'
  if (domains.length > 1) return '多域名证书'
  return '主证书'
}

function issuerFilterOptionsComputed() {
  const issuers = new Set<string>()
  for (const row of records.value) {
    issuers.add(row.acme_ca || 'unknown')
  }
  const options = [{ label: '全部颁发机构', value: 'all' }]
  for (const value of issuers) {
    options.push({ label: caLabel(value), value })
  }
  return options
}

const issuerFilterOptions = computed(() => issuerFilterOptionsComputed())

const normalCount = computed(() => records.value.filter((r) => certLifeStatus(r) === 'ok').length)
const expiringCount = computed(() => records.value.filter((r) => certLifeStatus(r) === 'expiring').length)
const expiredCount = computed(() => records.value.filter((r) => certLifeStatus(r) === 'expired').length)
const certificateStats = computed(() => [
  { key: 'all', label: '证书总数', count: records.value.length, icon: FolderOpenOutline, tone: 'blue' },
  { key: 'ok', label: '正常', count: normalCount.value, icon: CheckmarkCircleOutline, tone: 'green' },
  { key: 'expiring', label: '即将到期', count: expiringCount.value, icon: AlertCircleOutline, tone: 'amber' },
  { key: 'expired', label: '已过期', count: expiredCount.value, icon: CloseCircleOutline, tone: 'red' },
  { key: 'error', label: '异常', count: records.value.filter(r => certLifeStatus(r) === 'error').length, icon: AlertCircleOutline, tone: 'red' },
])
function deploymentLabel(row: CertificateRecord) {
  if(row.export_credential_error)return '部署凭据失效'
  const local = row.export?.enabled ? (row.export.last_error ? '本地失败' : row.export.last_sync_at ? '本地已同步' : '本地待同步') : ''
  const ssh = row.export?.ssh?.enabled ? (row.export.ssh.last_error ? 'SSH 失败' : row.export.ssh.last_sync_at ? 'SSH 已同步' : 'SSH 待同步') : ''
  return [local, ssh].filter(Boolean).join(' · ') || '未配置'
}

const filteredRecords = computed(() => {
  let list = records.value
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter((row) => {
      const hay = [row.domain, row.name || '', certDisplayName(row.domain), certSubtitle(row), ...(row.domains ?? []), caLabel(row.acme_ca)]
        .join(' ')
        .toLowerCase()
      return hay.includes(q)
    })
  }
  if (statusFilter.value !== 'all') {
    list = list.filter((row) => certLifeStatus(row) === statusFilter.value)
  }
  if (issuerFilter.value !== 'all') {
    list = list.filter((row) => (row.acme_ca || 'unknown') === issuerFilter.value)
  }
  return list
})

function caLabel(value?: string) {
  return caOptions.value.find((o) => o.value === value)?.label ?? (value === 'imported' ? '手动导入' : value || '-')
}

function renderDomainTags(row: CertificateRecord) {
  const domains = row.domains?.length ? row.domains : [row.domain]
  const visible = domains.slice(0, 2)
  const extra = domains.length - visible.length
  const tags: VNode[] = visible.map((domain) =>
    h('span', { class: 'cert-domain-tag', title: domain }, domain),
  )
  if (extra > 0) {
    tags.push(h(NTag, { size: 'small', round: true, bordered: false }, () => `+${extra}`))
  }
  return h('div', { class: 'table-tags' }, tags)
}

function renderIssuer(row: CertificateRecord) {
  const label = caLabel(row.acme_ca)
  const logo = caLogo(row.acme_ca || '')
  const icon = logo
    ? h('span', { class: 'issuer-logo' }, [h('img', { src: logo, alt: label })])
    : h(
        'span',
        { class: `issuer-badge issuer-badge--${issuerTone(row.acme_ca)}` },
        label.slice(0, 1).toUpperCase(),
      )
  return h('div', { class: 'issuer-cell' }, [icon, h('span', { class: 'issuer-cell__label' }, label)])
}

function issuerTone(ca?: string) {
  if (ca === 'letsencrypt' || ca === 'letsencrypt-staging') return 'le'
  if (ca === 'zerossl') return 'zero'
  if (ca === 'buypass' || ca === 'buypass-test') return 'buypass'
  if (ca === 'google') return 'google'
  if (ca === 'sslcom') return 'sslcom'
  if (ca === 'freessl') return 'freessl'
  if (ca === 'actalis') return 'actalis'
  if (ca === 'custom') return 'custom'
  if (ca === 'imported') return 'imported'
  return 'default'
}

const applyEmailValidationStatus = computed(() => {
  const email = applyEmail.value.trim()
  if (!email) return undefined
  return isValidAcmeEmail(email) ? undefined : 'error'
})

const applyEmailFieldFeedback = computed(() => {
  const email = applyEmail.value.trim()
  if (!email) {
    if (savedAcmeEmail.value) return ''
    return '未配置默认邮箱时请填写，或在设置 → ACME 账户中配置'
  }
  const err = validateAcmeEmailMessage(email)
  if (err && err.includes('请先填写')) {
    return '邮箱格式不正确，请填写类似 admin@example.com 的地址'
  }
  return err || ''
})

function validateApplyEmail() {
  const email = applyEmail.value.trim()
  if (!email) {
    if (savedAcmeEmail.value) return ''
    return '请填写账户邮箱，或在设置 → ACME 账户中配置默认邮箱'
  }
  const err = validateAcmeEmailMessage(email)
  if (err && err.includes('请先填写')) {
    return '邮箱格式不正确，请填写类似 admin@example.com 的地址'
  }
  return err
}

function validateApplyCA(domains: string[]) {
  if (applyCA.value === 'buypass' || applyCA.value === 'buypass-test') {
    if (domains.some((d) => d.startsWith('*.'))) {
      return 'Buypass 不支持通配符证书'
    }
    if (domains.length > 5) {
      return 'Buypass 单张证书最多支持 5 个域名'
    }
  }
  if (applyCA.value === 'actalis') {
    if (domains.some((d) => d.startsWith('*.'))) {
      return 'Actalis 不支持通配符证书（免费套餐仅支持单域名）'
    }
    if (domains.length > 5) {
      return 'Actalis 单张证书最多支持 5 个域名'
    }
    if (!actalisEabKid.value.trim() || !actalisEabHmac.value.trim()) {
      return '请先在设置中配置 Actalis EAB Kid 和 Hmac（actalis.com 客户区获取）'
    }
  }
  if (applyCA.value === 'custom' && !customAcmeDirectoryUrl.value.trim()) {
    return '请先在设置中配置自定义 ACME Directory URL'
  }
  if (applyCA.value === 'zerossl' && (!zerosslEabKid.value.trim() || !zerosslEabHmac.value.trim())) {
    return '请先在设置中配置 ZeroSSL EAB Kid 和 Hmac'
  }
  if (applyCA.value === 'google' && (!googleEabKid.value.trim() || !googleEabHmac.value.trim())) {
    return '请先在设置中配置 Google Trust Services EAB Kid 和 Hmac'
  }
  if (applyCA.value === 'sslcom' && (!sslcomEabKid.value.trim() || !sslcomEabHmac.value.trim())) {
    return '请先在设置中配置 SSL.com EAB Kid 和 Hmac'
  }
  if (applyCA.value === 'freessl' && (!freesslEabKid.value.trim() || !freesslEabHmac.value.trim())) {
    return '请先在设置中配置 FreeSSL EAB Kid 和 Hmac'
  }
  return ''
}

const columns: DataTableColumns<CertificateRecord> = [
  {
    title: '证书名称',
    key: 'domain',
    minWidth: 130,
    render: (row) =>
      h('div', { class: 'cert-name-cell' }, [
        h('div', { class: 'cert-name-cell__title' }, row.name?.trim() || certDisplayName(row.domain)),
        h('div', { class: 'cert-name-cell__sub' }, certSubtitle(row)),
      ]),
  },
  {
    title: '关联域名',
    key: 'domains',
    minWidth: 200,
    render: (row) => renderDomainTags(row),
  },
  {
    title: '颁发机构',
    key: 'acme_ca',
    minWidth: 140,
    render: (row) => renderIssuer(row),
  },
  {
    title: '状态',
    key: 'status',
    width: 108,
    render: (row) => {
      const life = certLifeStatus(row)
      return h(
        NTag,
        { size: 'small', round: true, bordered: false, type: certLifeTagType(life) },
        () => certLifeLabel(life),
      )
    },
  },
  {
    title: '到期时间',
    key: 'expires_at',
    minWidth: 170,
    render: (row) => {
      if (!row.expires_at) return h('span', { class: 'text-muted' }, '-')
      const daysText = remainingTime(row)
      return h('div', { class: 'expire-cell' }, [
        h('div', { class: 'expire-cell__date' }, formatDate(row.expires_at)),
        h('div', { class: 'expire-cell__days' }, daysText),
      ])
    },
  },
  {
    title: '自动续签',
    key: 'auto_renew',
    width: 100,
    render: (row) => row.acme_ca==='imported'?h('span',{class:'text-muted',title:'导入证书需手动更换'},'—'):h(NSwitch,{size:'small','aria-label':'自动续签：'+row.domain,value:row.auto_renew,loading:renewPolicySaving.value===row.domain,disabled:!!renewPolicySaving.value,'onUpdate:value':(v:boolean)=>setAutoRenew(row,v)}),
  },
  {
    title: '操作',
    key: 'actions',
    width: 168,
    fixed: 'right',
    render: (row) => {
      const canDownload = row.status !== 'error' || !!row.expires_at
      return renderTableRowActions([
        {
          label: '详情',
          onClick: () => editCert(row),
        },
        {
          label: '续签',
          show: row.acme_ca !== 'imported',
          onClick: () => confirmRenew(row),
        },
        {
          label: '下载',
          show: canDownload,
          onClick: () => downloadCert(row, 'zip'),
        },
        {
          label: '删除',
          type: 'error',
          onClick: () => confirmDelete(row),
        },
      ])
    },
  },
]

async function setAutoRenew(row: CertificateRecord, enabled: boolean) {
  if (renewPolicySaving.value) return
  renewPolicySaving.value = row.domain
  try {
    const updated = await api.setCertificateAutoRenew(row.domain, enabled)
    records.value = records.value.map(r => r.id === updated.id ? updated : r)
    message.success('续签策略已保存')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally { renewPolicySaving.value = '' }
}

async function downloadCert(row: CertificateRecord, part: 'zip' | 'cert' | 'key') {
  downloadingDomain.value = row.domain
  try {
    await api.downloadCertificate(row.domain, part)
    message.success(part === 'zip' ? '证书包已下载' : '文件已下载')
  } catch (error) {
    message.error(error instanceof Error ? error.message : '下载失败')
  } finally {
    downloadingDomain.value = ''
  }
}

function confirmRenew(row: CertificateRecord) {
  if (row.acme_ca === 'imported'&&!pendingRenewal(row)) {
    message.warning('导入的证书无法续签，可在编辑中更换证书与私钥')
    return
  }
  const domains = row.domains?.length ? row.domains.join('、') : row.domain
  dialog.warning({
    title: pendingRenewal(row)?'重试证书同步':'续签证书',
    content: pendingRenewal(row)?'证书已经签发，本次只重试尚未完成的网关发布或部署，不重新申请证书。':`确定续签 ${domains} 的证书？系统将使用关联或匹配的 DNS 凭证完成验证。`,
    positiveText: pendingRenewal(row)?'重试':'续签',
    negativeText: '取消',
    onPositiveClick: async () => {
      renewingDomain.value = row.domain
      try {
        const record = await api.renewCertificate(row.domain, row.acme_ca || 'letsencrypt')
        records.value = [record, ...records.value.filter((r) => r.id !== record.id)]
        if(pendingRenewal(record))message.warning('仍有待完成的部署阶段，请查看状态')
        else message.success(pendingRenewal(row)?'证书部署完成':'证书续签成功')
        if(showCertEdit.value&&editCertDomain.value===row.domain)void refreshDeploymentHistory(row.domain)
      } catch (error) {
        message.error(error instanceof Error ? error.message : '续签失败')
        await refreshRenewalDetail()
        if(showCertEdit.value&&editCertDomain.value===row.domain)void refreshDeploymentHistory(row.domain)
      } finally {
        renewingDomain.value = ''
      }
    },
  })
}

function editCert(row: CertificateRecord) {
  editCertDomain.value = row.domain
  replaceUnreadableSSH.value=false
  editDNSConfig.value = row.dns_config_id ?? 0
  editDNSOriginal.value = editDNSConfig.value
  editDNSChanging.value = false
  deploymentHistory.value = []
  historyError.value = ''
  void refreshDeploymentHistory(row.domain)
  editCertName.value = row.name?.trim() || certDisplayName(row.domain)
  editCertImported.value = row.acme_ca === 'imported'
  editImportCert.value = ''
  editImportKey.value = ''
  editCertSourceHint.value = certSourceDir(certExportHints.value?.certs_dir ?? '', row)
  Object.assign(editExportForm, loadExportFormFromSettings(row.export))
  if(row.export_credential_error){
   // Do not let the form advertise unreadable credentials as reusable.
   const clean=loadExportFormFromSettings({...row.export!,ssh:{...row.export!.ssh!,has_password:false,has_private_key:false,has_passphrase:false,has_proxy_password:false}})
   Object.assign(editExportForm,clean)
  }
  editBaseline.value=editSnapshot()
  showCertEdit.value = true
}

async function onEditCertFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  editImportCert.value = await file.text()
}

async function onEditKeyFile(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  editImportKey.value = await file.text()
}

const deploymentTargets=ref<Awaited<ReturnType<typeof api.listCertificateDeploymentTargets>>>([])
async function refreshDeploymentHistory(domain: string) {
  if (manualOnly) return
  const request=++historyRequest
  historyLoading.value=true
  historyError.value=''
  targetsError.value=''
  deploymentTargets.value=[]
  const [history,targets]=await Promise.allSettled([api.listCertificateDeployments(domain),api.listCertificateDeploymentTargets(domain)])
  if(request!==historyRequest || editCertDomain.value!==domain)return
  if(history.status==='fulfilled')deploymentHistory.value=asList(history.value)
  else historyError.value=history.reason instanceof Error?history.reason.message:'读取部署历史失败'
  if(targets.status==='fulfilled')deploymentTargets.value=asList(targets.value)
  else targetsError.value=targets.reason instanceof Error?targets.reason.message:'读取部署目标失败'
  historyLoading.value=false
}
function closeCertDetail(){if(editSaving.value||editExportSyncing.value)return;if(editDirty.value){dialog.warning({title:'放弃未保存修改？',content:'本次修改尚未保存。',positiveText:'放弃',negativeText:'继续编辑',onPositiveClick:()=>{showCertEdit.value=false}})}else showCertEdit.value=false}
async function saveCertEdit() {
  if (!editCertDomain.value || editExportSyncing.value || editSaving.value) return
  if(!manualOnly&&editHasUnreadableSSH.value&&!replaceUnreadableSSH.value){message.warning('请确认替换无法解密的 SSH 凭据');return}
  const certPEM = editImportCert.value.trim()
  const keyPEM = editImportKey.value.trim()
  if (editCertImported.value && ((certPEM && !keyPEM) || (!certPEM && keyPEM))) {
    message.warning('更换证书需同时填写证书与私钥，或全部留空')
    return
  }
  editSaving.value = true
  try {
    const updated = await api.updateCertificate(editCertDomain.value, {
      name: editCertName.value.trim(),
      ...(!editCertImported.value && editDNSConfig.value !== editDNSOriginal.value ? {dns_config_id:editDNSConfig.value}:{}),
      export: manualOnly ? undefined : {...exportPayload(editExportForm),replace_unreadable_ssh:replaceUnreadableSSH.value},
      ...(editCertImported.value && certPEM && keyPEM
        ? { certificate: certPEM, private_key: keyPEM }
        : {}),
    })
    records.value = records.value.map((r) => (r.id === updated.id ? updated : r))
    Object.assign(editExportForm, loadExportFormFromSettings(updated.export))
    editDNSOriginal.value=updated.dns_config_id??0
    editDNSConfig.value=editDNSOriginal.value
    editDNSChanging.value=false
    editImportCert.value='';editImportKey.value='';replaceUnreadableSSH.value=false
    editBaseline.value=editSnapshot()
    message.success('已保存')
    void refreshDeploymentHistory(editCertDomain.value)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '保存失败')
  } finally {
    editSaving.value = false
  }
}

async function syncEditCertExport() {
  if (!editCertDomain.value || editSaving.value || editExportSyncing.value) return
  if(editDirty.value){message.warning('请先保存修改再部署');return}
  editExportSyncing.value = true
  try {
    const updated = await api.syncCertificateExport(editCertDomain.value)
    records.value = records.value.map((r) => (r.id === updated.id ? updated : r))
    Object.assign(editExportForm, loadExportFormFromSettings(updated.export))
    editBaseline.value=editSnapshot()
    if(pendingRenewal(updated))message.warning('仍有待完成的部署阶段，请查看状态')
    else message.success('已同步到目标目录')
    void refreshDeploymentHistory(editCertDomain.value)
  } catch (error) {
    message.error(error instanceof Error ? error.message : '同步失败')
    void refreshDeploymentHistory(editCertDomain.value)
    void refreshRenewalDetail()
  } finally {
    editExportSyncing.value = false
  }
}

function confirmDelete(row: CertificateRecord) {
  dialog.error({
    title: '删除证书',
    content: `确定删除 ${row.domain} 的证书？Fonu 内部证书文件将被移除${manualOnly ? '' : '，外部本地和 SSH 部署文件将保留'}。使用该证书的 HTTPS 代理可能失效。`,
    positiveText: '删除',
    negativeText: '取消',
    positiveButtonProps: { type: 'error' },
    onPositiveClick: async () => {
      try {
        await api.deleteCertificate(row.domain)
        records.value = records.value.filter((r) => r.id !== row.id)
        message.success('证书已删除')
      } catch (error) {
        message.error(error instanceof Error ? error.message : '删除失败')
      }
    },
  })
}

function parseDomainsInput(text: string) {
  return text
    .split(/[\n,]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

function syncCertNameFromDomains() {
  if (applyCertName.value.trim()) return
  const first = parseDomainsInput(applyDomainsText.value)[0]
  if (!first) return
  applyCertName.value = first.replace(/^\*\./, '').split('.')[0] ?? ''
}

function selectVerificationChannel(cfg: DDNSConfig) {
  applyDdnsConfigId.value = cfg.id
}

function resetApplyWizard() {
  applyReplaceDomain.value='';applyRestored.value=false;applyJobId.value='';applyCancelRequested.value=false;applyStatusHint.value='';applyElapsed.value=0
  applyAutoRenew.value = true
  applyStep.value = 1
  applyCertName.value = ''
  applyDomainsText.value = ''
  applyDdnsConfigId.value = null
  applyDnsMode.value = 'inline'
  applyInlineProvider.value = 'cloudflare'
  applyInlineToken.value = ''
  applyInlineTokenId.value = ''
  applyInlineSecret.value = ''
  applySaveDnsProfile.value = false
  applyDnsProfileRemark.value = ''
  Object.assign(applyExportForm, emptyExportForm())
  applyCA.value = 'letsencrypt'
  applyEmail.value = ''
  applyError.value = ''
  resetApplyProgress()
}

function goApplyStep1() {
  applyStep.value = 1
  applying.value = false
  applyError.value = ''
}

function goApplyStep2() {
  applyError.value = ''
  if (!applyCertName.value.trim()) {
    applyError.value = '请填写证书名称'
    return
  }
  const domains = parseDomainsInput(applyDomainsText.value)
  if (domains.length === 0) {
    applyError.value = '请填写至少一个域名'
    return
  }
  const emailError = validateApplyEmail()
  if (emailError) {
    applyError.value = emailError
    message.warning(emailError)
    return
  }
  const caError = validateApplyCA(domains)
  if (caError) {
    applyError.value = caError
    return
  }
  if (applyDnsMode.value==='saved' && applyDdnsConfigs.value.some(c=>c.id===applyDdnsConfigId.value)) {
    // Keep the user's existing DNS binding when editing or going back.
  } else if (applyDdnsConfigs.value.length === 1) {
    applyDdnsConfigId.value = applyDdnsConfigs.value[0].id
    applyDnsMode.value = 'saved'
  } else {
    applyDdnsConfigId.value = null
    applyDnsMode.value = 'inline'
  }
  applyStep.value = 2
}

async function loadCAOptions() {
  const [options, settings, ddns] = await Promise.all([
    api.listCertificateCAOptions(),
    api.getSettings(),
    api.listDDNSForACME(),
  ])
  caOptions.value = options
  ddnsConfigs.value = ddns
  renewalThreshold.value=Number(settings.cert_renew_threshold_days)||30
  const storedEmail = (settings.acme_email ?? '').trim()
  savedAcmeEmail.value = isValidAcmeEmail(storedEmail) ? storedEmail : ''
  zerosslApiKey.value = settings.zerossl_api_key ?? ''
  zerosslEabKid.value = settings.zerossl_eab_kid ?? ''
  zerosslEabHmac.value = settings.zerossl_eab_hmac_key ?? ''
  googleEabKid.value = settings.google_eab_kid ?? ''
  googleEabHmac.value = settings.google_eab_hmac ?? ''
  sslcomEabKid.value = settings.sslcom_eab_kid ?? ''
  sslcomEabHmac.value = settings.sslcom_eab_hmac ?? ''
  freesslEabKid.value = settings.freessl_eab_kid ?? ''
  freesslEabHmac.value = settings.freessl_eab_hmac ?? ''
  actalisEabKid.value = settings.actalis_eab_kid ?? ''
  actalisEabHmac.value = settings.actalis_eab_hmac ?? ''
  customAcmeDirectoryUrl.value = settings.custom_acme_directory_url ?? ''
}

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    records.value = asList(await api.listCertificates())
  } catch (error) {
    loadError.value = error instanceof Error ? error.message : '请检查 Fonu 服务是否正常运行'
  } finally {
    loading.value = false
  }
  loadCAOptions().catch(() => {})
  if (manualOnly) return
  loadExportPathHints().catch(() => {})
  void loadSSHHosts()
}

async function loadExportPathHints() {
  try {
    certExportHints.value = await api.getCertificateExportPaths()
  } catch {
    certExportHints.value = null
  }
}

async function openApply() {
  if(applyJobId.value&&!applyFinished.value){showApply.value=true;return}
  try{const active=await api.activeCertificateJob();if(active.job_id){resumeApplyJob(active.job_id);return}}catch{/* show the normal form if lookup fails */}
  resetApplyWizard()
  try {
    await loadCAOptions()
  } catch {
    message.error('加载配置失败')
    return
  }
  showApply.value = true
}

function afterApplyLeave(){if(!applyJobId.value||applyFinished.value)resetApplyWizard()}

async function openReapply(row:CertificateRecord){
  if(applyJobId.value&&!applyFinished.value){message.warning('请先完成当前证书申请');return}
  await openApply();if(applyJobId.value&&!applyFinished.value)return
  if(!showApply.value)return
  showCertEdit.value=false
  applyReplaceDomain.value=row.domain
  applyCertName.value=row.name||certDisplayName(row.domain)
  applyDomainsText.value=(row.domains?.length?row.domains:[row.domain]).join('\n')
  applyCA.value=row.acme_ca||'letsencrypt'
  applyEmail.value=savedAcmeEmail.value
  applyAutoRenew.value=row.auto_renew
  if(row.dns_config_id){applyDnsMode.value='saved';applyDdnsConfigId.value=row.dns_config_id}
}

function stopApplyStream() {
  applyStatusGeneration++;if(applyStatusTimer)clearTimeout(applyStatusTimer);applyStatusTimer=undefined
  applyEventSource?.close()
  applyEventSource = null
  applyStreaming.value = false
}

function appendApplyLog(level: string, text: string) {
  applyLogLines.value.push({ level, text })
  if (applyLogLines.value.length > 300) {
    applyLogLines.value = applyLogLines.value.slice(-250)
  }
}

function handleApplyJobEvent(ev: CertificateJobEvent) {
  if (ev.type === 'log' && ev.message) {
    appendApplyLog(ev.level || 'info', ev.message)
    return
  }
  if (ev.type === 'done' && ev.result && !applyFinished.value) {
    applyResult.value = ev.result
    applyFinished.value = true
    rememberApplyJob('');applyCancelRequested.value=false
    stopApplyStream()
    if (ev.result.ok) {
      const appliedEmail = applyEmail.value.trim()
      if (isValidAcmeEmail(appliedEmail)) {
        savedAcmeEmail.value = appliedEmail
      }
      message.success('证书申请成功')
      api.listCertificates().then((list) => {
        records.value = asList(list)
      })
    } else {
      message.error(ev.result.error || '证书申请失败')
      api.listCertificates().then((list) => {
        records.value = asList(list)
      })
    }
  }
}

function startApplyStream(jobId: string) {
  stopApplyStream()
  applyEventSource = new EventSource(api.certificateApplyStreamURL(jobId), { withCredentials: true })
  const generation=applyStatusGeneration
  const onEvent = (event: Event) => {
    if(generation!==applyStatusGeneration)return
    try {
      const ev = JSON.parse((event as MessageEvent).data) as CertificateJobEvent
      handleApplyJobEvent(ev)
    } catch {
      // ignore malformed events
    }
  }
  applyEventSource.addEventListener('log', onEvent)
  applyEventSource.addEventListener('done', onEvent)
  applyEventSource.onerror=()=>{if(generation!==applyStatusGeneration)return;applyStreaming.value=false;applyStatusHint.value='日志连接异常，正在查询任务状态'}
  applyEventSource.onopen=()=>{if(generation!==applyStatusGeneration)return;applyStreaming.value=true;applyStatusHint.value=''}
  applyStreaming.value = true
  const poll=async()=>{
    if(generation!==applyStatusGeneration)return
    try{
      const status=await api.certificateJobStatus(jobId)
      if(generation!==applyStatusGeneration)return
      applyElapsed.value=Math.max(0,Math.floor((Date.now()-Date.parse(status.started_at))/1000))
      applyLogLines.value=status.events.filter(e=>e.type==='log'&&e.message).slice(-300).map(e=>({level:e.level||'info',text:e.message!}))
      const done=status.events.find(e=>e.type==='done')
      if(done){handleApplyJobEvent(done);return}
      if(status.done){handleApplyJobEvent({type:'done',result:{ok:false,error:'任务已结束，请刷新证书列表确认结果'}});return}
    }catch(error){
      if(generation!==applyStatusGeneration)return
      const detail=error instanceof Error?error.message:''
      if(detail.includes('任务不存在或已过期')){handleApplyJobEvent({type:'done',result:{ok:false,error:'任务已中断或记录过期，请检查证书列表后重新申请'}});return}
      applyStatusHint.value='暂时无法获取任务状态，正在重连'
    }
    if(generation===applyStatusGeneration)applyStatusTimer=setTimeout(poll,3000)
  }
  void poll()
}

function resumeApplyJob(id:string){resetApplyWizard();applyStep.value=4;applyRestored.value=true;applyJobId.value=id;rememberApplyJob(id);showApply.value=true;startApplyStream(id)}
async function cancelApplyJob(){
  if(!applyJobId.value||applyCancelBusy.value)return
  applyCancelBusy.value=true
  try{await api.cancelCertificateJob(applyJobId.value);if(!applyFinished.value){applyCancelRequested.value=true;applyStatusHint.value='正在取消并清理 DNS 验证记录'}}
  catch(error){message.warning(error instanceof Error?error.message:'取消申请失败')}
  finally{applyCancelBusy.value=false}
}

function resetApplyProgress() {
  stopApplyStream()
  applyLogLines.value = []
  applyResult.value = null
  applyFinished.value = false
}

async function submitApply() {
  applyError.value = ''
  if (applyAutoRenew.value && applyDnsMode.value === 'inline' && !applySaveDnsProfile.value) { applyStep.value=2; applyError.value = '自动续签需要保存 DNS 凭证，请返回 DNS 验证步骤勾选保存，或关闭自动续签。'; return }
  if (applyDnsMode.value === 'saved') {
    const cfg = applyDdnsConfigs.value.find((c) => c.id === applyDdnsConfigId.value)
    if (!cfg) {
      applyStep.value=2;applyError.value = '请选择 DNS 凭证'
      return
    }
  } else if (!canSubmitApply.value) {
    applyStep.value=2;applyError.value = '请完整填写 DNS API 凭证'
    return
  }
  const domains = parseDomainsInput(applyDomainsText.value)
  if (domains.length === 0) {
    applyError.value = '请填写至少一个域名'
    return
  }
  const emailError = validateApplyEmail()
  if (emailError) {
    applyError.value = emailError
    message.warning(emailError)
    return
  }
  const caError = validateApplyCA(domains)
  if (caError) {
    applyError.value = caError
    return
  }
  applying.value = true
  try {
    const payload =
      applyDnsMode.value === 'saved'
        ? {
            ddns_config_id: Number(applyDdnsConfigId.value),
            domains,
            ca: applyCA.value,
            email: applyEmail.value.trim(),
            name: applyCertName.value.trim(),
            auto_renew: applyAutoRenew.value,
            export: manualOnly ? undefined : exportPayload(applyExportForm),
          }
        : {
            dns: {
              provider: applyInlineProvider.value,
              api_token: applyInlineToken.value.trim(),
              api_token_id: applyInlineTokenId.value.trim(),
              api_secret: applyInlineSecret.value.trim(),
            },
            save_dns_profile: applySaveDnsProfile.value,
            dns_profile_name: applyDnsProfileRemark.value.trim(),
            domains,
            ca: applyCA.value,
            email: applyEmail.value.trim(),
            name: applyCertName.value.trim(),
            auto_renew: applyAutoRenew.value,
            export: manualOnly ? undefined : exportPayload(applyExportForm),
          }
    const { job_id } = await api.applyCertificate({...payload,replace_domain:applyReplaceDomain.value||undefined})
    applyStep.value = 4
    resetApplyProgress()
    applyJobId.value=job_id;applyCancelRequested.value=false;rememberApplyJob(job_id)
    startApplyStream(job_id)
  } catch (error) {
    const text = error instanceof Error ? error.message : '申请失败'
    applyStep.value = 4
    resetApplyProgress()
    applyJobId.value=''
    applyFinished.value = true
    applyResult.value = {
      ok: false,
      error: text,
      domain: domains[0],
    }
    message.error(text)
  } finally {
    applying.value = false
  }
}

function openImport() {
  importSession++
  importMode.value = 'file'
  resetBundle()
  importPreview.value=null
  previewError.value=''
  importForm.value = {
    certificate: '',
    private_key: '',
    cert_path: '',
    key_path: '',
  }
  Object.assign(importExportForm, emptyExportForm())
  showImport.value = true
}

const importReady=computed(()=>importMode.value==='file'?bundleFiles.value.length>0:importMode.value==='path'?!!(importForm.value.cert_path.trim()&&importForm.value.key_path.trim()):!!(importForm.value.certificate.trim()&&importForm.value.private_key.trim()))
const canImport=computed(()=>!importing.value&&!previewBusy.value&&!bundleReading.value&&!previewError.value&&(importMode.value==='file'?!bundleReadError.value&&selectedPairs.value.length>0:!!importPreview.value))
function importSource(){return importMode.value==='path'?{cert_path:importForm.value.cert_path,key_path:importForm.value.key_path}:{certificate:importForm.value.certificate,private_key:importForm.value.private_key}}
function resetBundle(){++bundleRevision;bundleFiles.value=[];bundlePairs.value=[];selectedPairs.value=[];bundleWarnings.value=[];bundleImported.value=[];bundleFailures.value={};importResult.value='';bundlePassword.value='';bundleReadError.value='';bundleReading.value=false}
function schedulePreview(){
 ++previewRevision;importPreview.value=null;bundlePairs.value=[];selectedPairs.value=[];bundleWarnings.value=[];bundleImported.value=[];bundleFailures.value={};importResult.value='';previewError.value='';previewBusy.value=false
 if(previewTimer)clearTimeout(previewTimer)
 if(showImport.value&&importReady.value&&!bundleReading.value&&!importing.value){previewTimer=setTimeout(()=>void previewImport(),300)}
}
watch([importMode,importForm,bundleFiles,bundlePassword],schedulePreview,{deep:true,flush:'sync'})
watch(showImport,v=>{if(!v){importSession++;previewRevision++;if(previewTimer)clearTimeout(previewTimer);importForm.value={certificate:'',private_key:'',cert_path:'',key_path:''};resetBundle();Object.assign(importExportForm,emptyExportForm())}})
async function previewImport(){
 if(!importReady.value||bundleReading.value||importing.value)return
 if(previewTimer)clearTimeout(previewTimer)
 const revision=++previewRevision;previewBusy.value=true;previewError.value='';importPreview.value=null;bundlePairs.value=[];selectedPairs.value=[];bundleImported.value=[];bundleFailures.value={};importResult.value=''
 try{
  if(importMode.value==='file'){
   const data=await api.previewCertificateBundle(bundleFiles.value.map(({name,data})=>({name,data})),bundlePassword.value)
   if(revision===previewRevision&&showImport.value){bundlePairs.value=data.pairs;bundleWarnings.value=data.warnings;const ready=data.pairs.map((p,i)=>p.error?-1:i).filter(i=>i>=0);selectedPairs.value=ready.length===1?ready:[]}
  }else{
   const data=await api.previewCertificateImport(importSource());if(revision===previewRevision&&showImport.value)importPreview.value=data
  }
 }catch(e){if(revision===previewRevision)previewError.value=e instanceof Error?e.message:'校验失败'}
 finally{if(revision===previewRevision)previewBusy.value=false}
}
function selectBundlePair(i:number,checked:boolean){if(bundlePairs.value[i]?.error||bundleImported.value.includes(i))return;selectedPairs.value=checked?[...new Set([...selectedPairs.value,i])]:selectedPairs.value.filter(x=>x!==i)}
function removeBundleFile(i:number){bundleReadError.value='';bundleFiles.value=bundleFiles.value.filter((_,index)=>index!==i)}
function toBase64(bytes:Uint8Array){let binary='';for(let i=0;i<bytes.length;i+=8192)binary+=String.fromCharCode(...bytes.subarray(i,i+8192));return btoa(binary)}
async function addBundleFiles(files:File[]){
 if(importing.value||bundleReading.value||!files.length)return
 const revision=++bundleRevision;bundleReading.value=true;bundleReadError.value='';schedulePreview()
 try{
  const next=[...bundleFiles.value]
  if(files.length>100||files.reduce((n,f)=>n+f.size,0)>8*1024*1024)throw Error('单次选择最多 100 项、8 MiB')
  for(const file of files){
   for(const entry of await readImportArchive(file)){
    if(!showImport.value||revision!==bundleRevision)return
    const data=toBase64(entry.bytes)
    if(!next.some(f=>f.data===data))next.push({name:entry.name,data,size:entry.bytes.length})
    if(next.length>100||next.reduce((n,f)=>n+f.size,0)>8*1024*1024)throw Error('文件数量或解压总大小超限')
   }
  }
  if(showImport.value&&revision===bundleRevision)bundleFiles.value=next
 }catch(e){if(revision===bundleRevision)bundleReadError.value=e instanceof Error?e.message:'读取文件失败'}
 finally{if(revision===bundleRevision){bundleReading.value=false;schedulePreview()}}
}
async function readBundleFiles(event:Event){const input=event.target as HTMLInputElement;const files=Array.from(input.files||[]);input.value='';await addBundleFiles(files)}
async function dropBundleFiles(event:DragEvent){await addBundleFiles(Array.from(event.dataTransfer?.files||[]))}
async function acceptImportFile(field:'certificate'|'private_key',file?:File){
 if(!file)return
 if(file.size>1048576){message.warning('文件过大（最大 1 MiB）');return}
 const session=importSession
 try{const value=await file.text();if(!showImport.value||session!==importSession)return;importForm.value[field]=value}
 catch{message.error('无法读取文件')}
}
async function onCertFile(event:Event){const input=event.target as HTMLInputElement;const file=input.files?.[0];input.value='';await acceptImportFile('certificate',file)}
async function onKeyFile(event:Event){const input=event.target as HTMLInputElement;const file=input.files?.[0];input.value='';await acceptImportFile('private_key',file)}
async function submitImport(){
 if(!canImport.value)return
 importing.value=true;importResult.value='';bundleFailures.value={}
 const mode=importMode.value,exportSettings=manualOnly ? undefined : exportPayload(importExportForm)
 const jobs=mode==='file'?selectedPairs.value.map(i=>({index:i,source:{certificate:bundlePairs.value[i].certificate,private_key:bundlePairs.value[i].private_key},label:bundlePairs.value[i].info.Primary})): [{index:-1,source:importSource(),label:importPreview.value?.Primary||'证书'}]
 let success=0,pending=0;const failed:string[]=[]
 try{
  for(const job of jobs){
   try{
    const record=await api.importCertificate({...job.source,export:exportSettings})
    records.value=[record,...records.value.filter(r=>r.id!==record.id)]
    success++;if(pendingRenewal(record))pending++
    if(job.index>=0){bundleImported.value.push(job.index);selectedPairs.value=selectedPairs.value.filter(i=>i!==job.index)}
   }catch(e){const detail=e instanceof Error?e.message:'导入失败';failed.push(job.label+'：'+detail);if(job.index>=0)bundleFailures.value[job.index]=detail}
  }
  if(failed.length){importResult.value='本次成功 '+success+' 张，失败 '+failed.length+' 张。'+failed.join('；');message.warning('导入成功 '+success+' 张，失败 '+failed.length+' 张')}
  else{showImport.value=false;message.success('已导入 '+success+' 张证书')}
  if(pending)message.warning(pending+' 张证书的网关或部署尚未完成，将自动重试')
 }finally{importing.value=false}
}

function applyNoticeCertificate(){
 if(noticeRoute.name!=='certificates'||typeof noticeRoute.query.certificate!=='string'||loading.value||loadError.value)return
 openAssociatedCertificate(noticeRoute.query.certificate)
}
watch(()=>noticeRoute.fullPath,applyNoticeCertificate)
onMounted(async()=>{await load();applyNoticeCertificate();const saved=savedApplyJob();if(saved){resumeApplyJob(saved);return}try{const active=await api.activeCertificateJob();if(active.job_id)resumeApplyJob(active.job_id)}catch{/* normal page remains usable */}})
onUnmounted(stopApplyStream)
</script>

<style scoped>
 .bundle-file-row,.bundle-pair{display:flex;gap:8px;align-items:center;justify-content:space-between;padding:8px;border-bottom:1px solid var(--fonu-border);overflow-wrap:anywhere}.bundle-pair{display:grid;justify-items:start}.bundle-warnings,.bundle-pair small{color:var(--fonu-text-muted)}.import-file-drop{border:1px dashed var(--fonu-border);border-radius:10px;display:grid;justify-items:center;gap:6px;padding:18px;cursor:pointer;overflow-wrap:anywhere}.import-file-drop small,.import-preview small{color:var(--fonu-text-muted)}.import-preview{display:grid;gap:8px;margin:12px 0}.import-deployment{padding:10px 0}.import-deployment summary{cursor:pointer;font-weight:500}

.renewal-detail{display:grid;gap:10px}.renewal-detail-row{display:flex;align-items:center;justify-content:space-between;gap:12px;font-size:13px}.renewal-detail-row>span:first-child,.renewal-detail small{color:var(--fonu-text-secondary)}.renewal-detail-row>span:last-child,.renewal-detail-row>strong{text-align:right;overflow-wrap:anywhere}.renewal-stages{display:grid;gap:8px;border-top:1px solid var(--fonu-border);padding-top:10px}.renewal-stages small{display:block;margin:4px 0}.renewal-detail-actions{display:flex;justify-content:flex-end;gap:8px}

.apply-log-box {
  background: #0f172a;
  color: #e2e8f0;
  min-height: 220px;
  max-height: 320px;
  overflow: auto;
  padding: var(--fonu-space-4);
  border-radius: var(--fonu-radius);
  border: 1px solid var(--fonu-border);
  font-family: var(--fonu-mono);
  font-size: 12px;
  line-height: 1.7;
  margin-bottom: var(--fonu-space-4);
}

html[data-theme='dark'] .apply-log-box,
html.dark .apply-log-box {
  background: #020617;
}

.apply-log-line--warn {
  color: #fbbf24;
}

.apply-log-line--error {
  color: #f87171;
}

.apply-log-empty {
  text-align: center;
  color: #94a3b8;
  padding: var(--fonu-space-5) 0;
}

.apply-result {
  margin-top: var(--fonu-space-2);
}

.apply-result-detail {
  display: grid;
  gap: 10px;
  text-align: left;
  font-size: 13px;
  line-height: 1.6;
  max-width: 100%;
}

.apply-result-detail code {
  word-break: break-all;
}

.apply-result-k {
  display: inline-block;
  min-width: 72px;
  color: var(--fonu-text-muted);
  margin-right: 8px;
}

.stats-row {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--fonu-space-4);
  margin-bottom: var(--fonu-space-4);
}

.stat-card {
  background: var(--fonu-surface);
  border: 1px solid var(--fonu-border);
  border-radius: var(--fonu-radius);
  box-shadow: var(--fonu-shadow);
  padding: var(--fonu-space-4) var(--fonu-space-5);
  min-height: 118px;
}

.stat-card__icon { font-size: 18px; margin-bottom: 4px; }
.stat-card__icon--blue { color: #3b82f6; }
.stat-card__icon--green { color: #10b981; }
.stat-card__icon--amber { color: #f59e0b; }
.stat-card__icon--red { color: #ef4444; }

.stat-card__value {
  margin-top: 4px;
  font-size: 30px;
  font-weight: 700;
  line-height: 1.1;
  color: var(--fonu-text);
  letter-spacing: -0.03em;
}

.stat-card__value--green { color: #10b981; }
.stat-card__value--amber { color: #f59e0b; }
.stat-card__value--red { color: #ef4444; }

.stat-card__label {
  margin-top: 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--fonu-text);
}

.stat-card__sub {
  margin-top: 4px;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.cert-panel {
  min-width: 0;
}

.cert-panel :deep(.fonu-card__body) {
  padding-left: 0;
  padding-right: 0;
  padding-bottom: 0;
}

.cert-toolbar {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-3);
  padding: var(--fonu-space-4);
  border-bottom: 1px solid var(--fonu-border);
  flex-wrap: wrap;
}

.cert-toolbar__search {
  width: 240px;
  max-width: 100%;
  flex-shrink: 0;
}

.cert-toolbar__filter {
  width: 132px;
  flex-shrink: 0;
}

.cert-toolbar__spacer {
  flex: 1;
  min-width: 0;
}

.cert-loading {
  display: flex;
  justify-content: center;
  padding: var(--fonu-space-6) 0;
}

.cert-empty-actions {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px;
}

.cert-table-wrap {
  width: 100%;
  overflow-x: auto;
}

.cert-table { width: 100%; }

.cert-table :deep(.n-data-table-td) {
  vertical-align: middle;
}

.cert-table :deep(.cert-name-cell__title) {
  font-size: 14px;
  font-weight: 600;
  color: var(--fonu-text);
}

.cert-table :deep(.cert-name-cell__sub) {
  margin-top: 2px;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.cert-name-cell__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--fonu-text);
}

.cert-name-cell__sub {
  margin-top: 2px;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.cert-table :deep(.issuer-cell) {
  display: flex;
  align-items: center;
  gap: 8px;
}

.cert-table :deep(.issuer-badge) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 700;
  flex-shrink: 0;
}

.cert-table :deep(.issuer-badge--le) { background: rgba(16, 185, 129, 0.15); color: #059669; }
.cert-table :deep(.issuer-badge--zero) { background: rgba(59, 130, 246, 0.15); color: #2563eb; }
.cert-table :deep(.issuer-badge--buypass) { background: rgba(37, 99, 235, 0.15); color: #1d4ed8; }
.cert-table :deep(.issuer-badge--google) { background: rgba(66, 133, 244, 0.15); color: #4285f4; }
.cert-table :deep(.issuer-badge--sslcom) { background: rgba(234, 88, 12, 0.15); color: #ea580c; }
.cert-table :deep(.issuer-badge--freessl) { background: rgba(16, 185, 129, 0.15); color: #059669; }
.cert-table :deep(.issuer-badge--actalis) { background: rgba(0, 90, 156, 0.15); color: #005a9c; }
.cert-table :deep(.issuer-badge--custom) { background: rgba(107, 114, 128, 0.15); color: #4b5563; }
.cert-table :deep(.issuer-badge--imported) { background: rgba(100, 116, 139, 0.15); color: #64748b; }
.cert-table :deep(.issuer-badge--default) { background: var(--fonu-bg); color: var(--fonu-text-secondary); }

.cert-table :deep(.issuer-logo) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  border-radius: 6px;
  background-color: #fff;
  border: 1px solid rgba(15, 23, 42, 0.08);
  overflow: hidden;
}

.cert-table :deep(.issuer-logo img) {
  width: 100%;
  height: 100%;
  max-width: 28px;
  max-height: 28px;
  object-fit: contain;
  display: block;
}

.cert-table :deep(.issuer-cell__label) {
  font-size: 13px;
  color: var(--fonu-text);
  white-space: nowrap;
}

.expire-cell__date {
  font-size: 13px;
  color: var(--fonu-text);
}

.expire-cell__days {
  margin-top: 2px;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.text-muted { color: var(--fonu-text-muted); }

.tip-box {
  display: flex;
  gap: 10px;
  margin-top: var(--fonu-space-4);
  padding: 14px 16px;
  border-radius: 12px;
  background: rgba(59, 130, 246, 0.08);
  border: 1px solid rgba(59, 130, 246, 0.16);
  color: #1d4ed8;
  font-size: 13px;
  line-height: 1.6;
}

.tip-box__icon {
  font-size: 18px;
  flex-shrink: 0;
  margin-top: 2px;
}

.modal-header__title {
  font-size: 18px;
  font-weight: 600;
  color: var(--fonu-text);
  line-height: 1.3;
}

.modal-header__desc {
  margin-top: 4px;
  font-size: 13px;
  font-weight: 400;
  color: var(--fonu-text-secondary);
  line-height: 1.5;
}

.cert-form :deep(.n-form-item) {
  margin-bottom: 20px;
}

.cert-form :deep(.n-form-item:last-child) {
  margin-bottom: 0;
}

.cert-form :deep(.n-form-item-label) {
  font-weight: 500;
  padding-bottom: 6px;
}

.cert-form :deep(.n-form-item-feedback-wrapper) {
  min-height: auto;
  padding-top: 6px;
}

.ca-field {
  display: flex;
  flex-direction: column;
  gap: var(--fonu-space-3);
  width: 100%;
}

.ca-buttons {
  display: flex;
  width: 100%;
}

.ca-buttons :deep(.n-radio-button) {
  flex: 1;
  justify-content: center;
}

.domains-input :deep(textarea),
.pem-input :deep(textarea) {
  font-family: var(--fonu-mono);
  font-size: 13px;
  line-height: 1.6;
}

.domains-input :deep(textarea) {
  min-height: 128px;
}

.form-alert {
  width: 100%;
}

.ca-field {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
}

.ca-hint {
  margin: 0;
  width: 100%;
  font-size: 12px;
  line-height: 1.5;
  color: var(--fonu-text-muted);
}

.ca-hint--warn {
  color: #d97706;
}

.ca-hint__link {
  font-weight: 500;
  color: inherit;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.ca-hint--warn .ca-hint__link {
  color: #b45309;
}

.ca-hint__sep {
  margin: 0 4px;
  opacity: 0.6;
}

.apply-cert-modal .cert-form :deep(.n-form-item) {
  margin-bottom: 14px;
}

.apply-steps {
  display: flex;
  align-items: center;
  gap: 0;
  margin-bottom: var(--fonu-space-4);
  padding: 0 4px;
}

.apply-step {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--fonu-text-muted);
  font-size: 13px;
  white-space: nowrap;
}

.apply-step--active {
  color: var(--fonu-text);
  font-weight: 600;
}

.apply-step--done {
  color: var(--fonu-brand-text);
}

.apply-step__dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  border: 2px solid currentColor;
  font-size: 12px;
  font-weight: 600;
}

.apply-step--active .apply-step__dot,
.apply-step--done .apply-step__dot {
  background: var(--fonu-action);
  border-color: var(--fonu-action);
  color: var(--fonu-on-brand);
}

.apply-step__line {
  flex: 1;
  height: 2px;
  margin: 0 12px;
  background: var(--fonu-border);
  min-width: 24px;
}

.apply-step__line--done {
  background: var(--fonu-brand);
}

.ca-cards {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  width: 100%;
}

.ca-card {
  position: relative;
  display: flex;
  flex-direction: row;
  align-items: center;
  gap: 10px;
  padding: 8px 10px 8px 8px;
  border: 1px solid var(--fonu-border);
  border-radius: 10px;
  background: var(--fonu-surface);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.15s, box-shadow 0.15s;
  min-height: 0;
}

.ca-card:hover {
  border-color: color-mix(in srgb,var(--fonu-brand) 45%,transparent);
}

.ca-card--active {
  border-color: var(--fonu-brand);
  box-shadow: 0 0 0 1px color-mix(in srgb,var(--fonu-brand) 18%,transparent);
}

.ca-card__check {
  position: absolute;
  top: 8px;
  right: 8px;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 2px solid var(--fonu-border);
  background: var(--fonu-surface);
  box-sizing: border-box;
}

.ca-card--active .ca-card__check {
  border-color: var(--fonu-brand);
  background: var(--fonu-brand);
}

.ca-card--active .ca-card__check::after {
  content: '';
  position: absolute;
  left: 3px;
  top: 1px;
  width: 4px;
  height: 6px;
  border: solid #fff;
  border-width: 0 2px 2px 0;
  transform: rotate(45deg);
}

.ca-card__logo {
  flex: 0 0 48px;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  padding: 2px;
  border-radius: 8px;
  background-color: #fff;
  border: 1px solid rgba(15, 23, 42, 0.06);
  overflow: hidden;
}

.ca-card__logo img {
  width: 100%;
  height: 100%;
  object-fit: contain;
  object-position: center;
  display: block;
  transform: scale(1.12);
}

.ca-card__custom-icon {
  width: 30px;
  height: 30px;
  color: var(--fonu-text-secondary);
}

.ca-card__text {
  flex: 1;
  min-width: 0;
  padding-right: 18px;
}

.ca-card__title {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
  color: var(--fonu-text);
}

.ca-card__fallback {
  font-size: 12px;
  font-weight: 600;
  color: var(--fonu-text);
  text-align: center;
  line-height: 1.2;
}

.ca-card__sub {
  margin-top: 2px;
  font-size: 11px;
  line-height: 1.35;
  color: var(--fonu-text-muted);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.ca-card--active .ca-card__title {
  color: var(--fonu-brand-text);
}

.apply-auto-renew {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-4);
  padding: 10px 14px;
  margin-top: 2px;
  border: 1px solid var(--fonu-border);
  border-radius: 12px;
  background: var(--fonu-bg);
}

.apply-auto-renew__title {
  font-size: 14px;
  font-weight: 500;
  color: var(--fonu-text);
}

.apply-auto-renew__sub {
  margin-top: 4px;
  font-size: 12px;
  color: var(--fonu-text-muted);
  line-height: 1.5;
}

.verify-step__intro {
  margin: 0 0 var(--fonu-space-4);
  font-size: 13px;
  line-height: 1.6;
  color: var(--fonu-text-secondary);
}

.verify-mode {
  margin-bottom: var(--fonu-space-4);
  display: flex;
  gap: var(--fonu-space-4);
}

.verify-inline__save {
  display: flex;
  flex-direction: column;
  gap: var(--fonu-space-2);
  margin-top: var(--fonu-space-2);
}

.verify-empty {
  padding: var(--fonu-space-5);
  text-align: center;
  border: 1px dashed var(--fonu-border);
  border-radius: 12px;
  color: var(--fonu-text-secondary);
  font-size: 13px;
  line-height: 1.6;
}

.verify-empty__sub {
  margin-top: 8px;
  color: var(--fonu-text-muted);
  font-size: 12px;
}

.verify-options {
  display: flex;
  flex-direction: column;
  gap: var(--fonu-space-3);
}

.verify-option {
  display: flex;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 14px 16px;
  border: 1px solid var(--fonu-border);
  border-radius: 12px;
  background: var(--fonu-surface);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.15s;
}

.verify-option:hover {
  border-color: color-mix(in srgb,var(--fonu-brand) 40%,transparent);
}

.verify-option--active {
  border-color: var(--fonu-brand);
  box-shadow: 0 0 0 1px color-mix(in srgb,var(--fonu-brand) 20%,transparent);
}

.provider-logo {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  border-radius: 10px;
  background: var(--fonu-bg);
  overflow: hidden;
}

.provider-logo img {
  width: 28px;
  height: 28px;
  object-fit: contain;
}

.provider-logo--dnshe {
  background: #e0f2fe;
  padding: 3px;
}

.verify-option__body {
  flex: 1;
  min-width: 0;
}

.verify-option__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--fonu-text);
}

.verify-option__sub {
  margin-top: 2px;
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.verify-option__zones {
  margin-top: 6px;
  font-size: 12px;
  color: var(--fonu-text-secondary);
}

.verify-option__check {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: 2px solid var(--fonu-border);
  flex-shrink: 0;
}

.verify-option--active .verify-option__check {
  border-color: var(--fonu-brand);
  background: var(--fonu-brand);
  box-shadow: inset 0 0 0 4px var(--fonu-surface);
}

.apply-done-step__hint {
  margin: 0 0 var(--fonu-space-3);
  font-size: 13px;
  color: var(--fonu-text-secondary);
}

.pem-field {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--fonu-space-2);
  width: 100%;
}

.pem-field__file {
  padding-left: 0;
  font-size: 13px;
}

.pem-field__file :deep(.n-button__icon) {
  margin-right: 2px;
}

.domain-preview {
  display: flex;
  flex-wrap: wrap;
  gap: var(--fonu-space-2);
  min-height: 28px;
  padding: var(--fonu-space-3);
  border: 1px dashed var(--fonu-border);
  border-radius: var(--fonu-radius-sm);
  background: var(--fonu-bg);
}

.domain-preview__empty {
  font-size: 13px;
  color: var(--fonu-text-muted);
}

.file-input {
  display: none;
}

:deep(.table-tags) {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.cert-edit-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-3);
  width: 100%;
}

@media (max-width: 1199px) {
  .stats-row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

@media (max-width: 767px) {
  .stats-row { grid-template-columns: 1fr; }
  .cert-toolbar__filter { width: 100%; }
  .ca-cards { grid-template-columns: 1fr; }
  .cert-table :deep(.n-data-table-base-table) {
    min-width: 900px;
  }
}
.stats-row { gap: 1px; background: var(--fonu-border); border: 1px solid var(--fonu-border); border-radius: var(--fonu-radius); overflow: hidden; }
.stats-row > .stat-card { border: 0; border-radius: 0; box-shadow: none; min-width: 0; background: var(--fonu-surface); }
.cert-toolbar { background:var(--fonu-bg-muted); padding:10px 12px; gap:8px; }
.cert-toolbar__search { flex:1 1 220px; width:auto; min-width:0; }
.cert-toolbar__filter { flex:0 1 132px; min-width:100px; }
.cert-toolbar__spacer { display:none; }
.cert-panel :deep(.fonu-card__header) { padding-bottom:12px; }
.stats-row > .stat-card { padding:12px 14px; min-height:104px; }
.stat-card__icon--blue { color:var(--fonu-brand); }
.stat-card__icon--green,.stat-card__value--green { color:var(--fonu-success); }
.stat-card__icon--amber,.stat-card__value--amber { color:var(--fonu-warning); }
.stat-card__icon--red,.stat-card__value--red { color:var(--fonu-error); }
.ca-card { border-radius:var(--fonu-radius); }
.ca-card--active { border-color:var(--fonu-brand); background:var(--fonu-brand-soft); }
@media(max-width:760px) { .stats-row { grid-template-columns:repeat(2,minmax(0,1fr)); } .stat-card__value { font-size:24px; } .cert-toolbar__search { flex-basis:100%; } .cert-toolbar__filter { flex:1 1 120px; } }

.stats-row { grid-template-columns:repeat(5,minmax(0,1fr)); gap:10px; border:0; background:transparent; overflow:visible; }
.stats-row > .stat-filter { display:grid; gap:8px; text-align:left; min-height:0; padding:12px 14px; border:1px solid var(--fonu-border); border-radius:var(--fonu-radius); cursor:pointer; color:var(--fonu-text); }
.stat-filter[aria-pressed="true"] { border-color:var(--fonu-brand); background:var(--fonu-brand-soft); }
.stat-filter__label { display:flex; align-items:center; gap:8px; font-size:13px; color:var(--fonu-text-secondary); }
.stat-filter .stat-card__value { font-size:24px; margin:0; }
.cert-narrow { display:none; }
.cert-mobile-card { border:1px solid var(--fonu-border); border-radius:var(--fonu-radius); padding:12px; display:grid; gap:8px; }
.cert-mobile-head,.cert-mobile-actions { display:flex; align-items:center; justify-content:space-between; gap:6px; flex-wrap:wrap; }
.cert-mobile-domains { font-size:12px; color:var(--fonu-text-secondary); overflow-wrap:anywhere; }
.cert-mobile-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; font-size:13px; }
.cert-mobile-grid small { display:block; color:var(--fonu-text-muted); }
.cert-mobile-error { color:var(--fonu-error); font-size:12px; overflow-wrap:anywhere; }
.cert-mobile-actions { border-top:1px solid var(--fonu-border); padding-top:6px; justify-content:flex-end; }
.deployment-step { display:grid; gap:12px; }
@media(max-width:1000px) { .cert-wide { display:none; } .cert-narrow { display:grid; gap:10px; } }
@media(max-width:700px) { .stats-row { grid-template-columns:repeat(3,minmax(0,1fr)); } .apply-step__label { font-size:11px; } }

.apply-log-box { max-height:none; min-height:0; overflow:visible; overflow-wrap:anywhere; white-space:pre-wrap; }
.apply-modal-scroll { min-height:0; overflow:visible; }
.apply-cert-modal :deep(.n-card__content) { flex:1 1 auto; min-height:0; overscroll-behavior:contain; }
.apply-cert-modal :deep(.n-card-header), .apply-cert-modal :deep(.n-card__footer) { flex-shrink:0; }

.cert-detail-section{display:grid;gap:10px;border-bottom:1px solid var(--fonu-border);padding:12px 0;margin-bottom:12px}.cert-detail-section h3{font-size:14px;margin:0}.deployment-event-detail{flex-basis:100%;overflow-wrap:anywhere;color:var(--fonu-text-secondary)}.deployment-history-row{flex-wrap:wrap}.cert-edit-footer{flex-wrap:wrap}
.deployment-history { display:grid; gap:8px; margin-top:12px; }
.deployment-history-row { display:flex; justify-content:space-between; gap:8px; align-items:center; font-size:12px; border-bottom:1px solid var(--fonu-border); padding:6px 0; }

.cert-dns-binding { padding:10px 12px; border:1px solid var(--fonu-border); border-radius:var(--fonu-radius); margin-bottom:12px; display:grid; gap:6px; }
.cert-dns-binding__head,.deployment-history__head { display:flex; align-items:center; justify-content:space-between; gap:8px; }
.cert-dns-binding__value { font-size:12px; color:var(--fonu-text-secondary); overflow-wrap:anywhere; }
.deployment-history { border-top:1px solid var(--fonu-border); padding-top:12px; }
.deployment-history p { margin:0; font-size:12px; color:var(--fonu-text-secondary); }
.cert-table :deep(.cert-domain-tag){display:inline-block;max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;border-radius:999px;padding:3px 8px;font-size:12px;color:var(--fonu-brand-text);background:var(--fonu-brand-soft);vertical-align:middle}

@media(max-width:700px) {
  .apply-steps { padding:0; align-items:flex-start; }
  .apply-step { flex:1 1 0; min-width:0; flex-direction:column; gap:4px; }
  .apply-step__line { flex:0 1 6%; min-width:0; margin:11px 0 0; }
  .apply-step__label { white-space:normal; text-align:center; line-height:1.4; }
  .apply-step__dot { width:24px; height:24px; }
  .apply-modal-scroll,.cert-form { min-width:0; }
}

</style>
