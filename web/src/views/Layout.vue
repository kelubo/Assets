<template>
  <el-container class="layout">
    <el-aside width="190px" class="aside">
      <div class="logo">Assets</div>
      <el-menu
        :default-active="$route.path"
        router
        background-color="#304156"
        text-color="#bfcbd9"
        active-text-color="#409eff"
      >
        <el-menu-item index="/dashboard">概览</el-menu-item>
        <el-menu-item index="/assets">资产台账</el-menu-item>
        <el-menu-item index="/warranty">硬件维保</el-menu-item>
        <el-menu-item index="/companies">公司码值</el-menu-item>
        <el-menu-item index="/categories">资产分类</el-menu-item>
        <el-menu-item index="/grades">密级档位</el-menu-item>
        <el-menu-item index="/locations">放置地点</el-menu-item>
        <el-menu-item index="/vendor-models">厂商型号</el-menu-item>
      </el-menu>
    </el-aside>
    <el-container>
      <el-header class="header">
        <span class="title">固定资产管理系统</span>
        <span class="user">
          {{ username || 'admin' }}
          <el-button type="text" @click="onLogout">退出</el-button>
        </span>
      </el-header>
      <el-main class="main">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<script>
import { mapGetters } from 'vuex'

export default {
  name: 'Layout',
  computed: {
    ...mapGetters(['username'])
  },
  methods: {
    async onLogout() {
      await this.$store.dispatch('logout')
      this.$router.push('/login')
    }
  }
}
</script>

<style scoped>
.layout,
.main {
  height: 100%;
}

.aside {
  background: #304156;
}

.logo {
  height: 60px;
  line-height: 60px;
  text-align: center;
  color: #fff;
  font-size: 20px;
  font-weight: 600;
  letter-spacing: 1px;
}

.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: #fff;
  border-bottom: 1px solid #e6e8eb;
}

.title {
  font-weight: 600;
}

.user {
  color: #606266;
}
</style>
