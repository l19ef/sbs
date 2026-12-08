import { createApp } from 'vue'
import { createRouter, createWebHashHistory, RouterView } from 'vue-router'
import App from './App.vue'
import './style.css'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', name: 'home', component: App },
    { path: '/clients', name: 'clients', component: App },
    { path: '/subscriptions', name: 'sources', component: App },
    { path: '/templates', name: 'files', component: App },
    { path: '/settings', name: 'settings', component: App },
    { path: '/:pathMatch(.*)*', redirect: { name: 'home' } },
  ],
})
createApp(RouterView).use(router).mount('#app')
