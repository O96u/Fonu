<template>
  <div class="cert-export-wrap">
    <div v-if="!hostEditor" class="cert-export-panel">
      <div class="cert-export-panel__head">
        <div class="cert-export-panel__intro">
          <div class="cert-export-panel__title">本地部署</div>
          <div class="cert-export-panel__sub">复制到本机其他目录（可选）</div>
        </div>
        <n-switch v-model:value="form.enabled" size="small" />
      </div>

      <n-collapse-transition :show="form.enabled">
        <div class="cert-export-panel__body">
          <n-form-item v-if="sourceDir" label="证书源目录" :show-feedback="false" class="cert-export-panel__item">
            <n-input :value="sourceDir" readonly />
          </n-form-item>

          <div class="cert-export-panel__block">
            <div class="cert-export-panel__label">目标目录</div>
            <p class="cert-export-panel__tip">
              {{ exportTip }} 最终文件位于目标目录 / 域名目录 / fullchain.pem、privatekey.pem。
            </p>
            <p v-if="suggestedExportTargets.length" class="cert-export-panel__tip cert-export-panel__tip--muted">
              {{ deployKind === 'fnos' ? '已授权目录' : '建议路径' }}：{{ suggestedExportTargets.join('、') }}
            </p>
            <div class="cert-export__targets">
              <div v-for="(_, index) in form.targets" :key="index" class="cert-export__target-row">
                <DirectoryPathInput
                  :value="form.targets[index]"
                  :placeholder="targetPlaceholder"
                  :initial-path="suggestedExportTargets[0]"
                  size="small"
                  @update:value="form.targets[index] = $event"
                />
                <n-button size="tiny" :loading="testingLocal===index" :disabled="!form.targets[index]" @click="testLocal(index)">测试</n-button>
                <n-button
                  quaternary
                  circle
                  type="error"
                  size="small"
                  :disabled="form.targets.length <= 1"
                  title="删除"
                  @click="removeTarget(index)"
                >
                  <template #icon>
                    <n-icon :component="TrashOutline" />
                  </template>
                </n-button>
              </div>
              <n-button dashed size="small" block @click="addTarget">
                <template #icon>
                  <n-icon :component="AddOutline" />
                </template>
                添加目录
              </n-button>
            </div>
          </div>

          <div class="cert-export-panel__block cert-export-panel__block--hook">
            <div class="cert-export-panel__label">重载命令（选填）</div>
            <n-input
              v-model:value="form.on_change_shell"
              type="textarea"
              :autosize="{ minRows: 2, maxRows: 2 }"
              placeholder="复制完成后执行；飞牛原生应用通常无法执行 systemctl / docker"
              size="small"
            />
          </div>

          <div
            v-if="showSyncStatus && (form.last_sync_at || form.last_error)"
            class="cert-export-panel__status"
          >
            <span v-if="form.last_sync_at">本地上次同步：{{ formatSyncTime(form.last_sync_at) }}</span>
            <span v-if="form.last_error" class="cert-export-panel__status-error">{{ form.last_error }}</span>
          </div>
        </div>
      </n-collapse-transition>
    </div>

    <div class="cert-export-panel">
      <div class="cert-export-panel__head">
        <div class="cert-export-panel__intro">
          <div class="cert-export-panel__title">{{hostEditor?'连接配置':'远程部署'}}</div>
          <div class="cert-export-panel__sub">{{hostEditor?'配置 SSH 登录与网络连接':'通过 SFTP 复制到远程目录（可选）'}}</div>
        </div>
        <n-switch v-if="!hostEditor" v-model:value="form.ssh.enabled" size="small" />
      </div>

      <n-collapse-transition :show="hostEditor||form.ssh.enabled">
        <div class="cert-export-panel__body">
          <template v-if="!hostEditor">
            <n-form-item label="远程服务器" required :show-feedback="false">
              <n-select :value="form.ssh.host_id??null" :options="hostOptions" filterable placeholder="选择已保存的远程服务器" @update:value="selectHost"/>
            </n-form-item>
            <n-button text type="primary" size="small" @click="emit('manage-hosts')">管理远程服务器</n-button>
            <p v-if="!form.ssh.host_id&&form.ssh.host" class="cert-export-panel__tip">历史连接配置仍保留；建议选择已迁移的主机。</p>
          </template>
          <template v-if="hostEditor">
          <div class="cert-export-panel__grid">
            <div class="cert-export-panel__field">
              <div class="cert-export-panel__label">主机</div>
              <n-input v-model:value="form.ssh.host" placeholder="IP 或域名" size="small" data-testid="ssh-host-address"/>
            </div>
            <div class="cert-export-panel__field cert-export-panel__field--port">
              <div class="cert-export-panel__label">端口</div>
              <n-input-number
                v-model:value="form.ssh.port"
                :min="1"
                :max="65535"
                size="small"
                class="cert-export-port"
              />
            </div>
          </div>

          <n-form-item label="用户名" :show-feedback="false">
            <n-input v-model:value="form.ssh.username" placeholder="root" size="small" data-testid="ssh-host-username"/>
          </n-form-item>

          <n-form-item label="认证方式" :show-feedback="false">
            <n-radio-group v-model:value="form.ssh.auth_type" size="small" class="ssh-auth-buttons">
              <n-radio-button value="password">密码</n-radio-button>
              <n-radio-button value="private_key">密钥</n-radio-button>
            </n-radio-group>
          </n-form-item>

          <n-form-item v-if="form.ssh.auth_type === 'password'" label="密码" :show-feedback="false">
            <n-input
              v-model:value="form.ssh.password"
              data-testid="ssh-host-password"
              type="password"
              show-password-on="click"
              :placeholder="form.ssh.has_password ? '已保存的密码显示为 ********' : 'SSH 登录密码'"
              size="small"
            />
          </n-form-item>

          <template v-else>
            <n-form-item label="SSH 私钥" :show-feedback="false">
              <div class="ssh-key-import">
                <button type="button" class="ssh-key-drop" :disabled="keyLoading||hostBusy" @click="sshKeyPasteInput?.click()" @dragover.prevent @drop.prevent="onSSHKeyDrop" data-testid="ssh-key-drop">
                  <n-icon :component="CloudUploadOutline" :size="24"/>
                  <strong>{{keyLoading?'正在识别…':keyName||'点击上传或拖拽私钥文件'}}</strong>
                  <small>{{keyName?'点击更换文件':'支持 PEM、KEY、OpenSSH、无扩展名及 ZIP'}}</small>
                </button>
                <input ref="sshKeyPasteInput" type="file" class="file-input" @change="onSSHKeyPasteFile" data-testid="ssh-key-file"/>
                <n-select v-if="keyCandidates.length>1" data-testid="ssh-key-candidates" :value="keyChoice" :options="keyCandidates.map((k,i)=>({label:k.name+' · '+k.format,value:i}))" placeholder="检测到多个私钥，请选择" @update:value="chooseKey"/>
                <n-alert v-if="keyError" type="error" :bordered="false">{{keyError}}</n-alert>
                <n-button v-if="keyError||keyCandidates.length>1&&keyChoice===null" text size="small" @click="cancelKeyImport">取消此次文件导入</n-button>
                <n-alert v-if="form.ssh.private_key&&keyFormat(form.ssh.private_key)&&keyFormat(form.ssh.private_key)!=='PPK'" type="success" :bordered="false">已识别 {{keyFormat(form.ssh.private_key)}} 私钥（实际有效性将在连接测试时验证）</n-alert>
                <small v-else-if="form.ssh.has_private_key&&!form.ssh.private_key">已保存私钥，不更换无需重新上传。</small>
                <details class="ssh-key-paste">
                  <summary>手动粘贴私钥</summary>
                  <n-input v-model:value="form.ssh.private_key" type="textarea" :autosize="{minRows:3,maxRows:5}" :placeholder="sshKeyPlaceholder" data-testid="ssh-key-paste" @update:value="onManualKey"/>
                </details>
                <small>ZIP 在本地解包，仅提交所选私钥。PuTTY PPK 请先用 PuTTYgen 导出 OpenSSH 私钥。</small>
              </div>
            </n-form-item>
            <n-form-item v-if="form.ssh.private_key_path" label="历史私钥文件路径" :show-feedback="false"><n-input v-model:value="form.ssh.private_key_path" size="small"/></n-form-item>
            <n-form-item label="私钥口令（可选）" :show-feedback="false">
              <n-input
                v-model:value="form.ssh.private_key_passphrase"
                type="password"
                show-password-on="click"
                :placeholder="form.ssh.has_passphrase ? '已保存口令显示为 ********' : '私钥未加密可留空'"
                size="small"
              />
            </n-form-item>
          </template>

          <div class="ssh-proxy-row">
            <div class="ssh-proxy-row__text">
              <div class="ssh-proxy-row__title">使用代理</div>
              <div class="ssh-proxy-row__sub">通过 SOCKS5 或 HTTP 代理连接目标主机</div>
            </div>
            <n-switch v-model:value="form.ssh.proxy_enabled" size="small" />
          </div>

          <n-collapse-transition :show="form.ssh.proxy_enabled">
            <div class="ssh-proxy-fields">
              <n-form-item label="代理类型" :show-feedback="false">
                <n-radio-group v-model:value="form.ssh.proxy_type" size="small" class="ssh-auth-buttons">
                  <n-radio-button value="socks5">SOCKS5</n-radio-button>
                  <n-radio-button value="http">HTTP</n-radio-button>
                </n-radio-group>
              </n-form-item>
              <div class="cert-export-panel__grid">
                <div class="cert-export-panel__field">
                  <div class="cert-export-panel__label">代理主机</div>
                  <n-input v-model:value="form.ssh.proxy_host" placeholder="IP 或域名" size="small" />
                </div>
                <div class="cert-export-panel__field cert-export-panel__field--port">
                  <div class="cert-export-panel__label">端口</div>
                  <n-input-number
                    v-model:value="form.ssh.proxy_port"
                    :min="1"
                    :max="65535"
                    size="small"
                    class="cert-export-port"
                  />
                </div>
              </div>
              <n-form-item label="代理用户名" :show-feedback="false">
                <n-input v-model:value="form.ssh.proxy_username" placeholder="无认证可留空" size="small" />
              </n-form-item>
              <n-form-item label="代理密码" :show-feedback="false">
                <n-input
                  v-model:value="form.ssh.proxy_password"
                  type="password"
                  show-password-on="click"
                  :placeholder="form.ssh.has_proxy_password ? '已保存的密码显示为 ********' : '无认证可留空'"
                  size="small"
                />
              </n-form-item>
            </div>
          </n-collapse-transition>

          <details class="ssh-host-identity">
            <summary>主机身份验证 · {{form.ssh.host_key_fingerprint?'已配置指纹':'首次保存时自动获取'}}</summary>
            <div class="cert-export-panel__field">
              <div class="cert-export-panel__label">SSH 主机指纹（SHA256）</div>
              <n-input v-model:value="form.ssh.host_key_fingerprint" placeholder="留空自动获取，或手动填写已核实的指纹" size="small" data-testid="ssh-host-fingerprint" />
              <p class="cert-export-panel__tip">默认自动获取并确认信任；高级用户可手动填写。指纹不匹配时将阻止连接与证书上传。如服务器重装，核实身份后清空指纹并重新保存。</p>
            </div>
          </details>
          </template>
          <template v-if="!hostEditor">
          <n-form-item label="远程目录" :show-feedback="false">
            <n-input v-model:value="form.ssh.remote_dir" placeholder="/etc/ssl/your-service" size="small" />
          </n-form-item>

          <n-form-item label="上传后执行（选填）" :show-feedback="false">
            <n-input
              v-model:value="form.ssh.on_upload_shell"
              type="textarea"
              :autosize="{ minRows: 2, maxRows: 2 }"
              placeholder="选填：按远程服务器实际服务填写重载命令"
              size="small"
            />
          </n-form-item>

          <p class="cert-export-panel__tip">最终路径：远程目录 / 证书域名目录 / fullchain.pem、privatekey.pem</p>
          <n-button size="small" :loading="testingSSH" :disabled="!form.ssh.host_id" @click="testSSH(false)">测试目录访问</n-button>
          <n-button size="small" :disabled="!form.ssh.host_id||testingSSH" @click="testSSH(true)">测试读写权限</n-button>
          <p class="cert-export-panel__tip">权限测试只创建并删除临时探测文件，不写入证书或执行重载命令。</p>
          <div
            v-if="showSyncStatus && (form.ssh.last_sync_at || form.ssh.last_error)"
            class="cert-export-panel__status"
          >
            <span v-if="form.ssh.last_sync_at">SSH 上次同步：{{ formatSyncTime(form.ssh.last_sync_at) }}</span>
            <span v-if="form.ssh.last_error" class="cert-export-panel__status-error">{{ form.ssh.last_error }}</span>
          </div>
          </template>
        </div>
      </n-collapse-transition>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {keyFormat,readSSHKeyFile,type SSHKeyCandidate} from '../utils/sshKeyImport'
import { AddOutline, CloudUploadOutline, TrashOutline } from '@vicons/ionicons5'
import {
  NButton,
  NCollapseTransition,
  NFormItem,
  NIcon,
  NInput,
  NInputNumber,
  NRadioButton,
  NRadioGroup,
  NSwitch,
  NSelect,
  NAlert,
  useMessage,
} from 'naive-ui'
import DirectoryPathInput from './DirectoryPathInput.vue'
import { formatDate } from '../utils/format'
import type { SSHHostRecord } from '../api/types'
import { exportPayload, emptySSHExportForm, type CertExportFormModel } from '../utils/certExportForm'
import { api } from '../api/client'

const form = defineModel<CertExportFormModel>('form', { required: true })
const sshKeyPasteInput = ref<HTMLInputElement | null>(null)
const keyLoading=ref(false),keyError=ref(''),keyName=ref('')
const keyCandidates=ref<SSHKeyCandidate[]>([]),keyChoice=ref<number|null>(null)
let keyRequest=0
const message = useMessage()
const testingSSH = ref(false)

const props = withDefaults(
  defineProps<{
    hostEditor?:boolean
    hostBusy?:boolean
    hosts?:SSHHostRecord[]
    certificateDomain?: string
    sourceDir?: string
    showSyncStatus?: boolean
    deployKind?: string
    runAsRoot?: boolean
    suggestedExportTargets?: string[]
  }>(),
  {
    hostEditor:false,
    hosts:()=>[],
    sourceDir: '',
    showSyncStatus: false,
    deployKind: 'generic',
    runAsRoot: false,
    suggestedExportTargets: () => [],
  },
)

const emit=defineEmits<{'manage-hosts':[];'key-import-state':[blocked:boolean]}>()
watch(()=>keyLoading.value||!!keyError.value||keyCandidates.value.length>1&&keyChoice.value===null,v=>emit('key-import-state',v),{flush:'sync'})
const hostOptions=computed(()=>props.hosts.map(h=>({label:h.name+' · '+h.ssh.username+'@'+h.ssh.host+(h.credential_error?'（凭据失效）':''),value:h.id})))
function selectHost(id:number|null){
 const old=form.value.ssh
 form.value.ssh={...emptySSHExportForm(),enabled:old.enabled,host_id:id??undefined,remote_dir:old.remote_dir,on_upload_shell:old.on_upload_shell}
}
const exportTip = computed(() => {
  if (props.deployKind === 'fnos') {
    if (props.runAsRoot) {
      return '飞牛 Root 包：填写本进程可写的绝对路径。'
    }
    return props.suggestedExportTargets.length
      ? '选择已授权目录，或填写 Fonu 有写入权限的绝对路径。系统目录可使用 Root 包或 SSH。'
      : '请先在飞牛应用中心 → Fonu → 应用设置 → 访问权限中，为目标文件夹授予读写权限。然后填写其绝对路径。'
  }
  if (props.deployKind === 'docker') {
    return 'Docker：请先把宿主机目录挂载到下方填写的路径。'
  }
  return '填写 Fonu 可写的绝对路径，仅复制 PEM，不会写入系统证书库。'
})

const targetPlaceholder = computed(
  () => props.suggestedExportTargets[0] || '请输入目标目录的绝对路径',
)

const sshKeyPlaceholder = computed(() => {
  if (form.value.ssh.has_private_key) {
    return '已保存私钥；不修改则留空'
  }
  return '-----BEGIN OPENSSH PRIVATE KEY-----'
})

const testingLocal=ref(-1)
async function testLocal(index:number){
 testingLocal.value=index
 try{await api.testCertificateLocalDirectory(form.value.targets[index]);message.success('目录创建、读写、重命名及删除测试通过')}
 catch(e){message.error(e instanceof Error?e.message:'权限测试失败')}
 finally{testingLocal.value=-1}
}
async function testSSH(writeTest=false) {
  testingSSH.value = true
  try { await api.testCertificateSSH(props.certificateDomain ?? '', exportPayload(form.value).ssh!,writeTest); message.success(writeTest?'SSH 目录创建、写入、重命名及删除验证通过':'SSH 身份、认证及目录访问验证通过（未测试写权限）') }
  catch(error) { message.error(error instanceof Error ? error.message : 'SSH 连接测试失败') }
  finally { testingSSH.value = false }
}
function addTarget() {
  form.value.targets.push('')
}

function removeTarget(index: number) {
  form.value.targets.splice(index, 1)
  if (form.value.targets.length === 0) {
    form.value.targets.push('')
  }
}

function formatSyncTime(value: string) {
  return formatDate(value) || value
}

function chooseKey(index:number){
 const key=keyCandidates.value[index];if(!key)return
 keyChoice.value=index;keyError.value='';keyName.value=key.name
 if(key.format==='PPK'){keyError.value='PuTTY PPK 暂不支持直接登录，请使用 PuTTYgen 导出 OpenSSH 私钥';return}
 form.value.ssh.private_key=key.content
 form.value.ssh.private_key_path=''
 form.value.ssh.private_key_passphrase=''
}
function cancelKeyImport(){++keyRequest;keyLoading.value=false;keyError.value='';keyCandidates.value=[];keyChoice.value=null;keyName.value=''}
function onManualKey(){++keyRequest;keyLoading.value=false;keyName.value='';keyCandidates.value=[];keyChoice.value=null;keyError.value='';form.value.ssh.private_key_path=''}
async function importKey(file:File){
 if(props.hostBusy)return
 const request=++keyRequest;keyLoading.value=true;keyError.value=''
 try{
  const keys=await readSSHKeyFile(file);if(request!==keyRequest)return
  keyCandidates.value=keys;keyChoice.value=null;keyName.value=''
  if(keys.length===1)chooseKey(0)
 }catch(error){if(request===keyRequest)keyError.value=error instanceof Error?error.message:'读取私钥失败'}
 finally{if(request===keyRequest)keyLoading.value=false}
}
async function onSSHKeyPasteFile(event:Event){
 const input=event.target as HTMLInputElement,file=input.files?.[0];input.value=''
 if(file)await importKey(file)
}
async function onSSHKeyDrop(event:DragEvent){const file=event.dataTransfer?.files[0];if(file)await importKey(file)}

</script>

<style scoped>
.ssh-key-import{display:grid;width:100%;gap:10px}.ssh-key-import small{color:var(--fonu-text-muted);overflow-wrap:anywhere}.ssh-key-drop{display:grid;place-items:center;gap:6px;padding:18px;border:1px dashed var(--fonu-border);border-radius:10px;background:transparent;color:var(--fonu-text);font:inherit;cursor:pointer;width:100%;overflow-wrap:anywhere}.ssh-key-drop:disabled{opacity:.6;cursor:default}.ssh-key-paste summary{cursor:pointer;color:var(--fonu-text-muted);margin-bottom:8px}.ssh-key-paste :deep(.n-input){margin-top:8px}
.ssh-host-identity{border-top:1px solid var(--fonu-border);padding-top:10px}.ssh-host-identity summary{cursor:pointer;font-size:12px;color:var(--fonu-text-muted);margin-bottom:8px}
.cert-export-wrap {
  display: flex;
  flex-direction: column;
  gap: var(--fonu-space-3);
  margin-top: var(--fonu-space-4);
}

.cert-export-panel {
  padding: 10px 14px;
  border-radius: 12px;
  border: 1px solid var(--fonu-border);
  background: var(--fonu-bg);
}

.cert-export-panel__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-3);
}

.cert-export-panel__title {
  font-size: 14px;
  font-weight: 500;
  color: var(--fonu-text);
}

.cert-export-panel__sub {
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--fonu-text-muted);
}

.cert-export-panel__body {
  margin-top: var(--fonu-space-3);
  padding-top: var(--fonu-space-3);
  border-top: 1px solid var(--fonu-border);
}

.cert-export-panel__item {
  margin-bottom: var(--fonu-space-3);
}

.cert-export-panel__block {
  margin-bottom: var(--fonu-space-3);
}

.cert-export-panel__block--hook {
  margin-bottom: 0;
}

.cert-export-panel__label {
  margin-bottom: var(--fonu-space-2);
  font-size: 13px;
  color: var(--fonu-text-secondary);
}

.cert-export-panel__tip {
  margin: 0 0 var(--fonu-space-2);
  font-size: 12px;
  line-height: 1.45;
  color: var(--fonu-text-muted);
}

.cert-export-panel__tip--muted {
  margin-top: calc(-1 * var(--fonu-space-1));
  font-size: 11px;
}

.cert-export-panel__grid {
  display: flex;
  align-items: flex-end;
  gap: var(--fonu-space-3);
  margin-bottom: var(--fonu-space-3);
}

.cert-export-panel__field {
  flex: 1;
  min-width: 0;
}

.cert-export-panel__field--port {
  flex: 0 0 112px;
}

.cert-export-port {
  width: 100%;
}

.ssh-proxy-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--fonu-space-3);
  margin-bottom: var(--fonu-space-3);
}

.ssh-proxy-row__title {
  font-size: 13px;
  font-weight: 500;
  color: var(--fonu-text);
}

.ssh-proxy-row__sub {
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--fonu-text-muted);
}

.ssh-proxy-fields {
  margin-bottom: var(--fonu-space-3);
  padding-bottom: var(--fonu-space-3);
  border-bottom: 1px solid var(--fonu-border);
}

.ssh-auth-buttons {
  display: flex;
  width: 100%;
}

.ssh-auth-buttons :deep(.n-radio-button) {
  flex: 1;
  justify-content: center;
}

.cert-export__targets {
  display: flex;
  flex-direction: column;
  gap: var(--fonu-space-2);
  width: 100%;
}

.cert-export__target-row {
  display: flex;
  gap: var(--fonu-space-2);
  align-items: center;
}

.cert-export__target-row :deep(.n-input) {
  flex: 1;
}

.cert-export-panel__status {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: var(--fonu-space-3);
  font-size: 12px;
  color: var(--fonu-text-muted);
}

.cert-export-panel__status-error {
  color: var(--fonu-danger);
}

.pem-input :deep(textarea) {
  font-family: var(--fonu-mono);
  font-size: 12px;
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

.file-input {
  display: none;
}


.cert-export-panel__head { align-items:center; }
.cert-export-panel__head :deep(.n-switch) { flex-shrink:0; align-self:center; }
</style>
