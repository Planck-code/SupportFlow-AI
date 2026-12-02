import axios from 'axios'
import { ElMessage } from 'element-plus'

export const tokenKey = 'supportflow.session'
export const api = axios.create({ baseURL: '/api/v1', timeout: 15000 })

const messages = {
  400: '输入内容有误，请检查后重试。',
  401: '登录已失效，请重新登录。',
  403: '当前账号无权执行此操作。',
  404: '记录不存在，或你已失去访问权限。',
  409: '记录状态已变化或邮箱已被使用，请核对后重试。',
  500: '服务处理失败，请稍后重试。',
  502: '模型服务调用失败，仍可继续人工回复。',
  503: '服务暂不可用，请稍后重试。',
  413: '请求内容过大。',
  504: '请求超时，请刷新并核对当前状态。',
}

api.interceptors.request.use(config => {
  const token = sessionStorage.getItem(tokenKey)
  if (token) config.headers.Authorization = 'Bearer ' + token
  return config
})

api.interceptors.response.use(response => response, error => {
  if (axios.isCancel(error)) return Promise.reject(error)
  const status = error.response?.status
  const login = error.config?.url === '/auth/login'
  let message = messages[status] || (error.code === 'ECONNABORTED' ? '请求超时，请刷新后重试。' : '无法连接服务，请检查网络。')
  const code = error.response?.data?.code
  const generating = error.config?.method === 'post' && /^\/tickets\/\d+\/ai-runs$/.test(error.config?.url || '')
  if (code === 'database_timeout') message = '数据库操作超时，请刷新并核对当前状态。'
  if (generating && code === 'ai_timeout') message = '模型响应超时，仍可继续人工回复。'
  if (login && (status === 429 || status === 503)) {
    const wait = Number(error.response.headers['retry-after'])
    error.loginMessage = status === 503 ? '登录服务暂不可用，请稍后再试。'
      : Number.isSafeInteger(wait) && wait > 0 ? `登录尝试过于频繁，请在 ${wait} 秒后再试。` : '登录尝试过于频繁，请稍后再试。'
    message = error.loginMessage
  }
  if (status === 401 && login) message = '邮箱或密码错误。'
  if (status === 401 && !login && error.config?.headers?.Authorization === 'Bearer ' + sessionStorage.getItem(tokenKey)) {
    sessionStorage.removeItem(tokenKey)
    window.dispatchEvent(new Event('supportflow:unauthorized'))
  }
  ElMessage({ type: 'error', message, grouping: true })
  return Promise.reject(error)
})
