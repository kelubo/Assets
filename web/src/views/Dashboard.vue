<template>
  <div class="page">
    <h2>概览</h2>
    <div class="dashboard-grid">
      <el-card class="stat-card" @click="$router.push('/assets')">
        <div class="hint">资产台账</div>
        <div class="stat-value">{{ counts.assets }}</div>
      </el-card>
      <el-card class="stat-card" @click="$router.push('/companies')">
        <div class="hint">公司码值</div>
        <div class="stat-value">{{ counts.companies }}</div>
      </el-card>
      <el-card class="stat-card" @click="$router.push('/categories')">
        <div class="hint">资产分类</div>
        <div class="stat-value">{{ counts.categories }}</div>
      </el-card>
      <el-card class="stat-card" @click="$router.push('/grades')">
        <div class="hint">密级档位</div>
        <div class="stat-value">{{ counts.grades }}</div>
      </el-card>
    </div>

    <el-card class="table-wrap" style="margin-top: 16px">
      <p>
        服务状态：
        <el-tag :type="health === 'ok' ? 'success' : 'danger'">{{ health }}</el-tag>
      </p>
      <p class="hint">
        编号规则：公司码 + 分类码 + 序号 + 密级档位码。序号按「公司 + 分类」共用流水，
        不按密级分池；报废只改状态，不回收序号。
      </p>
    </el-card>
  </div>
</template>

<script>
import { api, msg } from '../api'

export default {
  name: 'Dashboard',
  data() {
    return {
      health: '检查中',
      counts: { assets: 0, companies: 0, categories: 0, grades: 0 }
    }
  },
  async mounted() {
    try {
      const [health, comps, cats, grades, assets] = await Promise.all([
        api.health(),
        api.listCompanies(),
        api.listCategories(),
        api.listGrades(),
        api.listAssets()
      ])
      this.health = health.status || 'ok'
      this.counts = {
        companies: comps.length,
        categories: cats.length,
        grades: grades.length,
        assets: assets.length
      }
    } catch (e) {
      this.$message.error(msg(e))
      this.health = '异常'
    }
  }
}
</script>

<style scoped>
.stat-value {
  font-size: 28px;
  font-weight: 600;
  margin-top: 8px;
}
</style>
