import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api, tokenKey } from '../api'

export const useSession = defineStore('session', () => {
  const user = ref(null)
  async function identify() {
    const token = sessionStorage.getItem(tokenKey)
    if (!token) { user.value = null; return null }
    const { data } = await api.get('/users/me')
    if (sessionStorage.getItem(tokenKey) === token) user.value = data
    return user.value
  }
  async function login(email, password) {
    const { data } = await api.post('/auth/login', { email, password })
    sessionStorage.setItem(tokenKey, data.access_token)
    try { await identify() } catch (error) { clear(); throw error }
  }
  function clear() {
    sessionStorage.removeItem(tokenKey)
    user.value = null
  }
  return { user, identify, login, clear }
})
