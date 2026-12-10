<template>
  <div class="duration">
    <a-input-number
      v-model:value="amount"
      :min="0"
      :precision="0"
      placeholder="0"
      class="duration-amount"
    />
    <a-select v-model:value="unit" :options="unitOptions" class="duration-unit" />
  </div>
</template>

<script setup>
// 有效期输入：左边数字 + 右边单位（分钟 / 小时 / 天），对外统一用秒。
import { ref, watch } from 'vue'

const props = defineProps({
  modelValue: { type: Number, default: 0 },
})
const emit = defineEmits(['update:modelValue'])

const UNIT_SECONDS = { minute: 60, hour: 3600, day: 86400 }
const unitOptions = [
  { value: 'minute', label: '分钟' },
  { value: 'hour', label: '小时' },
  { value: 'day', label: '天' },
]

const amount = ref(0)
const unit = ref('day')

function toSeconds(a, u) {
  return Math.max(0, Math.round((Number(a) || 0) * UNIT_SECONDS[u]))
}

// 外部值变化时，选「能整除的最大单位」回填，避免 90 分钟显示成 1.5 小时
watch(
  () => props.modelValue,
  (v) => {
    const secs = Number(v) || 0
    if (secs === toSeconds(amount.value, unit.value)) return
    if (secs <= 0) {
      amount.value = 0
      unit.value = 'day'
    } else if (secs % UNIT_SECONDS.day === 0) {
      unit.value = 'day'
      amount.value = secs / UNIT_SECONDS.day
    } else if (secs % UNIT_SECONDS.hour === 0) {
      unit.value = 'hour'
      amount.value = secs / UNIT_SECONDS.hour
    } else {
      unit.value = 'minute'
      amount.value = Math.ceil(secs / UNIT_SECONDS.minute)
    }
  },
  { immediate: true },
)

// 内部改动后同步秒数给父组件
watch([amount, unit], () => {
  const secs = toSeconds(amount.value, unit.value)
  if (secs !== props.modelValue) emit('update:modelValue', secs)
})
</script>
