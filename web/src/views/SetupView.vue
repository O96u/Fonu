<template>
  <div class="auth-page">
    <div class="auth-card">
      <div class="auth-brand">
        <img class="auth-brand__logo" :src="logoImg" alt="Fonu" />
        <div>
          <h1>Fonu</h1>
          <p>Go 原生网关 · WAF · FRP</p>
        </div>
      </div>

      <h2 class="auth-title">创建管理员账号</h2>

      <n-form @submit.prevent="submit">
        <n-form-item label="用户名">
          <n-input v-model:value="username" size="large" placeholder="请输入用户名" autocomplete="username" />
        </n-form-item>
        <n-form-item label="密码">
          <n-input v-model:value="password" type="password" show-password-on="click" size="large" placeholder="至少 8 位" autocomplete="new-password" />
        </n-form-item>
        <n-form-item label="确认密码">
          <n-input v-model:value="confirmPassword" type="password" show-password-on="click" size="large" placeholder="请再次输入密码" autocomplete="new-password" />
        </n-form-item>
        <n-button type="primary" block size="large" :loading="loading" attr-type="submit">创建并登录</n-button>
      </n-form>

      <p class="auth-hint">首次使用只需创建管理员账号。登录后在「反向代理」中按需配置服务监听端口和域名，无需预先占用 80/443。账户可在右上角菜单中修改。</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NForm, NFormItem, NInput, useMessage } from 'naive-ui'
import { api } from '../api/client'
import { invalidateRouteAuth } from '../router'
import logoImg from '../assets/brand/logo.png'

const router = useRouter()
const message = useMessage()
const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const loading = ref(false)

async function submit() {
  if (!username.value.trim()) {
    message.error('请输入用户名')
    return
  }
  if (password.value.length < 8) {
    message.error('密码长度至少 8 位')
    return
  }
  if (password.value !== confirmPassword.value) {
    message.error('两次输入的密码不一致')
    return
  }

  loading.value = true
  try {
    await api.setup(username.value.trim(), password.value)
    invalidateRouteAuth()
    message.success('管理员已创建')
    await router.push({ name: 'dashboard' })
  } catch (error) {
    message.error(error instanceof Error ? error.message : '创建失败')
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
