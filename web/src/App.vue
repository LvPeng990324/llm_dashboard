<template>
  <a-config-provider :theme="antdTheme">
    <Admin v-if="isAdmin" />
    <UserQuery v-else />
  </a-config-provider>
</template>

<script setup>
import { computed, defineAsyncComponent } from 'vue'

// 入口按路径切换：/admin 为管理后台，/user-query 为用户查询页。
// 两端完全独立：管理端走 session + /api/keys，用户页免登录走 /api/public/query。
const Admin = defineAsyncComponent(() => import('./views/Admin.vue'))
const UserQuery = defineAsyncComponent(() => import('./views/UserQuery.vue'))

const isAdmin = computed(() => {
  const p = window.location.pathname
  return p === '/admin' || p.startsWith('/admin/')
})

// antd 主题对齐票券 token：松绿主色、小圆角、字体继承
const antdTheme = {
  token: {
    colorPrimary: '#1f5c46',
    colorInfo: '#1f5c46',
    colorLink: '#1f5c46',
    borderRadius: 3,
    fontFamily: 'inherit',
  },
}
</script>
