import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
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
    },
  },
  {
    path: '/pending-umur',
    name: 'pending-umur',
    component: () => import('@/views/PendingUmurView.vue'),
    meta: {
      title: 'Pending & Umur Klaim',
      subtitle: 'Pareto Klaim Pending & Dispute (D03) serta Aging Klaim Belum Kirim (D04)',
    },
  },
  {
    path: '/koding-idrg',
    name: 'koding-idrg',
    component: () => import('@/views/KodingIdrgView.vue'),
    meta: {
      title: 'Koding & iDRG',
      subtitle: 'Akurasi Koding (D05), Simulasi Tarif iDRG (D06) & Severity Drop (D07)',
    },
  },
  {
    path: '/query-dpjp',
    name: 'query-dpjp',
    component: () => import('@/views/QueryDpjpView.vue'),
    meta: {
      title: 'Query DPJP & Dokumentasi',
      subtitle: 'Respons Query DPJP ≤ 48 Jam (D08) & Kepatuhan Resume Medis ≤ 24 Jam (D12)',
    },
  },
  {
    path: '/biaya-rekonsiliasi',
    name: 'biaya-rekonsiliasi',
    component: () => import('@/views/BiayaRekonsiliasiView.vue'),
    meta: {
      title: 'Biaya & Rekonsiliasi',
      subtitle: 'Cost Gap per SMF (D09), Rekonsiliasi Piutang (D10) & ALOS/Readmisi (D11)',
    },
  },
  {
    path: '/audit-sdm',
    name: 'audit-sdm',
    component: () => import('@/views/AuditSdmView.vue'),
    meta: {
      title: 'Audit & SDM Koder',
      subtitle: 'Temuan Audit & Sinyal Risiko (D13) serta Produktivitas Koder (D14)',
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

router.afterEach((to) => {
  const pageTitle = to.meta.title as string | undefined
  document.title = pageTitle
    ? `${pageTitle} — Casemix Data Hub RSAS`
    : 'Casemix Data Hub — RSUD Prof. dr. H. Aloei Saboe'
})

export default router
