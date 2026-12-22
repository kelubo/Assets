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
        <el-table-column label="厂商" width="110">
          <template #default="{ row }">{{ row.vendor || '-' }}</template>
        </el-table-column>
        <el-table-column prop="grade_code" label="档位" width="80">
          <template #default="{ row }">{{ row.grade_code }}</template>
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
        <el-table-column label="操作" width="200">
          <template #default="{ row }">
            <el-button size="small" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" @click="openDetail(row)">详情</el-button>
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

    <!-- 登记 / 编辑弹窗 -->
    <el-dialog
      v-model="dialog.visible"
      :title="dialog.mode === 'edit' ? '编辑资产台账' : '登记资产'"
      width="760px"
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="公司码" prop="company_code">
              <el-select
                v-model="form.company_code"
                placeholder="选择公司码"
                style="width: 100%"
                :disabled="dialog.mode === 'edit'"
              >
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
              <el-select
                v-model="form.category_code"
                placeholder="选择分类码"
                style="width: 100%"
                :disabled="dialog.mode === 'edit'"
              >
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
              <el-select v-model="form.grade_code" style="width: 100%" :disabled="dialog.mode === 'edit'">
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
              <el-select v-model="form.secret_level" placeholder="03 档必填" style="width: 100%" :disabled="dialog.mode === 'edit'">
                <el-option label="绝密" value="绝密" />
                <el-option label="机密" value="机密" />
                <el-option label="秘密" value="秘密" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-alert
          v-if="previewCode && dialog.mode !== 'edit'"
          :title="'编号格式预演：' + previewCode + '（实际序号以登记时取号为准）'"
          type="info"
          :closable="false"
          style="margin-bottom: 16px"
        />

        <el-form-item label="资产名称" prop="asset_name">
          <el-input v-model="form.asset_name" />
        </el-form-item>

        <el-form-item label="厂商/型号">
          <el-cascader
            v-model="vmPath"
            :options="vendorTree"
            :props="{ expandTrigger: 'hover', checkStrictly: false }"
            placeholder="逐级选择：厂商 → 产品线 → 系列 → 型号"
            style="width: 100%"
            clearable
            @change="onVendorModelChange"
          />
          <div class="hint" v-if="!vendorTree.length">
            码值树为空，请先在「厂商型号」页维护后再登记。
          </div>
        </el-form-item>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="已选厂商">
              <el-input v-model="form.vendor" placeholder="由上方级联自动填入" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="已选型号">
              <el-input v-model="form.model" placeholder="由上方级联自动填入" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="责任人">
              <el-input v-model="form.responsible_person" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="部门">
              <el-input v-model="form.department" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="序列号">
              <el-input v-model="form.serial_number" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="位置">
              <el-select v-model="form.location" placeholder="选择地点" style="width: 100%" clearable filterable>
                <el-option
                  v-for="l in locations"
                  :key="l.id"
                  :label="l.location_name"
                  :value="l.location_name"
                />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="使用状态" v-if="dialog.mode === 'edit'">
          <el-radio-group v-model="form.usage_status">
            <el-radio-button label="在用" />
            <el-radio-button label="闲置" />
          </el-radio-group>
          <span class="hint">报废请走列表的「报废」按钮。</span>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialog.visible = false">取消</el-button>
        <el-button type="primary" :loading="dialog.saving" @click="save">
          {{ dialog.mode === 'edit' ? '保存变更' : '登记' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 详情 + 变更审计 -->
    <el-dialog v-model="detail.visible" title="资产详情" width="720px">
      <el-descriptions :column="2" border v-if="detail.asset">
        <el-descriptions-item label="编号">{{ detail.asset.asset_code }}</el-descriptions-item>
        <el-descriptions-item label="名称">{{ detail.asset.asset_name }}</el-descriptions-item>
        <el-descriptions-item label="厂商">{{ detail.asset.vendor || '-' }}</el-descriptions-item>
        <el-descriptions-item label="型号">{{ detail.asset.model || '-' }}</el-descriptions-item>
        <el-descriptions-item label="责任人">{{ detail.asset.responsible_person || '-' }}</el-descriptions-item>
        <el-descriptions-item label="部门">{{ detail.asset.department || '-' }}</el-descriptions-item>
        <el-descriptions-item label="位置">{{ detail.asset.location || '-' }}</el-descriptions-item>
        <el-descriptions-item label="使用状态">{{ detail.asset.usage_status }}</el-descriptions-item>
        <el-descriptions-item label="序列号">{{ detail.asset.serial_number || '-' }}</el-descriptions-item>
        <el-descriptions-item label="备注">{{ detail.asset.remark || '-' }}</el-descriptions-item>
      </el-descriptions>
      <h4 style="margin: 18px 0 8px">变更记录</h4>
      <el-table :data="detail.changes" size="small" border v-loading="detail.loading">
        <el-table-column prop="change_time" label="时间" width="160" />
        <el-table-column prop="field_name" label="字段" width="140" />
        <el-table-column prop="old_value" label="变更前">
          <template #default="{ row }">{{ row.old_value || '-' }}</template>
        </el-table-column>
        <el-table-column prop="new_value" label="变更后">
          <template #default="{ row }">{{ row.new_value || '-' }}</template>
        </el-table-column>
        <el-table-column prop="operator" label="操作人" width="100" />
      </el-table>
      <template #footer>
        <el-button @click="detail.visible = false">关闭</el-button>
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
  usage_status: '在用',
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
      locations: [],
      vendorTree: [],
      vmNodeMap: {},
      vmPath: [],
      loading: false,
      filters: { status: '' },
      dialog: { visible: false, saving: false, mode: 'create', id: null },
      form: emptyForm(),
      previewCode: '',
      detail: { visible: false, loading: false, asset: null, changes: [] },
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
      const [comps, cats, grades, locs, vm] = await Promise.all([
        api.listCompanies(),
        api.listCategories(),
        api.listGrades(),
        api.listLocations(),
        api.listVendorModels()
      ])
      this.companies = comps
      this.categories = cats
      this.grades = grades
      this.locations = locs
      this.vmNodeMap = {}
      vm.forEach((n) => { this.vmNodeMap[n.id] = n })
      this.vendorTree = this.buildVendorTree(vm)
    } catch (e) {
      this.$message.error(msg(e))
    }
    await this.loadAssets()
  },
  methods: {
    buildVendorTree(nodes) {
      const map = {}
      nodes.forEach((n) => {
        map[n.id] = { value: n.id, label: n.node_name, children: [] }
      })
      const roots = []
      nodes.forEach((n) => {
        const node = map[n.id]
        if (!n.parent_id || !map[n.parent_id]) roots.push(node)
        else map[n.parent_id].children.push(node)
      })
      const clean = (arr) => arr.forEach((x) => {
        if (!x.children.length) delete x.children
        else clean(x.children)
      })
      clean(roots)
      return roots
    },
    onVendorModelChange(path) {
      if (!path || !path.length) {
        this.form.vendor = ''
        this.form.model = ''
        return
      }
      const first = this.vmNodeMap[path[0]]
      const last = this.vmNodeMap[path[path.length - 1]]
      this.form.vendor = first ? first.node_name : ''
      this.form.model = last ? last.node_name : ''
    },
    findNodeId(nodeType, name) {
      for (const id in this.vmNodeMap) {
        const n = this.vmNodeMap[id]
        if (n.node_type === nodeType && n.node_name === name) return n.id
      }
      return null
    },
    buildPath(modelId) {
      const path = []
      let cur = this.vmNodeMap[modelId]
      while (cur) {
        path.unshift(cur.id)
        cur = cur.parent_id ? this.vmNodeMap[cur.parent_id] : null
      }
      return path
    },
    pathForAsset(asset) {
      if (!asset || !asset.model) return []
      let modelId = this.findNodeId('model', asset.model)
      // 型号名找不到时，尝试任意类型节点（兼容历史数据层级不标准）
      if (!modelId) modelId = this.findNodeId(null, asset.model)
      return modelId ? this.buildPath(modelId) : []
    },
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
      this.vmPath = []
      this.previewCode = ''
      this.dialog = { visible: true, saving: false, mode: 'create', id: null }
      this.$nextTick(() => {
        this.$refs.formRef && this.$refs.formRef.clearValidate()
        this.updatePreview()
      })
    },
    openEdit(row) {
      this.form = { ...emptyForm(), ...row }
      this.vmPath = this.pathForAsset(row)
      this.previewCode = ''
      this.dialog = { visible: true, saving: false, mode: 'edit', id: row.id }
      this.$nextTick(() => {
        this.$refs.formRef && this.$refs.formRef.clearValidate()
      })
    },
    async openDetail(row) {
      this.detail = { visible: true, loading: true, asset: row, changes: [] }
      try {
        const changes = await api.listAssetChanges(row.asset_code, 100)
        this.detail.changes = changes
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.detail.loading = false
      }
    },
    async updatePreview() {
      if (this.dialog.mode === 'edit') return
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
          if (this.dialog.mode === 'edit') {
            const payload = {
              asset_name: this.form.asset_name,
              model: this.form.model,
              vendor: this.form.vendor,
              responsible_person: this.form.responsible_person,
              department: this.form.department,
              serial_number: this.form.serial_number,
              location: this.form.location,
              usage_status: this.form.usage_status,
              remark: this.form.remark
            }
            await api.updateAsset(this.dialog.id, payload)
            this.$message.success('变更已保存')
          } else {
            const payload = { ...this.form }
            if (payload.grade_code !== '03') payload.secret_level = ''
            delete payload.usage_status
            await api.createAsset(payload)
            this.$message.success('登记成功')
          }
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
