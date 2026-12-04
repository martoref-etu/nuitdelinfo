import { createRouter, createWebHistory } from 'vue-router'

// Chaque vue est un chunk séparé, chargé à la première visite seulement :
// le téléphone de l'explorateur ne télécharge ni le QG ni l'écran mémoire.
export const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', name: 'qg', component: () => import('@/views/HqView.vue'), meta: { title: 'QG' } },
    {
      path: '/explorateur/:id?',
      name: 'explorateur',
      component: () => import('@/views/ExplorerView.vue'),
      meta: { title: 'Explorateur' },
    },
    { path: '/ia', name: 'ia', component: () => import('@/views/AiView.vue'), meta: { title: 'Assistant IA' } },
    { path: '/memoire', name: 'memoire', component: () => import('@/views/MemoryView.vue'), meta: { title: 'Mémoire' } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.afterEach((to) => {
  const title = typeof to.meta.title === 'string' ? to.meta.title : ''
  document.title = title ? `${title} · Cockpit explorateur` : 'Cockpit explorateur'
})
