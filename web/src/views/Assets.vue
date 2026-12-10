<template>
  <div class="page">
    <div class="toolbar">
      <h2>资产台账</h2>
      <el-select
        v-model="filters.status"
        clearable
        placeholder="全部状态"
        style="width: 140px"
        @change="loadAssets"
      >
        <el-option label="在用" value="在用" />
        <el-option label="闲置" value="闲置" />
        <el-option label="报废" value="报废" />
      </el-select>
      <el-button type="primary" @click="openCreate">登记资产</el-button>
      <el-button @click="loadAssets">刷新</el-button>
    </div>

    <div class="table-wrap">
      <el-table :data="rows" v-loading="loading" border>
        <el-table-column prop="asset_code" label="资产编号" width="150" />
        <el-table-column prop="asset_name" label="资产名称" min-width="160" />
        <el-table-column prop="model" label="型号" width="120">
          <template #default="{ row }">{{ row.model || '-' }}</template>
        </el-table-column>
        <el-table-column prop="grade_code" label="档位" width="80">
          <template #default="{ row }">{{ row.grade_code }}</template>
        </el-table-column>
        <el-table-column label="法定密级" width="100">
          <template #default="{ row }">{{ row.secret_level || '-' }}</template>
        </el-table-column>
        <el-table-column label="责任人" width="110">
          <template #default="{ row }">{{ row.responsible_person || '-' }}</template>
        </el-table-column>
        <el-table-column label="位置" width="130">
          <template #default="{ row }">{{ row.location || '-' }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="row.usage_status === '报废' ? 'danger' : 'success'">
              {{ row.usage_status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90">
          <template #default="{ row }">
            <el-button
              size="small"
              type="danger"
              :disabled="row.usage_status === '报废'"
              @click="openScrap(row)"
            >
              报废
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="dialog.visible" title="登记资产" width="720px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="公司码" prop="company_code">
              <el-select v-model="form.company_code" placeholder="选择公司码" style="width: 100%">
                <el-option
                  v-for="c in companies"
                  :key="c.id"
                  :label="c.company_code + ' ' + c.company_name"
                  :value="c.company_code"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="分类码" prop="category_code">
              <el-select v-model="form.category_code" placeholder="选择分类码" style="width: 100%">
                <el-option
                  v-for="c in categories"
                  :key="c.id"
                  :label="c.category_code + ' ' + c.category_name"
                  :value="c.category_code"
                />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="密级档位" prop="grade_code">
              <el-select v-model="form.grade_code" style="width: 100%">
                <el-option
                  v-for="g in grades"
                  :key="g.id"
                  :label="g.grade_code + ' ' + g.grade_name"
                  :value="g.grade_code"
                />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12" v-if="needSecret">
            <el-form-item label="法定密级" prop="secret_level">
              <el-select v-model="form.secret_level" placeholder="03 档必填" style="width: 100%">
                <el-option label="绝密" value="绝密" />
                <el-option label="机密" value="机密" />
                <el-option label="秘密" value="秘密" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-alert
          v-if="previewCode"
          :title="'编号格式预演：' + previewCode + '（实际序号以登记时取号为准）'"
          type="info"
          :closable="false"
          style="margin-bottom: 16px"
        />
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="资产名称" prop="asset_name">
              <el-input v-model="form.asset_name" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="型号">
              <el-input v-model="form.model" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="厂商">
              <el-input v-model="form.vendor" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="责任人">
              <el-input v-model="form.responsible_person" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="部门">
              <el-input v-model="form.department" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="序列号">
              <el-input v-model="form.serial_number" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="位置">
          <el-input v-model="form.location" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog.visible = false">取消</el-button>
        <el-button type="primary" :loading="dialog.saving" @click="save">登记</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="scrap.visible" title="资产报废" width="460px">
      <p class="hint">报废只改状态，不删除记录，不回收编号。</p>
      <el-form :model="scrap" label-width="90px">
        <el-form-item label="资产编号">
          <el-input v-model="scrap.asset_code" disabled />
        </el-form-item>
        <el-form-item label="报废原因">
          <el-input v-model="scrap.reason" placeholder="必填" />
        </el-form-item>
        <el-form-item label="报废日期">
          <el-date-picker
            v-model="scrap.date"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="选择日期"
            style="width: 100%"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="scrap.visible = false">取消</el-button>
        <el-button type="danger" :loading="scrap.saving" @click="submitScrap">确认报废</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script>
import { api, msg } from '../api'

const emptyForm = () => ({
  company_code: '',
  category_code: '',
  grade_code: '00',
  secret_level: '',
  asset_name: '',
  model: '',
  vendor: '',
  responsible_person: '',
  department: '',
  serial_number: '',
  location: '',
  remark: ''
})

export default {
  name: 'Assets',
  data() {
    const validateSecret = (rule, value, callback) => {
      if (this.form.grade_code === '03' && !['绝密', '机密', '秘密'].includes(value)) {
        callback(new Error('涉密专用(03)资产须填法定密级'))
      } else {
        callback()
      }
    }
    return {
      rows: [],
      companies: [],
      categories: [],
      grades: [],
      loading: false,
      filters: { status: '' },
      dialog: { visible: false, saving: false },
      form: emptyForm(),
      previewCode: '',
      scrap: { visible: false, saving: false, id: null, asset_code: '', reason: '', date: '' },
      rules: {
        company_code: [{ required: true, message: '请选择公司码', trigger: 'change' }],
        category_code: [{ required: true, message: '请选择分类码', trigger: 'change' }],
        grade_code: [{ required: true, message: '请选择密级档位', trigger: 'change' }],
        asset_name: [{ required: true, message: '请输入资产名称', trigger: 'blur' }],
        secret_level: [{ validator: validateSecret, trigger: 'change' }]
      }
    }
  },
  computed: {
    needSecret() {
      return this.form.grade_code === '03'
    }
  },
  watch: {
    'form.company_code': 'updatePreview',
    'form.category_code': 'updatePreview',
    'form.grade_code': 'updatePreview'
  },
  async mounted() {
    try {
      const [comps, cats, grades] = await Promise.all([
        api.listCompanies(),
        api.listCategories(),
        api.listGrades()
      ])
      this.companies = comps
      this.categories = cats
      this.grades = grades
    } catch (e) {
      this.$message.error(msg(e))
    }
    await this.loadAssets()
  },
  methods: {
    async loadAssets() {
      this.loading = true
      try {
        this.rows = await api.listAssets(this.filters.status)
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    },
    openCreate() {
      this.form = emptyForm()
      if (this.companies.length) this.form.company_code = this.companies[0].company_code
      if (this.categories.length) this.form.category_code = this.categories[0].category_code
      this.previewCode = ''
      this.dialog = { visible: true, saving: false }
      this.$nextTick(() => {
        this.$refs.formRef && this.$refs.formRef.clearValidate()
        this.updatePreview()
      })
    },
    async updatePreview() {
      if (!this.form.company_code || !this.form.category_code || !this.form.grade_code) {
        this.previewCode = ''
        return
      }
      try {
        const res = await api.previewCode({
          company_code: this.form.company_code,
          category_code: this.form.category_code,
          grade_code: this.form.grade_code,
          preview_seq: 1
        })
        this.previewCode = res.asset_code
      } catch (e) {
        this.previewCode = ''
      }
    },
    save() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.dialog.saving = true
        try {
          const payload = { ...this.form }
          if (payload.grade_code !== '03') payload.secret_level = ''
          await api.createAsset(payload)
          this.$message.success('登记成功')
          this.dialog.visible = false
          await this.loadAssets()
        } catch (e) {
          this.$message.error(msg(e))
        } finally {
          this.dialog.saving = false
        }
      })
    },
    openScrap(row) {
      const d = new Date()
      const date = d.getFullYear() + '-' +
        String(d.getMonth() + 1).padStart(2, '0') + '-' +
        String(d.getDate()).padStart(2, '0')
      this.scrap = {
        visible: true,
        saving: false,
        id: row.id,
        asset_code: row.asset_code,
        reason: '',
        date
      }
    },
    async submitScrap() {
      if (!this.scrap.reason.trim()) {
        this.$message.warning('请填写报废原因')
        return
      }
      if (!this.scrap.date) {
        this.$message.warning('请选择报废日期')
        return
      }
      this.scrap.saving = true
      try {
        await api.scrapAsset(this.scrap.id, {
          scrap_reason: this.scrap.reason,
          scrap_date: this.scrap.date
        })
        this.$message.success('已报废')
        this.scrap.visible = false
        await this.loadAssets()
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.scrap.saving = false
      }
    }
  }
}
</script>
