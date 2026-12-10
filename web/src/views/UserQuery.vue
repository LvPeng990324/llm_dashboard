<template>
  <div class="center-wrap">
    <div class="center-card" style="width: 420px">
      <div class="logo">
        <h2><span class="num">1000</span> 次分发平台</h2>
        <p>输入 Key，看看还能用多少次。</p>
      </div>
      <div class="query-box">
        <a-input
          v-model:value="key"
          placeholder="sk-…"
          size="large"
          @keyup.enter="query"
        />
        <a-button type="primary" size="large" :loading="loading" @click="query">查询</a-button>
      </div>

      <!-- 查询结果：一张票 -->
      <div v-if="result" class="ticket-result">
        <div class="tr-head">
          <span class="tr-name">{{ result.name || '未命名' }}</span>
          <span v-if="!result.enabled" class="stamp">停用</span>
          <span v-else-if="result.expired" class="stamp">过期</span>
          <span v-else-if="result.remaining === 0" class="stamp">用尽</span>
          <span v-else class="live"><i></i>可用</span>
        </div>
        <div class="tr-body">
          <div class="tr-count num">{{ result.request_limit > 0 ? result.remaining : '∞' }}</div>
          <div class="tr-count-label">{{ result.request_limit > 0 ? `次剩余，共 ${result.request_limit} 次` : '不限次数' }}</div>
          <div v-if="result.request_limit > 0" class="tr-meter">
            <div :style="{ width: meterPct + '%' }"></div>
          </div>
          <div class="tr-foot">
            <span>已用 {{ result.used_count }} 次</span>
            <span>{{ result.expires_at ? '到期 ' + fmtTime(result.expires_at) : '永不过期' }}</span>
          </div>
        </div>
      </div>

      <p v-if="errMsg" class="inline-error">{{ errMsg }}</p>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'
import { api, fmtTime } from '../api'

const key = ref('')
const result = ref(null)
const errMsg = ref('')
const loading = ref(false)

const meterPct = computed(() => {
  if (!result.value || result.value.request_limit <= 0) return 0
  return Math.min(100, Math.round((result.value.used_count / result.value.request_limit) * 100))
})

async function query() {
  if (!key.value.trim()) return
  loading.value = true
  errMsg.value = ''
  result.value = null
  try {
    result.value = await api('/public/query?key=' + encodeURIComponent(key.value.trim()))
  } catch (e) {
    errMsg.value = e.status === 404 ? '没有找到这个 Key，检查一下有没有输错。' : e.message
  } finally {
    loading.value = false
  }
}
</script>
