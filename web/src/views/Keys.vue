<template>
  <div>
    <div class="page-head">
      <div>
        <h1>API Key</h1>
        <p class="lede">每一张票都有自己的次数和期限，用完或过期即止。</p>
      </div>
      <a-button type="primary" @click="openCreate">签发新 Key</a-button>
    </div>

    <div v-if="keys.length" class="tickets">
      <article v-for="k in keys" :key="k.id" class="ticket" :class="{ 'is-dead': isDead(k) }">
        <div class="t-main">
          <div class="t-title">
            <span class="t-name">{{ k.name }}</span>
            <a class="t-key mono" title="点击复制完整 Key" @click="copy(k.key)">{{ maskKey(k.key) }}</a>
          </div>

          <div class="t-quota">
            <span class="t-count num">{{ quotaText(k) }}</span>
            <span class="t-quota-label">{{ quotaLabel(k) }}</span>
            <div v-if="k.request_limit > 0" class="meter">
              <div class="meter-used" :style="{ width: usedPct(k) + '%' }"></div>
            </div>
          </div>

          <div class="t-meta">
            <span>到期 {{ k.expires_at ? fmtTime(k.expires_at) : '永不过期' }}</span>
            <span>已用 {{ k.used_count }} 次</span>
            <span>签发于 {{ fmtTime(k.created_at) }}</span>
          </div>
        </div>

        <div class="t-perf"></div>

        <div class="t-stub">
          <span v-if="k.expired" class="stamp">过期</span>
          <span v-else-if="!k.enabled" class="stamp">停用</span>
          <span v-else-if="k.remaining === 0" class="stamp">用尽</span>
          <span v-else class="live"><i></i>可用</span>

          <div class="t-ops">
            <a @click="openEdit(k)">编辑</a>
            <a @click="resetUsage(k)">重置用量</a>
            <a class="danger" @click="del(k)">删除</a>
          </div>
        </div>
      </article>
    </div>

    <div v-else class="empty">
      <p>还没有签发过任何 Key。</p>
      <a-button type="primary" @click="openCreate">签发第一张票</a-button>
    </div>
  </div>

  <!-- 签发 / 编辑弹窗 -->
  <a-modal v-model:open="formOpen" :title="editing ? '编辑 API Key' : '签发 API Key'" :width="520" @ok="submit" :confirm-loading="saving">
    <a-form layout="vertical">
      <a-form-item label="名称（备注，如：日卡-1000次）" required>
        <a-input v-model:value="form.name" placeholder="例如：日卡-1000次" />
      </a-form-item>
      <a-form-item label="可请求次数（0 = 不限次数）">
        <a-input-number v-model:value="form.request_limit" :min="0" style="width: 100%" />
      </a-form-item>
      <a-form-item label="有效天数（0 = 永不过期）">
        <a-input-number v-model:value="form.expires_in_days" :min="0" style="width: 100%" />
        <div class="row-sub">签发后按当前时间加 {{ form.expires_in_days || 0 }} 天计算到期时刻。</div>
      </a-form-item>
      <a-form-item v-if="editing" label="启用状态">
        <a-switch v-model:checked="form.enabled" />
      </a-form-item>
    </a-form>
  </a-modal>

  <!-- 签发成功：唯一一次完整展示 key -->
  <a-modal v-model:open="createdOpen" title="Key 已签发" :width="520" :footer="null">
    <p class="inline-error" style="margin-top: 0">完整 Key 只显示这一次，请立即复制保存。</p>
    <pre class="token-full mono">{{ createdKey }}</pre>
    <div style="margin-top: 14px; display: flex; gap: 10px">
      <a-button type="primary" @click="copy(createdKey)">复制</a-button>
      <a-button @click="createdOpen = false">关闭</a-button>
    </div>
  </a-modal>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { api, fmtTime } from '../api'

const keys = ref([])
const formOpen = ref(false)
const editing = ref(false)
const saving = ref(false)
const createdOpen = ref(false)
const createdKey = ref('')
const form = reactive({ id: 0, name: '', request_limit: 1000, expires_in_days: 0, enabled: true })

function isDead(k) {
  return k.expired || !k.enabled || k.remaining === 0
}

// 大数字：有限额显示剩余，无限额显示已用
function quotaText(k) {
  if (k.request_limit > 0) return k.remaining
  return '∞'
}

function quotaLabel(k) {
  if (k.request_limit > 0) return `次剩余，共 ${k.request_limit} 次`
  return `不限次数，已用 ${k.used_count} 次`
}

function usedPct(k) {
  if (k.request_limit <= 0) return 0
  return Math.min(100, Math.round((k.used_count / k.request_limit) * 100))
}

async function load() {
  const v = await api('/keys')
  keys.value = v.data
}

function openCreate() {
  editing.value = false
  Object.assign(form, { id: 0, name: '', request_limit: 1000, expires_in_days: 0, enabled: true })
  formOpen.value = true
}

function openEdit(k) {
  editing.value = true
  // 编辑时把已有到期时刻换算回剩余天数（向上取整，含当天），
  // 0 表示原本永不过期；保存时按新的天数重新计算。
  let days = 0
  if (k.expires_at) {
    const ms = new Date(k.expires_at).getTime() - Date.now()
    days = Math.max(1, Math.ceil(ms / 86400000))
  }
  Object.assign(form, {
    id: k.id,
    name: k.name,
    request_limit: k.request_limit,
    expires_in_days: days,
    enabled: k.enabled,
  })
  formOpen.value = true
}

async function submit() {
  if (!form.name.trim()) { message.warning('请填写名称'); return }
  saving.value = true
  try {
    const days = Math.max(0, form.expires_in_days || 0)
    if (editing.value) {
      await api('/keys/' + form.id, { method: 'PUT', body: {
        name: form.name.trim(),
        request_limit: form.request_limit || 0,
        expires_in_days: days,
        enabled: form.enabled,
      } })
      message.success('已保存')
    } else {
      const v = await api('/keys', { method: 'POST', body: {
        name: form.name.trim(),
        request_limit: form.request_limit || 0,
        expires_in_days: days,
      } })
      createdKey.value = v.key
      createdOpen.value = true
    }
    formOpen.value = false
    await load()
  } catch (e) {
    message.error(e.message)
  } finally {
    saving.value = false
  }
}

function resetUsage(k) {
  Modal.confirm({
    title: `把「${k.name}」的已用次数清零？`,
    onOk: async () => {
      await api('/keys/' + k.id + '/reset-usage', { method: 'POST' })
      message.success('已重置')
      await load()
    },
  })
}

function del(k) {
  Modal.confirm({
    title: `删除「${k.name}」？使用它的客户端会立即失效。`,
    okText: '删除',
    okButtonProps: { danger: true },
    onOk: async () => {
      await api('/keys/' + k.id, { method: 'DELETE' })
      await load()
    },
  })
}

function maskKey(k) {
  if (!k) return ''
  return k.length > 12 ? k.slice(0, 7) + '…' + k.slice(-4) : k
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text)
    message.success('已复制到剪贴板')
  } catch (e) {
    message.error('复制失败：' + e.message)
  }
}

onMounted(load)
</script>
