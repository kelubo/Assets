<template>
  <div class="page">
    <div class="toolbar">
      <h2>资产分类</h2>
      <el-button type="primary" @click="openCreate">新增</el-button>
      <el-button @click="load">刷新</el-button>
    </div>
    <div class="table-wrap">
      <el-table :data="rows" v-loading="loading" border>
        <el-table-column prop="id" label="ID" width="80" />
        <el-table-column prop="category_code" label="分类码" width="130" />
        <el-table-column prop="category_name" label="分类名称" />
        <el-table-column label="锁定" width="100">
          <template #default="{ row }">
            <el-tag :type="row.code_locked ? 'warning' : 'info'">
              {{ row.code_locked ? '已锁定' : '可编辑' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="170">
          <template #default="{ row }">
            <el-button size="small" :disabled="row.code_locked" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" type="danger" :disabled="row.code_locked" @click="remove(row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="dialog.visible" :title="dialog.title" width="460px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="90px">
        <el-form-item label="分类码" prop="category_code">
          <el-input
            v-model="form.category_code"
            :disabled="dialog.editing"
            placeholder="如 01"
          />
        </el-form-item>
        <el-form-item label="分类名称" prop="category_name">
          <el-input v-model="form.category_name" />
        </el-form-item>
        <p class="hint">码值建档后锁定不可改；此处编辑仅改名称，不改码值。</p>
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
  name: 'Categories',
  data() {
    return {
      rows: [],
      loading: false,
      saving: false,
      dialog: { visible: false, editing: false, title: '', id: null },
      form: { category_code: '', category_name: '' },
      rules: {
        category_code: [{ required: true, message: '请输入分类码', trigger: 'blur' }],
        category_name: [{ required: true, message: '请输入分类名称', trigger: 'blur' }]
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
        this.rows = await api.listCategories()
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    },
    openCreate() {
      this.dialog = { visible: true, editing: false, title: '新增资产分类', id: null }
      this.form = { category_code: '', category_name: '' }
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    openEdit(row) {
      this.dialog = { visible: true, editing: true, title: '编辑资产分类', id: row.id }
      this.form = { category_code: row.category_code, category_name: row.category_name }
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    save() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.saving = true
        try {
          const payload = {
            category_code: this.form.category_code,
            category_name: this.form.category_name,
            parent_id: null
          }
          if (this.dialog.editing) {
            await api.updateCategory(this.dialog.id, payload)
          } else {
            await api.createCategory(payload)
          }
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
    async remove(row) {
      try {
        await this.$confirm('确认删除资产分类 ' + row.category_code + '？', '提示', { type: 'warning' })
        await api.deleteCategory(row.id)
        this.$message.success('已删除')
        await this.load()
      } catch (e) {
        if (e !== 'cancel' && e !== 'close') this.$message.error(msg(e))
      }
    }
  }
}
</script>
