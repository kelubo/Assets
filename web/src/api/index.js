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
    if (status === 401) {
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

  listCompanies: () => http.get('/companies'),
  createCompany: (data) => http.post('/companies', data),
  updateCompany: (id, data) => http.put('/companies/' + id, data),
  deleteCompany: (id) => http.delete('/companies/' + id),

  listCategories: () => http.get('/categories'),
  createCategory: (data) => http.post('/categories', data),
  updateCategory: (id, data) => http.put('/categories/' + id, data),
  deleteCategory: (id) => http.delete('/categories/' + id),

  listGrades: () => http.get('/grades'),

  listAssets: (status) => http.get('/assets', { params: status ? { status } : {} }),
  createAsset: (data) => http.post('/assets', data),
  scrapAsset: (id, data) => http.post('/assets/' + id + '/scrap', data),
  previewCode: (data) => http.post('/code/preview', data),

  listWarranties: () => http.get('/warranties'),
  getWarranty: (id) => http.get('/warranties/' + id),
  createWarranty: (data) => http.post('/warranties', data),
  updateWarranty: (id, data) => http.put('/warranties/' + id, data),
  deleteWarranty: (id) => http.delete('/warranties/' + id)
}

export { http, msg, TOKEN_KEY, USER_KEY }
