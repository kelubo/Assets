import { createStore } from 'vuex'
import { api, TOKEN_KEY, USER_KEY } from '../api'

export default createStore({
  state: {
    token: localStorage.getItem(TOKEN_KEY) || '',
    username: localStorage.getItem(USER_KEY) || ''
  },
  getters: {
    isAuthenticated: (state) => !!state.token,
    username: (state) => state.username
  },
  mutations: {
    SET_AUTH(state, { token, username }) {
      state.token = token
      state.username = username
      localStorage.setItem(TOKEN_KEY, token)
      localStorage.setItem(USER_KEY, username)
    },
    CLEAR_AUTH(state) {
      state.token = ''
      state.username = ''
      localStorage.removeItem(TOKEN_KEY)
      localStorage.removeItem(USER_KEY)
    }
  },
  actions: {
    async login({ commit }, { username, password }) {
      const data = await api.login(username, password)
      commit('SET_AUTH', { token: data.token, username: data.username || username })
      return data
    },
    // 门户 SSO：用同域 cookie 换发本系统会话，成功后直接登录
    async ssoLogin({ commit }) {
      const data = await api.ssoBridge()
      commit('SET_AUTH', { token: data.token, username: data.username })
      return data
    },
    async logout({ commit }) {
      try {
        await api.logout()
      } catch (e) {
        // 退出时忽略网络错误，本地会话照样清除
      }
      commit('CLEAR_AUTH')
    }
  }
})
