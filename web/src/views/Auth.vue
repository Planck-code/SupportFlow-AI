<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ArrowRight, ChatLineRound, Tickets, CircleCheck, Connection } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import Brand from '../components/Brand.vue'
import { api } from '../api'
import { useSession } from '../stores/session'
const route = useRoute()
const router = useRouter()
const session = useSession()
const register = computed(() => route.name === 'register')
const email = ref('')
const password = ref('')
const name = ref('')
const busy = ref(false)
const invalid = ref('')
watch(register, () => { password.value=''; invalid.value='' })
async function submit() {
  if (busy.value) return
  invalid.value=''
  if (register.value && (!name.value.trim() || [...name.value.trim()].length>64)) { invalid.value='请输入 1 到 64 个字符的显示名称。'; return }
  const bytes = new TextEncoder().encode(password.value).length
  if (register.value && (bytes < 8 || bytes > 72)) { invalid.value='密码须为 8 到 72 字节。'; return }
  busy.value=true
  try {
    if (register.value) {
      await api.post('/auth/register',{ email:email.value, password:password.value, display_name:name.value.trim() })
      ElMessage.success('注册成功，请登录'); await router.replace('/login')
    } else {
      await session.login(email.value,password.value); await router.replace('/tickets')
    }
  } catch (error) { invalid.value = error.loginMessage || '' } finally { busy.value=false }
}
</script>
<template>
<main class="auth-screen">
 <section class="auth-aside">
  <Brand/>
  <div class="auth-intro"><span class="auth-rule"></span><h1>客服工单<br>协作工作台</h1>
   <div class="flow-map" aria-label="工单处理流程">
    <div v-for="(step,index) in ['用户提交','客服处理','解决归档']" :key="step"><span><el-icon><component :is="[Tickets,ChatLineRound,CircleCheck][index]"/></el-icon></span><small>{{step}}</small></div>
   </div>
  </div>
  <span class="auth-caption"><el-icon><Connection/></el-icon> SupportFlow AI</span>
 </section>
 <section class="auth-form-side">
  <form class="auth-form" @submit.prevent="submit">
   <div class="form-logo"><Brand/></div>
   <h2>{{register ? '创建普通用户账号' : '登录工作台'}}</h2>
   <p class="muted">{{register ? '注册后即可提交问题、查看工单进度。' : '使用你的账号进入工单工作空间。'}}</p>
   <label v-if="register">显示名称<input v-model="name" autocomplete="name" required maxlength="64"></label>
   <label>邮箱<input v-model.trim="email" type="email" placeholder="name@example.com" autocomplete="username" required></label>
   <label>密码<input v-model="password" type="password" :autocomplete="register?'new-password':'current-password'" required></label>
   <p v-if="invalid" role="alert" class="invalid">{{invalid}}</p>
   <el-button type="primary" native-type="submit" :loading="busy" class="auth-submit">{{register?'注册账号':'登录'}}<el-icon><ArrowRight/></el-icon></el-button>
   <div class="auth-alt">{{register?'已有账号？':'还没有账号？'}} <router-link :to="register?'/login':'/register'">{{register?'返回登录':'注册普通用户'}}</router-link></div>
  </form>
 </section>
</main>
</template>
