// fetch 封装：统一前缀、{error} 解析、err.status 挂状态码。
import dayjs from 'dayjs'

export async function api(path, opts = {}) {
  const r = await fetch('/api' + path, {
    method: opts.method || 'GET',
    headers: { 'Content-Type': 'application/json' },
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  })
  let data = {}
  try { data = await r.json() } catch (e) { /* 空响应 */ }
  if (!r.ok) {
    const err = new Error(data.error || ('HTTP ' + r.status))
    err.status = r.status
    throw err
  }
  return data
}

export function fmtTime(v) {
  if (!v) return '-'
  return dayjs(v).format('YYYY-MM-DD HH:mm:ss')
}

// 把秒数说成人话：优先用能整除的最大单位（0 = 永不过期）。
export function fmtDuration(seconds) {
  const s = Number(seconds) || 0
  if (s <= 0) return '永不过期'
  if (s % 86400 === 0) return `${s / 86400} 天`
  if (s % 3600 === 0) return `${s / 3600} 小时`
  if (s % 60 === 0) return `${s / 60} 分钟`
  return `${s} 秒`
}
