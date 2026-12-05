import { createRouter, createWebHashHistory } from 'vue-router'
import MainLayout from '../layouts/MainLayout.vue'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    {
      path: '/',
      component: MainLayout,
      redirect: '/dashboard',
      children: [
        { path: 'dashboard', name: 'dashboard', component: () => import('../views/DashboardView.vue') },
        { path: 'traces', name: 'traces', component: () => import('../views/TracesView.vue') },
        { path: 'traces/:id', name: 'trace-detail', component: () => import('../views/TraceDetailView.vue') },
        { path: 'sessions/:sessionId', name: 'session-detail', component: () => import('../views/SessionDetailView.vue') },
        { path: 'eval-logs', name: 'eval-logs', component: () => import('../views/EvalLogsView.vue') },
        { path: 'diagnoses', name: 'diagnoses', component: () => import('../views/DiagnosesView.vue') },
        { path: 'datasets', name: 'datasets', component: () => import('../views/DatasetsView.vue') },
        { path: 'evaluators', name: 'evaluators', component: () => import('../views/EvaluatorsView.vue') },
        { path: 'experiments', name: 'experiments', component: () => import('../views/ExperimentsView.vue') },
        { path: 'experiments/compare', name: 'experiment-compare', component: () => import('../views/ExperimentCompareView.vue') },
        { path: 'annotations', name: 'annotations', component: () => import('../views/AnnotationsView.vue') },
        { path: 'online-evals', name: 'online-evals', component: () => import('../views/OnlineEvalsView.vue') },
        { path: 'registry', name: 'registry', component: () => import('../views/RegistryView.vue') },
        { path: 'targets', name: 'targets', component: () => import('../views/TargetsView.vue') },
      ],
    },
  ],
})

// Auto-recover from stale lazy-loaded chunk hashes after a hot deployment
router.onError((err, to) => {
  const msg = String(err?.message || err || '')
  const isChunkError =
    msg.includes('Failed to fetch dynamically imported module') ||
    msg.includes('Importing a module script failed') ||
    msg.includes('Unable to preload CSS') ||
    msg.includes('error loading dynamically imported module')
  if (isChunkError) {
    const reloadKey = 'doraeval_chunk_reload:' + to.fullPath
    if (!sessionStorage.getItem(reloadKey)) {
      sessionStorage.setItem(reloadKey, '1')
      window.location.hash = '#' + to.fullPath
      window.location.reload()
    }
  }
})

router.afterEach((to) => {
  sessionStorage.removeItem('doraeval_chunk_reload:' + to.fullPath)
})

export default router
