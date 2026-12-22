<template>
  <div class="page">
    <div class="toolbar">
      <h2>厂商型号</h2>
      <el-button type="primary" @click="openCreate('vendor', 0)">新增厂商</el-button>
      <el-button @click="load">刷新</el-button>
      <el-tag type="info">四级树：厂商 → 产品线 → 系列 → 型号（型号可直接挂产品线）</el-tag>
    </div>
    <p class="hint">
      登记设备时从此处级联选择。产品线/系列只做筛选助手，台账只存厂商名+型号名。
      节点被资产引用后请先锁定，再改名会失配。
    </p>
    <div class="tree-wrap">
      <el-tree
        :data="tree"
        :props="{ label: 'label', children: 'children' }"
        node-key="id"
        default-expand-all
        :expand-on-click-node="false"
      >
        <template #default="{ node, data }">
          <span class="tree-node">
            <el-tag size="small" :type="typeTag(data.node_type)">{{ typeLabel(data.node_type) }}</el-tag>
            <span class="node-name">{{ data.label }}</span>
            <el-tag size="small" v-if="data.code_locked" type="warning">锁</el-tag>
            <span class="node-actions">
              <el-button link type="primary" size="small" @click="openChild(data)">加下级</el-button>
              <el-button link size="small" :disabled="data.code_locked" @click="openEdit(data)">改名</el-button>
              <el-button link type="warning" size="small" :disabled="data.code_locked" @click="lock(data)">锁定</el-button>
              <el-button link type="danger" size="small" :disabled="data.code_locked" @click="remove(data)">删除</el-button>
            </span>
          </span>
        </template>
      </el-tree>
    </div>

    <el-dialog v-model="dialog.visible" :title="dialog.title" width="440px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-form-item label="节点类型" v-if="dialog.mode === 'create'">
          <el-select v-model="form.node_type" style="width: 100%" :disabled="!!form.parent_id">
            <el-option label="厂商" value="vendor" />
            <el-option label="产品线" value="product_line" />
            <el-option label="系列" value="series" />
            <el-option label="型号" value="model" />
          </el-select>
        </el-form-item>
        <el-form-item label="父节点" v-if="dialog.mode === 'create' && form.parent_id">
          <el-input :value="parentName" disabled />
        </el-form-item>
        <el-form-item label="名称" prop="node_name">
          <el-input v-model="form.node_name" />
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
  name: 'VendorModels',
  data() {
    return {
      tree: [],
      nodeMap: {},
      loading: false,
      saving: false,
      dialog: { visible: false, mode: 'create', title: '', id: null },
      form: { node_type: 'vendor', node_name: '', parent_id: 0, sort_order: 0 },
      rules: {
        node_name: [{ required: true, message: '请输入名称', trigger: 'blur' }]
      }
    }
  },
  computed: {
    parentName() {
      const p = this.nodeMap[this.form.parent_id]
      return p ? p.label : ''
    }
  },
  async mounted() {
    await this.load()
  },
  methods: {
    typeLabel(t) {
      return { vendor: '厂商', product_line: '产品线', series: '系列', model: '型号' }[t] || t
    },
    typeTag(t) {
      return { vendor: 'primary', product_line: 'success', series: 'info', model: 'warning' }[t] || 'info'
    },
    async load() {
      this.loading = true
      try {
        const nodes = await api.listVendorModels()
        this.nodeMap = {}
        nodes.forEach((n) => { this.nodeMap[n.id] = { ...n, label: n.node_name } })
        const map = {}
        nodes.forEach((n) => { map[n.id] = { id: n.id, label: n.node_name, node_type: n.node_type, code_locked: n.code_locked, children: [] } })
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
        this.tree = roots
      } catch (e) {
        this.$message.error(msg(e))
      } finally {
        this.loading = false
      }
    },
    openCreate(type, parentId) {
      const nextType = { vendor: 'product_line', product_line: 'series', series: 'model', model: 'model' }[type] || 'vendor'
      this.dialog = { visible: true, mode: 'create', title: '新增节点', id: null }
      this.form = { node_type: nextType, node_name: '', parent_id: parentId, sort_order: 0 }
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    openChild(data) {
      this.openCreate(data.node_type, data.id)
    },
    openEdit(data) {
      this.dialog = { visible: true, mode: 'edit', title: '改名', id: data.id }
      this.form = { node_type: data.node_type, node_name: data.node_name, parent_id: data.parent_id, sort_order: data.sort_order }
      this.$nextTick(() => this.$refs.formRef && this.$refs.formRef.clearValidate())
    },
    save() {
      this.$refs.formRef.validate(async (valid) => {
        if (!valid) return
        this.saving = true
        try {
          if (this.dialog.mode === 'edit') {
            await api.updateVendorModel(this.dialog.id, {
              node_name: this.form.node_name,
              sort_order: this.form.sort_order
            })
          } else {
            await api.createVendorModel({
              node_type: this.form.node_type,
              node_name: this.form.node_name,
              parent_id: this.form.parent_id,
              sort_order: this.form.sort_order
            })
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
    async lock(data) {
      try {
        await this.$confirm('锁定后不可改名/删除，确认锁定「' + data.label + '」？', '提示', { type: 'warning' })
      } catch (e) {
        return
      }
      try {
        await api.lockVendorModel(data.id)
        this.$message.success('已锁定')
        await this.load()
      } catch (e) {
        this.$message.error(msg(e))
      }
    },
    async remove(data) {
      try {
        await this.$confirm('确认删除节点「' + data.label + '」？', '提示', { type: 'warning' })
        await api.deleteVendorModel(data.id)
        this.$message.success('已删除')
        await this.load()
      } catch (e) {
        if (e !== 'cancel' && e !== 'close') this.$message.error(msg(e))
      }
    }
  }
}
</script>
