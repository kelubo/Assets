import { createRouter, createWebHistory } from 'vue-router'
import store from '../store'
import Login from '../views/Login.vue'
import Layout from '../views/Layout.vue'
import Dashboard from '../views/Dashboard.vue'
import Companies from '../views/Companies.vue'
import Categories from '../views/Categories.vue'
import Grades from '../views/Grades.vue'
import Locations from '../views/Locations.vue'
import VendorModels from '../views/VendorModels.vue'
import Assets from '../views/Assets.vue'
import Warranty from '../views/Warranty.vue'

const router = createRouter({
  history: createWebHistory('/assets/'),
  routes: [
    { path: '/login', name: 'login', component: Login, meta: { public: true } },
    {
      path: '/',
      component: Layout,
      redirect: '/dashboard',
      children: [
        { path: 'dashboard', name: 'dashboard', component: Dashboard, meta: { title: '概览' } },
        { path: 'companies', name: 'companies', component: Companies, meta: { title: '公司码值' } },
        { path: 'categories', name: 'categories', component: Categories, meta: { title: '资产分类' } },
        { path: 'grades', name: 'grades', component: Grades, meta: { title: '密级档位' } },
        { path: 'locations', name: 'locations', component: Locations, meta: { title: '放置地点' } },
        { path: 'vendor-models', name: 'vendor-models', component: VendorModels, meta: { title: '厂商型号' } },
        { path: 'assets', name: 'assets', component: Assets, meta: { title: '资产台账' } },
        { path: 'warranty', name: 'warranty', component: Warranty, meta: { title: '硬件维保' } }
      ]
    }
  ]
})

router.beforeEach(async (to, from, next) => {
  if (to.meta.public || store.getters.isAuthenticated) {
    next()
    return
  }
  // 本地无 token：先试门户 SSO 桥接（有登录 cookie 就能免登录直达）
  try {
    await store.dispatch('ssoLogin')
    next()
  } catch (e) {
    next({ path: '/login', query: { redirect: to.fullPath } })
  }
})

export default router
