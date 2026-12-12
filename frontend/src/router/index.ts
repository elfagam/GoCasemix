import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: {
      title: 'Masuk',
      layout: 'blank',
      requiresAuth: false,
    },
  },
  {
    path: '/',
    redirect: '/ringkasan',
  },
  {
    path: '/ringkasan',
    name: 'ringkasan',
    component: () => import('@/views/RingkasanEksekutifView.vue'),
    meta: {
      title: 'Ringkasan Eksekutif',
      subtitle: 'KPI Kinerja Klaim JKN (D01), Tren Bulanan (D02) & Watchlist Dini',
      requiresAuth: true,
    },
  },
  {
    path: '/pending-umur',
    name: 'pending-umur',
    component: () => import('@/views/PendingUmurView.vue'),
    meta: {
      title: 'Pending & Umur Klaim',
      subtitle: 'Pareto Klaim Pending & Dispute (D03) serta Aging Klaim Belum Kirim (D04)',
      requiresAuth: true,
    },
  },
  {
    path: '/koding-idrg',
    name: 'koding-idrg',
    component: () => import('@/views/KodingIdrgView.vue'),
    meta: {
      title: 'Koding & iDRG',
      subtitle: 'Akurasi Koding (D05), Simulasi Tarif iDRG (D06) & Severity Drop (D07)',
      requiresAuth: true,
    },
  },
  {
    path: '/query-dpjp',
    name: 'query-dpjp',
    component: () => import('@/views/QueryDpjpView.vue'),
    meta: {
      title: 'Query DPJP & Dokumentasi',
      subtitle: 'Respons Query DPJP ≤ 48 Jam (D08) & Kepatuhan Resume Medis ≤ 24 Jam (D12)',
      requiresAuth: true,
    },
  },
  {
    path: '/biaya-rekonsiliasi',
    name: 'biaya-rekonsiliasi',
    component: () => import('@/views/BiayaRekonsiliasiView.vue'),
    meta: {
      title: 'Biaya & Rekonsiliasi',
      subtitle: 'Cost Gap per SMF (D09), Rekonsiliasi Piutang (D10) & ALOS/Readmisi (D11)',
      requiresAuth: true,
    },
  },
  {
    path: '/audit-sdm',
    name: 'audit-sdm',
    component: () => import('@/views/AuditSdmView.vue'),
    meta: {
      title: 'Audit & SDM Koder',
      subtitle: 'Temuan Audit & Sinyal Risiko (D13) serta Produktivitas Koder (D14)',
      requiresAuth: true,
    },
  },
  {
    path: '/manajemen-user',
    name: 'users',
    component: () => import('@/views/ManajemenUserView.vue'),
    meta: {
      title: 'Manajemen User',
      subtitle: 'Pengelolaan Akun Sistem FRM-024, Role RBAC & Reset Sandi Pengguna',
      requiresAuth: true,
    },
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/ringkasan',
  },
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
})

router.beforeEach(async (to) => {
  const authStore = useAuthStore()

  if (!authStore.initialized) {
    await authStore.fetchSession()
  }

  const requiresAuth = to.meta.requiresAuth !== false

  if (requiresAuth && !authStore.isAuthenticated) {
    return {
      name: 'login',
      query: to.fullPath && to.fullPath !== '/ringkasan' ? { redirect: to.fullPath } : undefined,
    }
  }

  if (to.name === 'login' && authStore.isAuthenticated) {
    return { name: 'ringkasan' }
  }

  if (requiresAuth && typeof to.name === 'string' && !authStore.canAccessRoute(to.name)) {
    return { name: 'ringkasan' }
  }

  return true
})

router.afterEach((to) => {
  const pageTitle = to.meta.title as string | undefined
  document.title = pageTitle
    ? `${pageTitle} — Casemix Data Hub RSAS`
    : 'Casemix Data Hub — RSUD Prof. dr. H. Aloei Saboe'
})

export default router
