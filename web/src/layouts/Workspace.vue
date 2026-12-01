<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Tickets, MessageBox, UserFilled, SwitchButton, ArrowRight, Fold, Expand, User } from '@element-plus/icons-vue'
import Brand from '../components/Brand.vue'
import { useSession } from '../stores/session'
import { roles, dateTime } from '../utils/labels'
const session = useSession()
const route = useRoute()
const router = useRouter()
const collapsed = ref(false)
const profile = ref(false)
const menu = computed(() => [
  { to: '/tickets', label: session.user?.role === 'admin' ? '全部工单' : '我的工单', icon: Tickets },
  ...(session.user?.role === 'agent' ? [{ to: '/queue', label: '未分配队列', icon: MessageBox }] : []),
  ...(session.user?.role === 'admin' ? [{ to: '/staff', label: '工作人员', icon: UserFilled }] : []),
])
const current = computed(() => menu.value.find(item => route.path.startsWith(item.to))?.label || '工单详情')
const homeLabel = computed(() => ({ admin: '管理工作台', agent: '客服工作台', user: '用户工作台' })[session.user?.role])
function logout() { session.clear(); router.replace('/login') }
</script>
<template>
<div v-if="session.user" class="workspace" :class="{ collapsed }">
 <aside class="sidebar">
  <router-link to="/tickets" class="side-brand" title="SupportFlow AI"><Brand /></router-link>
  <div class="nav-heading">工作空间</div>
  <nav aria-label="角色菜单">
   <router-link v-for="item in menu" :key="item.to" :to="item.to" :title="item.label" :class="{active:route.path.startsWith(item.to)}">
    <el-icon><component :is="item.icon"/></el-icon><span>{{ item.label }}</span>
   </router-link>
  </nav>
  <div class="side-account"><button @click="profile = true" title="账号信息"><el-icon><User/></el-icon><span>账号信息</span></button></div>
 </aside>
 <div class="workbody">
  <header class="topbar">
    <div class="crumb"><button class="icon-button" @click="collapsed=!collapsed" aria-label="切换导航"><el-icon><component :is="collapsed ? Expand : Fold"/></el-icon></button>
      <span>SupportFlow AI</span><el-icon><ArrowRight/></el-icon><strong>{{ homeLabel }}</strong></div>
    <div class="top-account"><button @click="profile=true" class="identity"><span class="avatar">{{ session.user.display_name.slice(0,1) }}</span><span>{{ session.user.display_name }}</span></button><span class="role-label">{{ roles[session.user.role] }}</span><button class="icon-button" @click="logout" aria-label="退出登录" title="退出登录"><el-icon><SwitchButton/></el-icon></button></div>
  </header>
  <main class="content"><router-view :key="route.path"/></main>
  <footer class="workspace-foot"><span>SupportFlow AI</span><span>{{ current }}</span></footer>
 </div>
 <el-dialog v-model="profile" title="账号信息" width="min(430px, 94vw)">
  <dl class="account-info"><dt>显示名称</dt><dd>{{session.user.display_name}}</dd><dt>邮箱</dt><dd>{{session.user.email}}</dd><dt>账号角色</dt><dd>{{roles[session.user.role]}}</dd><dt>注册时间</dt><dd>{{dateTime(session.user.created_at)}}</dd></dl>
  <template #footer><el-button @click="logout">退出登录</el-button><el-button type="primary" @click="profile=false">完成</el-button></template>
 </el-dialog>
</div>
</template>
