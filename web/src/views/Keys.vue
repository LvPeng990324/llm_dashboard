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
            <span class="t-name" :class="{ 'is-blank': !k.name }">{{ k.name || '未命名' }}</span>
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

  <!-- 签发：只选模板，名称选填 -->
  <a-modal
    v-model:open="createOpen"
    title="签发 API Key"
    :width="520"
    :ok-button-props="{ disabled: !templates.length }"
    :confirm-loading="saving"
    @ok="submitCreate"
  >
    <a-form v-if="templates.length" layout="vertical">
      <a-form-item label="Key 模板" required>
        <a-select
          v-model:value="createForm.template_id"
          :options="templateOptions"
          placeholder="选择已配置好的 Key 模板"
        />
        <div class="row-sub">{{ previewText }}</div>
      </a-form-item>
      <a-form-item label="名称（选填，备注签发给谁）">
        <a-input v-model:value="createForm.name" placeholder="例如：张三-日卡；可留空、可重复" />
      </a-form-item>
    </a-form>
    <template v-else>
      <p style="margin-top: 0">还没有 Key 模板，先建一个模板再来签发。</p>
      <div class="t-ops">
        <a @click="goTemplates">去配置模板</a>
      </div>
    </template>
  </a-modal>

  <!-- 编辑：改名称 / 次数 / 天数 / 启停 -->
  <a-modal v-model:open="formOpen" title="编辑 API Key" :width="520" :confirm-loading="saving" @ok="submitEdit">
    <a-form layout="vertical">
      <a-form-item label="名称（选填，备注）">
        <a-input v-model:value="form.name" placeholder="例如：张三-日卡；可留空、可重复" />
      </a-form-item>
      <a-form-item label="可请求次数（0 = 不限次数）">
        <a-input-number v-model:value="form.request_limit" :min="0" style="width: 100%" />
      </a-form-item>
      <a-form-item label="有效期（0 = 永不过期）">
        <DurationInput v-model="form.ttl_seconds" />
        <div class="row-sub">{{ ttlHint }}</div>
      </a-form-item>
      <a-form-item label="启用状态">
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
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { api, fmtDuration, fmtTime } from '../api'
import DurationInput from '../components/DurationInput.vue'

const emit = defineEmits(['go-templates'])

const keys = ref([])
const templates = ref([])
const createOpen = ref(false)
const formOpen = ref(false)
const saving = ref(false)
const createdOpen = ref(false)
const createdKey = ref('')

const createForm = reactive({ template_id: undefined, name: '' })
const form = reactive({ id: 0, name: '', request_limit: 1000, ttl_seconds: 0, enabled: true })

const templateOptions = computed(() =>
  templates.value.map(t => ({ value: t.id, label: `${t.name}（${templateQuota(t)}）` })),
)

const selectedTemplate = computed(() => templates.value.find(t => t.id === createForm.template_id))

const previewText = computed(() => {
  const t = selectedTemplate.value
  if (!t) return '模板决定这张票的次数与期限。'
  return `签发后：${templateQuota(t)}。`
})

const ttlHint = computed(() =>
  form.ttl_seconds > 0
    ? `保存后按当前时间加 ${fmtDuration(form.ttl_seconds)} 重新计算到期时刻。`
    : '填 0 表示永不过期。',
)

function templateQuota(t) {
  const count = t.request_limit > 0 ? `${t.request_limit} 次` : '不限次数'
  const ttl = t.ttl_seconds > 0 ? `${fmtDuration(t.ttl_seconds)}后到期` : '永不过期'
  return `${count} · ${ttl}`
}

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
  const [kv, tv] = await Promise.all([api('/keys'), api('/key-templates')])
  keys.value = kv.data
  templates.value = tv.data || []
}

function openCreate() {
  createForm.template_id = templates.value.length ? templates.value[0].id : undefined
  createForm.name = ''
  createOpen.value = true
}

function goTemplates() {
  createOpen.value = false
  emit('go-templates')
}

function openEdit(k) {
  // 编辑时把已有到期时刻换算回剩余时长（秒），0 表示原本永不过期；
  // 已过期或不足 1 分钟的按 1 分钟算，避免一保存就立刻过期。
  let ttl = 0
  if (k.expires_at) {
    const ms = new Date(k.expires_at).getTime() - Date.now()
    ttl = Math.max(60, Math.ceil(ms / 1000))
  }
  Object.assign(form, {
    id: k.id,
    name: k.name,
    request_limit: k.request_limit,
    ttl_seconds: ttl,
    enabled: k.enabled,
  })
  formOpen.value = true
}

async function submitCreate() {
  if (!createForm.template_id) { message.warning('请选择一个 Key 模板'); return }
  saving.value = true
  try {
    const v = await api('/keys', { method: 'POST', body: {
      template_id: createForm.template_id,
      name: createForm.name.trim(),
    } })
    createdKey.value = v.key
    createdOpen.value = true
    createOpen.value = false
    await load()
  } catch (e) {
    message.error(e.message)
  } finally {
    saving.value = false
  }
}

async function submitEdit() {
  saving.value = true
  try {
    await api('/keys/' + form.id, { method: 'PUT', body: {
      name: form.name.trim(),
      request_limit: form.request_limit || 0,
      ttl_seconds: form.ttl_seconds || 0,
      enabled: form.enabled,
    } })
    message.success('已保存')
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
    title: `把「${k.name || '未命名'}」的已用次数清零？`,
    onOk: async () => {
      await api('/keys/' + k.id + '/reset-usage', { method: 'POST' })
      message.success('已重置')
      await load()
    },
  })
}

function del(k) {
  Modal.confirm({
    title: `删除「${k.name || '未命名'}」？使用它的客户端会立即失效。`,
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
