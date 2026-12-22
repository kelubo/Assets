<template>
  <div class="page">
    <div class="toolbar">
      <h2>硬件维保台账</h2>
      <el-input
        v-model="keyword"
        placeholder="搜索名称/编号/SN"
        clearable
        style="width: 220px"
        @input="filterRows"
      />
      <el-button type="primary" @click="openForm(null)">新增维保</el-button>
      <el-button @click="loadData">刷新</el-button>
    </div>

    <div class="table-wrap">
      <el-table :data="filtered" v-loading="loading" border>
        <el-table-column prop="name" label="设备名称" min-width="160" />
        <el-table-column prop="device_type" label="类型" width="100">
          <template #default="{ row }">{{ row.device_type || '-' }}</template>
        </el-table-column>
        <el-table-column prop="asset_code" label="资产编号" width="140">
          <template #default="{ row }">{{ row.asset_code || '-' }}</template>
        </el-table-column>
        <el-table-column prop="serial_no" label="序列号" width="150">
          <template #default="{ row }">{{ row.serial_no || '-' }}</template>
        </el-table-column>
        <el-table-column prop="vendor" label="原厂" width="110">
          <template #default="{ row }">{{ row.vendor || '-' }}</template>
        </el-table-column>
        <el-table-column prop="warranty_end" label="维保到期" width="120" sortable />
        <el-table-column label="剩余天数" width="100" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.days_left != null" :type="daysTag(row.days_left)" size="small">
              {{ row.days_left > 0 ? row.days_left + ' 天' : (row.days_left === 0 ? '今天' : '已过期') }}
            </el-tag>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column prop="owner_email" label="负责人" width="150">
          <template #default="{ row }">{{ row.owner_email || '-' }}</template>
        </el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="openForm(row)">编辑</el-button>
            <el-button size="small" type="danger" @click="doDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="dialog.visible" :title="dialog.isEdit ? '编辑维保' : '新增维保'" width="680px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="设备名称" prop="name">
              <el-input v-model="form.name" placeholder="必填" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="设备类型">
              <el-select v-model="form.device_type" placeholder="选择" clearable style="width: 100%">
                <el-option label="服务器" value="服务器" />
                <el-option label="网络" value="网络" />
                <el-option label="存储" value="存储" />
                <el-option label="UPS" value="UPS" />
                <el-option label="其他" value="其他" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="资产编号">
              <el-input v-model="form.asset_code" placeholder="关联 asset.asset_code（可选）" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="序列号/SN">
              <el-input v-model="form.serial_no" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="原厂/供应商">
              <el-input v-model="form.vendor" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="购买日期">
              <el-date-picker
                v-model="form.buy_date"
                type="date"
                value-format="YYYY-MM-DD"
                placeholder="选择日期"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="维保起始">
              <el-date-picker
                v-model="form.warranty_start"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="维保到期" prop="warranty_end">
              <el-date-picker
                v-model="form.warranty_end"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="提前告警">
              <el-input-number v-model="form.remind_days" :min="1" :max="365" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="负责人邮箱">
          <el-input v-model="form.owner_email" placeholder="多人逗号分隔，如 a@x.com,b@x.com" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog.visible = false">取消</el-button>
        <el-button type="primary" :loading="dialog.saving" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { api, msg } from '../api'

const emptyForm = () => ({
  name: '',
  device_type: '',
  asset_code: '',
  serial_no: '',
  vendor: '',
  buy_date: '',
  warranty_start: '',
  warranty_end: '',
  remind_days: 30,
  owner_email: '',
  remark: ''
})

export default {
  name: 'Warranty',
  data() {
    return {
      rows: [],
      loading: false,
      keyword: '',
      dialog: { visible: false, saving: false, isEdit: false, id: null },
      form: emptyForm(),
      rules: {
        name: [{ required: true, message: '请输入设备名称', trigger: 'blur' }],
        warranty_end: [{ required: true, message: '请选择维保到期日期', trigger: 'change' }]
      }
    }
  },
  computed: {
    filtered() {
      if (!this.keyword) return this.rows
      const kw = this.keyword.toLowerCase()
      return this.rows.filter(r =>
        (r.name || '').toLowerCase().includes(kw) ||
        (r.asset_code || '').toLowerCase().includes(kw) ||
        (r.serial_no || '').toLowerCase().includes(kw)
      )
    }
  },
  mounted() {
    this.loadData()
  },
  methods: {
    async loadData() {
      this.loading = true
      try {
        this.rows = await api.listWarranties()
      } catch (e) {
        this.$message.error(msg(e))
        this.rows = []
      } finally {
        this.loading = false
      }
    },
    filterRows() { /* 用 computed 过滤，此方法仅占位 */ },
    openForm(row) {
      if (row) {
        this.dialog = { visible: true, saving: false, isEdit: true, id: row.id }
        this.form = {
          name: row.name || '',
          device_type: row.device_type || '',
          asset_code: row.asset_code || '',
          serial_no: row.serial_no || '',
          vendor: row.vendor || '',
          buy_date: row.buy_date || '',
          warranty_start: row.warranty_start || '',
          warranty_end: row.warranty_end || '',
          remind_days: row.remind_days || 30,
          owner_email: row.owner_email || '',
          remark: row.remark || ''
        }
      } else {
        this.dialog = { visible: true, saving: false, isEdit: false, id: null }
        this.form = emptyForm()
      }
      this.$nextTick(() => {
        this.$refs.formRef && this.$refs.formRef.clearValidate()
      })
    },
    submitForm() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.dialog.saving = true
        try {
          if (this.dialog.isEdit) {
            await api.updateWarranty(this.dialog.id, this.form)
            this.$message.success('更新成功')
          } else {
            await api.createWarranty(this.form)
            this.$message.success('新增成功')
          }
          this.dialog.visible = false
          await this.loadData()
        } catch (e) {
          this.$message.error(msg(e))
        } finally {
          this.dialog.saving = false
        }
      })
    },
    async doDelete(row) {
      try {
        await this.$confirm('确定删除「' + row.name + '」的维保记录？', '提示', { type: 'warning' })
      } catch { return }
      try {
        await api.deleteWarranty(row.id)
        this.$message.success('已删除')
        await this.loadData()
      } catch (e) {
        this.$message.error(msg(e))
      }
    },
    daysTag(days) {
      if (days < 0) return 'danger'
      if (days <= 7) return 'danger'
      if (days <= 30) return 'warning'
      return 'success'
    }
  }
}
</script>
