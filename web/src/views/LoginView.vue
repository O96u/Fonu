<template>
  <div class="auth-page">
    <div class="auth-card">
      <div class="auth-brand">
        <img class="auth-brand__logo" :src="logoImg" alt="Fonu" />
        <div>
          <h1>Fonu</h1>
          <p>让 NAS 访问更简单</p>
        </div>
      </div>

      <h2 class="auth-title">登录管理后台</h2>
      <n-alert v-if="restoreIgnored.length" type="warning" title="备份已校验，部分凭据已忽略" style="margin-bottom:16px"><p>以下凭据无法解密，请登录后重新配置；相关功能可能已暂停。</p><ul><li v-for="(item,index) in restoreIgnored" :key="index">{{item}}</li></ul></n-alert>

      <n-form @submit.prevent="submit">
        <n-form-item label="用户名">
          <n-input v-model:value="username" size="large" placeholder="请输入用户名" autocomplete="username" />
        </n-form-item>
        <n-form-item label="密码">
          <n-input v-model:value="password" type="password" show-password-on="click" size="large" placeholder="请输入密码" autocomplete="current-password" />
        </n-form-item>
        <n-button type="primary" block size="large" :loading="loading" attr-type="submit">登录</n-button>
      </n-form>

      <p class="auth-hint">登录后可在右上角账户菜单中修改用户名和密码。</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { NAlert, NButton, NForm, NFormItem, NInput, useMessage } from 'naive-ui'
import { api } from '../api/client'
import { invalidateRouteAuth } from '../router'
import logoImg from '../assets/brand/logo.png'

const router = useRouter()
const message = useMessage()
const username = ref('')
const password = ref('')
const loading = ref(false)
const restoreIgnored=ref<string[]>(Array.isArray(history.state?.restoreIgnored)?history.state.restoreIgnored.filter((v:unknown):v is string=>typeof v==='string'):[])

onMounted(() => {
  if (history.state?.restored && !restoreIgnored.value.length) {
    message.info('备份已恢复，请使用备份中的账号登录')
  }
})

async function submit() {
  loading.value = true
  try {
    await api.login(username.value, password.value)
    invalidateRouteAuth()
    message.success('登录成功')
    await router.push({ name: 'dashboard' })
  } catch (error) {
    message.error(error instanceof Error ? error.message : '登录失败')
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.auth-page {
  height: 100%;
  overflow: auto;
  display: grid;
  place-items: center;
  padding: var(--fonu-space-5);
  background: var(--fonu-bg);
}

.auth-card {
  width: 100%;
  max-width: 400px;
  background: var(--fonu-surface);
  border: 1px solid var(--fonu-border);
  border-radius: var(--fonu-radius);
  box-shadow: var(--fonu-shadow-md);
  padding: var(--fonu-space-6) var(--fonu-space-5);
}

.auth-brand {
  display: flex;
  align-items: center;
  gap: var(--fonu-space-4);
  margin-bottom: var(--fonu-space-5);
}

.auth-brand__logo {
  width: 48px;
  height: 48px;
  border-radius: var(--fonu-radius);
  object-fit: cover;
  box-shadow: none;
}

.auth-brand h1 {
  margin: 0;
  font-size: 26px;
  font-weight: 700;
}

.auth-brand p {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--fonu-text-muted);
}

.auth-title {
  margin: 0 0 var(--fonu-space-5);
  font-size: 16px;
  font-weight: 600;
  color: var(--fonu-text);
}

.auth-hint {
  margin: var(--fonu-space-4) 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--fonu-text-muted);
}
</style>
