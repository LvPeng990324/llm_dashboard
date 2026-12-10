<template>
  <div>
    <div class="page-head">
      <div>
        <h1>Key 模板</h1>
        <p class="lede">模板就是一套预设的次数与期限，签发时选一个即可，不用每次手填。</p>
      </div>
      <a-button type="primary" @click="openCreate">新建模板</a-button>
    </div>

    <div v-if="templates.length" class="rows">
      <article v-for="t in templates" :key="t.id" class="row">
        <div class="row-main">
          <div class="row-title">{{ t.name }}</div>
          <div class="row-sub">签发后 {{ quotaText(t) }}</div>
        </div>
        <div class="row-side">
          <span class="row-kv">次数<b>{{ t.request_limit > 0 ? t.request_limit : '不限' }}</b></span>
          <span class="row-kv">有效期<b>{{ t.ttl_seconds > 0 ? fmtDuration(t.ttl_seconds) : '永久' }}</b></span>
          <div class="t-ops">
            <a @click="openEdit(t)">编辑</a>
            <a class="danger" @click="del(t)">删除</a>
          </div>
        </div>
      </article>
    </div>

    <div v-else class="empty">
      <p>还没有 Key 模板，签发页将无模板可选。</p>
      <a-button type="primary" @click="openCreate">新建第一个模板</a-button>
    </div>

    <a-modal
      v-model:open="formOpen"
      :title="editing ? '编辑模板' : '新建模板'"
      :width="520"
      :confirm-loading="saving"
      @ok="submit"
    >
      <a-form layout="vertical">
        <a-form-item label="模板名称" required>
          <a-input v-model:value="form.name" placeholder="例如：日卡-1000次" />
        </a-form-item>
        <a-form-item label="可请求次数（0 = 不限次数）">
          <a-input-number v-model:value="form.request_limit" :min="0" style="width: 100%" />
        </a-form-item>
        <a-form-item label="有效期（0 = 永不过期）">
          <DurationInput v-model="form.ttl_seconds" />
          <template #extra>
            <span class="row-sub">从签发那一刻起算；改模板只影响之后签发的 Key，已签发的不变。</span>
          </template>
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { api, fmtDuration } from '../api'
import DurationInput from '../components/DurationInput.vue'

const templates = ref([])
const formOpen = ref(false)
const editing = ref(false)
const saving = ref(false)
const form = reactive({ id: 0, name: '', request_limit: 1000, ttl_seconds: 86400 })

function quotaText(t) {
  const count = t.request_limit > 0 ? `${t.request_limit} 次` : '不限次数'
  const ttl = t.ttl_seconds > 0 ? `${fmtDuration(t.ttl_seconds)}后到期` : '永不过期'
  return `${count} · ${ttl}`
}

async function load() {
  const v = await api('/key-templates')
  templates.value = v.data || []
}

function openCreate() {
  editing.value = false
  Object.assign(form, { id: 0, name: '', request_limit: 1000, ttl_seconds: 86400 })
  formOpen.value = true
}

function openEdit(t) {
  editing.value = true
  Object.assign(form, {
    id: t.id,
    name: t.name,
    request_limit: t.request_limit,
    ttl_seconds: t.ttl_seconds,
  })
  formOpen.value = true
}

async function submit() {
  const name = form.name.trim()
  if (!name) { message.warning('请填写模板名称'); return }
  saving.value = true
  try {
    const body = {
      name,
      request_limit: form.request_limit || 0,
      ttl_seconds: form.ttl_seconds || 0,
    }
    if (editing.value) {
      await api('/key-templates/' + form.id, { method: 'PUT', body })
      message.success('已保存')
    } else {
      await api('/key-templates', { method: 'POST', body })
      message.success('已创建')
    }
    formOpen.value = false
    await load()
  } catch (e) {
    message.error(e.message)
  } finally {
    saving.value = false
  }
}

function del(t) {
  Modal.confirm({
    title: `删除模板「${t.name}」？已签发的 Key 不受影响。`,
    okText: '删除',
    okButtonProps: { danger: true },
    onOk: async () => {
      await api('/key-templates/' + t.id, { method: 'DELETE' })
      await load()
    },
  })
}

onMounted(load)
</script>
