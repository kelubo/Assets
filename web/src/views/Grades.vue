<template>
  <div class="page">
    <div class="toolbar">
      <h2>密级档位</h2>
      <el-button @click="load">刷新</el-button>
    </div>
    <div class="table-wrap">
      <el-table :data="rows" v-loading="loading" border>
        <el-table-column prop="grade_code" label="码" width="100" />
        <el-table-column prop="grade_name" label="名称" width="140" />
        <el-table-column label="须填法定密级" width="130">
          <template #default="{ row }">
            <el-tag :type="row.need_secret_level ? 'danger' : 'info'">
              {{ row.need_secret_level ? '是' : '否' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="锁定" width="100">
          <template #default="{ row }">
            <el-tag :type="row.code_locked ? 'warning' : 'info'">
              {{ row.code_locked ? '已锁定' : '未锁定' }}
            </el-tag>
          </template>
        </el-table-column>
      </el-table>
      <p class="hint">
        四档是使用环境 / 网络域分类，不是法定密级；03 档另填 secret_level（绝密 / 机密 / 秘密），不进编号。
      </p>
    </div>
  </div>
</template>

<script>
import { api, msg } from '../api'

export default {
  name: 'Grades',
  data() {
    return { rows: [], loading: false }
  },
  async mounted() {
    await this.load()
  },
  methods: {
    async load() {
      this.loading = true
      try {
        this.rows = await api.listGrades()
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    }
  }
}
</script>
