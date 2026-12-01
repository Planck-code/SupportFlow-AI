import { createRouter, createWebHistory } from 'vue-router'
import { useSession } from '../stores/session'
import { tokenKey } from '../api'
import Workspace from '../layouts/Workspace.vue'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('../views/Auth.vue') },
    { path: '/register', name: 'register', component: () => import('../views/Auth.vue') },
    { path: '/', component: Workspace, children: [
      { path: '', redirect: '/tickets' },
      { path: 'tickets', component: () => import('../views/TicketList.vue') },
      { path: 'queue', meta: { roles: ['agent'] }, component: () => import('../views/TicketList.vue') },
      { path: 'tickets/:id(\\d+)', component: () => import('../views/TicketDetail.vue') },
      { path: 'staff', meta: { roles: ['admin'] }, component: () => import('../views/Staff.vue') },
    ] },
    { path: '/:pathMatch(.*)*', redirect: '/tickets' },
  ],
})
router.beforeEach(async to => {
  const session = useSession()
  if (!session.user && sessionStorage.getItem(tokenKey)) {
    try { await session.identify() } catch { return to.name === 'login' || { name: 'login' } }
  }
  const publicPage = ['login', 'register'].includes(to.name)
  if (!session.user && !publicPage) return { name: 'login' }
  if (session.user && (publicPage || (to.meta.roles && !to.meta.roles.includes(session.user.role)))) return '/tickets'
})
