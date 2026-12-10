<template>
  <div class="login-page">
    <el-card class="login-card">
      <h2 align="center">Assets 固定资产管理</h2>
      <p class="hint" align="center">独立资产域 · 编号 / 码值 / 台账</p>
      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-width="68px"
        style="margin-top: 24px"
        @keyup.enter="submit"
      >
        <el-form-item label="账号" prop="username">
          <el-input v-model="form.username" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            autocomplete="current-password"
            show-password
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" style="width: 100%" :loading="loading" @click="submit">
            登录
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script>
import { msg } from '../api'

export default {
  name: 'Login',
  data() {
    return {
      loading: false,
      form: { username: 'admin', password: '' },
      rules: {
        username: [{ required: true, message: '请输入账号', trigger: 'blur' }],
        password: [{ required: true, message: '请输入密码', trigger: 'blur' }]
      }
    }
  },
  methods: {
    submit() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.loading = true
        try {
          await this.$store.dispatch('login', this.form)
          const redirect = this.$route.query.redirect || '/dashboard'
          this.$router.replace(redirect)
        } catch (e) {
          this.$message.error(msg(e))
        } finally {
          this.loading = false
        }
      })
    }
  }
}
</script>
