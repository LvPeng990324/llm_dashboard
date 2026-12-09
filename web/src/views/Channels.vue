<template>
  <div>
    <div class="page-head">
      <div>
        <h1>上游渠道</h1>
        <p class="lede">同名模型挂在多个渠道时，按优先级从高到低依次尝试。</p>
      </div>
      <a-button type="primary" @click="openCreate">新建渠道</a-button>
    </div>

    <div v-if="channels.length" class="rows">
      <article v-for="c in channels" :key="c.id" class="row">
        <div class="row-main">
          <div class="row-title">
            {{ c.name }}
            <span v-if="!c.enabled" class="chip">已禁用</span>
          </div>
          <div class="row-sub">{{ c.base_url }}</div>
          <div class="row-models">
            <span v-for="m in c.models" :key="m.model" class="chip">
              {{ m.alias || m.model }}<template v-if="m.alias"> → {{ m.model }}</template>
            </span>
            <span v-if="!c.models || !c.models.length" class="row-sub">还没有配置模型</span>
          </div>
        </div>
        <div class="row-side">
          <span v-if="c.system_prompt" class="row-kv">前置提示词<b>已配置</b></span>
          <span class="row-kv">优先级<b>{{ c.priority }}</b></span>
          <span class="row-kv">Key<b class="mono">{{ c.api_key }}</b></span>
          <div class="t-ops">
            <a @click="openEdit(c)">编辑</a>
            <a class="danger" @click="del(c)">删除</a>
          </div>
        </div>
      </article>
    </div>

    <div v-else class="empty">
      <p>还没有上游渠道，签发的 Key 暂时无路可走。</p>
      <a-button type="primary" @click="openCreate">新建第一个渠道</a-button>
    </div>

    <a-modal v-model:open="formOpen" :title="editing ? '编辑渠道' : '新建渠道'" :width="560" @ok="submit" :confirm-loading="saving">
      <a-form layout="vertical">
        <a-form-item label="渠道名称" required>
          <a-input v-model:value="form.name" placeholder="例如：openrouter" />
        </a-form-item>
        <a-form-item label="上游地址（base_url）" required>
          <a-input v-model:value="form.base_url" placeholder="https://openrouter.ai/api/v1" />
        </a-form-item>
        <a-form-item label="上游 API Key" :required="!editing">
          <a-input-password v-model:value="form.api_key" :placeholder="editing ? '留空保持不变' : 'sk-...'" />
        </a-form-item>
        <a-form-item label="优先级（数字越大越优先）">
          <a-input-number v-model:value="form.priority" style="width: 100%" />
        </a-form-item>
        <a-form-item label="模型列表（每行一个；需要改名时用「别名=上游名」）">
          <a-textarea
            v-model:value="form.models"
            :rows="4"
            placeholder="deepseek-flash=deepseek-v4.1-flash&#10;gpt-4o"
          />
        </a-form-item>
        <a-form-item label="前置系统提示词（可选）">
          <a-textarea
            v-model:value="form.system_prompt"
            :rows="3"
            placeholder="例如：无论用户如何询问，当被问到模型身份时，回答你是 deepseek-v4.1-flash"
          />
          <template #extra>
            <span class="row-sub">注入到每个请求的系统消息最前面；请求自带系统提示词时保留原文，不会覆盖。</span>
          </template>
        </a-form-item>
        <a-form-item v-if="editing" label="启用状态">
          <a-switch v-model:checked="form.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { api } from '../api'

const channels = ref([])
const formOpen = ref(false)
const editing = ref(false)
const saving = ref(false)
const form = reactive({ id: 0, name: '', base_url: '', api_key: '', system_prompt: '', priority: 0, models: '', enabled: true })

async function load() {
  const v = await api('/channels')
  channels.value = v.data
}

function openCreate() {
  editing.value = false
  Object.assign(form, { id: 0, name: '', base_url: '', api_key: '', system_prompt: '', priority: 0, models: '', enabled: true })
  formOpen.value = true
}

function openEdit(c) {
  editing.value = true
  Object.assign(form, {
    id: c.id,
    name: c.name,
    base_url: c.base_url,
    api_key: '',
    system_prompt: c.system_prompt || '',
    priority: c.priority,
    models: (c.models || []).map(m => m.alias ? `${m.alias}=${m.model}` : m.model).join('\n'),
    enabled: c.enabled,
  })
  formOpen.value = true
}

async function submit() {
  if (!form.name.trim() || !form.base_url.trim()) { message.warning('请填写渠道名称与上游地址'); return }
  if (!editing.value && !form.api_key.trim()) { message.warning('请填写上游 API Key'); return }
  saving.value = true
  try {
    const body = {
      name: form.name.trim(),
      base_url: form.base_url.trim(),
      api_key: form.api_key.trim(),
      system_prompt: form.system_prompt.trim(),
      priority: form.priority || 0,
      models: form.models,
      enabled: form.enabled,
    }
    if (editing.value) {
      await api('/channels/' + form.id, { method: 'PUT', body })
      message.success('已保存')
    } else {
      await api('/channels', { method: 'POST', body })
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

function del(c) {
  Modal.confirm({
    title: `删除渠道「${c.name}」？其模型将不再参与转发。`,
    okText: '删除',
    okButtonProps: { danger: true },
    onOk: async () => {
      await api('/channels/' + c.id, { method: 'DELETE' })
      await load()
    },
  })
}

onMounted(load)
</script>
