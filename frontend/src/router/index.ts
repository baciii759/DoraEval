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

export default router
