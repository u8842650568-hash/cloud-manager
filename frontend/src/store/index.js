import Vue from 'vue'
import Vuex from 'vuex'

Vue.use(Vuex)

export default new Vuex.Store({
  state: {
    user: null,
    token: localStorage.getItem('token') || null,
    permissions: []
  },
  mutations: {
    SET_USER(state, user) {
      state.user = user
    },
    SET_TOKEN(state, token) {
      state.token = token
      if (token) {
        localStorage.setItem('token', token)
      } else {
        localStorage.removeItem('token')
      }
    },
    SET_PERMISSIONS(state, permissions) {
      state.permissions = permissions
    },
    CLEAR_AUTH(state) {
      state.user = null
      state.token = null
      state.permissions = []
      localStorage.removeItem('token')
    }
  },
  actions: {
    setAuth({ commit }, { user, token, permissions }) {
      commit('SET_USER', user)
      commit('SET_TOKEN', token)
      commit('SET_PERMISSIONS', permissions)
    },
    logout({ commit }) {
      commit('CLEAR_AUTH')
    }
  },
  getters: {
    isAuthenticated: state => !!state.token,
    user: state => state.user,
    hasPermission: state => permission => {
      if (!state.permissions.length) return true // Allow all if no permissions set
      return state.permissions.some(p => matchPermission(p, permission))
    }
  }
})

// Check if permission pattern matches
function matchPermission(pattern, target) {
  const patternParts = pattern.split(':')
  const targetParts = target.split(':')

  if (patternParts.length !== 3 || targetParts.length !== 3) return false

  for (let i = 0; i < 3; i++) {
    if (patternParts[i] !== '*' && patternParts[i] !== targetParts[i]) {
      return false
    }
  }
  return true
}
