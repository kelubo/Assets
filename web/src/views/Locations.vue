<template>
  <div class="page">
    <div class="toolbar">
      <h2>放置地点</h2>
      <el-button type="primary" @click="openCreate">新增</el-button>
      <el-button @click="load">刷新</el-button>
    </div>
    <p class="hint">受控码值：资产登记时从此处下拉选择。已锁定的地点不可改名/删除（改名会让历史资产失配）。</p>
    <div class="table-wrap">
      <el-table :data="rows" v-loading="loading" border>
        <el-table-column prop="id" label="ID" width="80" />
        <el-table-column prop="location_code" label="地点码" width="130" />
        <el-table-column prop="location_name" label="地点名称" />
        <el-table-column prop="sort_order" label="排序" width="80" />
        <el-table-column label="锁定" width="100">
          <template #default="{ row }">
            <el-tag :type="row.code_locked ? 'warning' : 'info'">
              {{ row.code_locked ? '已锁定' : '可编辑' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="230">
          <template #default="{ row }">
            <el-button size="small" :disabled="row.code_locked" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" :disabled="row.code_locked" @click="lock(row)">锁定</el-button>
            <el-button size="small" type="danger" :disabled="row.code_locked" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="dialog.visible" :title="dialog.title" width="440px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-form-item label="地点码" prop="location_code">
          <el-input v-model="form.location_code" :disabled="dialog.editing" placeholder="如 R907 / JIFANG" />
        </el-form-item>
        <el-form-item label="地点名称" prop="location_name">
          <el-input v-model="form.location_name" placeholder="如 房间907 / 机房" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort_order" :min="0" :max="9999" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog.visible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { api, msg } from '../api'

export default {
  name: 'Locations',
  data() {
    return {
      rows: [],
      loading: false,
      saving: false,
      dialog: { visible: false, editing: false, title: '', id: null },
      form: { location_code: '', location_name: '', sort_order: 0 },
      rules: {
        location_code: [{ required: true, message: '请输入地点码', trigger: 'blur' }],
        location_name: [{ required: true, message: '请输入地点名称', trigger: 'blur' }]
      }
    }
  },
  async mounted() {
    await this.load()
  },
  methods: {
    async load() {
      this.loading = true
      try {
        this.rows = await api.listLocations()
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    },
    openCreate() {
      this.dialog = { visible: true, editing: false, title: '新增放置地点', id: null }
      this.form = { location_code: '', location_name: '', sort_order: 0 }
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    openEdit(row) {
      this.dialog = { visible: true, editing: true, title: '编辑放置地点', id: row.id }
      this.form = {
        location_code: row.location_code,
        location_name: row.location_name,
        sort_order: row.sort_order
      }
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    save() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.saving = true
        try {
          const payload = {
            location_code: this.form.location_code,
            location_name: this.form.location_name,
            sort_order: this.form.sort_order
          }
          if (this.dialog.editing) await api.updateLocation(this.dialog.id, payload)
          else await api.createLocation(payload)
          this.$message.success('已保存')
          this.dialog.visible = false
          await this.load()
        } catch (e) {
          this.$message.error(msg(e))
        } finally {
          this.saving = false
        }
      })
    },
    async lock(row) {
      try {
        await this.$confirm('锁定后不可改名/删除，确认锁定「' + row.location_name + '」？', '提示', { type: 'warning' })
      } catch (e) {
        return
      }
      try {
        await api.lockLocation(row.id)
        this.$message.success('已锁定')
        await this.load()
      } catch (e) {
        this.$message.error(msg(e))
      }
    },
    async remove(row) {
      try {
        await this.$confirm('确认删除地点「' + row.location_name + '」？', '提示', { type: 'warning' })
        await api.deleteLocation(row.id)
        this.$message.success('已删除')
        await this.load()
      } catch (e) {
        if (e !== 'cancel' && e !== 'close') this.$message.error(msg(e))
      }
    }
  }
}
</script>
