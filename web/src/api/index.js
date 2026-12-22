import axios from 'axios'

const TOKEN_KEY = 'assets_token'
const USER_KEY = 'assets_user'

const http = axios.create({
  baseURL: '/api/v1',
  timeout: 15000
})

http.interceptors.request.use((config) => {
  const token = localStorage.getItem(TOKEN_KEY)
  if (token) {
    config.headers.Authorization = 'Bearer ' + token
  }
  return config
})

http.interceptors.response.use(
  (resp) => resp.data,
  (err) => {
    const status = err && err.response && err.response.status
    // SSO 探测失败是预期行为（用户可能没登录门户），不触发跳转，交给路由守卫处理
    if (status === 401 && !(err && err.config && err.config.skipAuthRedirect)) {
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem(USER_KEY)
      if (window.location.pathname !== '/assets/login') {
        window.location.assign('/assets/login')
      }
    }
    return Promise.reject(err)
  }
)

function msg(err) {
  const data = err && err.response && err.response.data
  return (data && (data.error || data.message)) || (err && err.message) || '请求失败'
}

export const api = {
  health: () => http.get('/health'),
  authStatus: () => http.get('/auth/status'),
  login: (username, password) => http.post('/auth/login', { username, password }),
  logout: () => http.post('/auth/logout'),
  me: () => http.get('/auth/me'),
  // 用门户 cookie 换发 Assets 会话；401 不自动跳登录页（由路由守卫接管）
  ssoBridge: () => http.post('/sso/bridge', {}, { skipAuthRedirect: true }),

  listCompanies: () => http.get('/companies'),
  createCompany: (data) => http.post('/companies', data),
  updateCompany: (id, data) => http.put('/companies/' + id, data),
  deleteCompany: (id) => http.delete('/companies/' + id),

  listCategories: () => http.get('/categories'),
  createCategory: (data) => http.post('/categories', data),
  updateCategory: (id, data) => http.put('/categories/' + id, data),
  deleteCategory: (id) => http.delete('/categories/' + id),

  listGrades: () => http.get('/grades'),

  listLocations: () => http.get('/locations'),
  createLocation: (data) => http.post('/locations', data),
  updateLocation: (id, data) => http.put('/locations/' + id, data),
  deleteLocation: (id) => http.delete('/locations/' + id),
  lockLocation: (id) => http.post('/locations/' + id + '/lock'),

  listVendorModels: () => http.get('/vendor-models'),
  createVendorModel: (data) => http.post('/vendor-models', data),
  updateVendorModel: (id, data) => http.put('/vendor-models/' + id, data),
  deleteVendorModel: (id) => http.delete('/vendor-models/' + id),
  lockVendorModel: (id) => http.post('/vendor-models/' + id + '/lock'),

  listAssets: (status) => http.get('/assets', { params: status ? { status } : {} }),
  getAsset: (id) => http.get('/assets/' + id),
  getAssetByCode: (code) => http.get('/assets/code/' + encodeURIComponent(code)),
  createAsset: (data) => http.post('/assets', data),
  updateAsset: (id, data) => http.put('/assets/' + id, data),
  scrapAsset: (id, data) => http.post('/assets/' + id + '/scrap', data),
  listAssetChanges: (code, limit) => http.get('/asset-changes', { params: { code, limit } }),
  previewCode: (data) => http.post('/code/preview', data),

  listWarranties: () => http.get('/warranties'),
  getWarranty: (id) => http.get('/warranties/' + id),
  createWarranty: (data) => http.post('/warranties', data),
  updateWarranty: (id, data) => http.put('/warranties/' + id, data),
  deleteWarranty: (id) => http.delete('/warranties/' + id)
}

export { http, msg, TOKEN_KEY, USER_KEY }
