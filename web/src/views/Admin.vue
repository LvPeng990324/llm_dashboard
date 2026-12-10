<template>
  <div v-if="!authed" class="center-wrap">
    <div class="center-card">
      <div class="logo">
        <h2><span class="num">1000</span> 次分发平台</h2>
        <p>管理后台，请用管理密码进入。</p>
      </div>
      <a-input-password
        v-model:value="password"
        placeholder="管理密码"
        size="large"
        @keyup.enter="login"
      />
      <a-button type="primary" size="large" block :loading="loading" @click="login">进入后台</a-button>
      <p v-if="loginErr" class="inline-error">{{ loginErr }}</p>
    </div>
  </div>

  <template v-else>
    <header class="topbar">
      <span class="wordmark"><span class="num">1000</span> 次分发平台</span>
      <nav class="tabs">
        <button :class="{ on: tab === 'keys' }" @click="tab = 'keys'">API Key</button>
        <button :class="{ on: tab === 'templates' }" @click="tab = 'templates'">Key 模板</button>
        <button :class="{ on: tab === 'channels' }" @click="tab = 'channels'">上游渠道</button>
      </nav>
      <button class="quit" @click="logout">退出</button>
    </header>

    <main class="page">
      <Keys v-if="tab === 'keys'" @go-templates="tab = 'templates'" />
      <KeyTemplates v-else-if="tab === 'templates'" />
      <Channels v-else />
    </main>
  </template>
</template>

<script setup>
import { defineAsyncComponent, onMounted, ref } from 'vue'
import { api } from '../api'

const Keys = defineAsyncComponent(() => import('./Keys.vue'))
const KeyTemplates = defineAsyncComponent(() => import('./KeyTemplates.vue'))
const Channels = defineAsyncComponent(() => import('./Channels.vue'))

const authed = ref(false)
const password = ref('')
const loginErr = ref('')
const loading = ref(false)
const tab = ref('keys')

async function login() {
  loginErr.value = ''
  loading.value = true
  try {
    await api('/login', { method: 'POST', body: { password: password.value } })
    authed.value = true
    password.value = ''
  } catch (e) {
    loginErr.value = '密码不对，再试一次。'
  } finally {
    loading.value = false
  }
}

async function logout() {
  try { await api('/logout', { method: 'POST' }) } catch (e) { /* 忽略 */ }
  authed.value = false
}

onMounted(async () => {
  try {
    await api('/me')
    authed.value = true
  } catch (e) { /* 未登录 */ }
})
</script>
