<template>
  <el-form-item label="目标地址" prop="targetList" class="target-addresses" :rules="[{ required, validator: validateTargets, trigger: 'blur' }]">
    <div class="target-list">
      <div v-for="(_, index) in form.targetList" :key="index" class="target-item">
        <el-input v-model.trim="form.targetList[index]" :aria-label="'目标地址 ' + (index + 1)" :aria-describedby="helpId" placeholder="例如 example.com:443 或 192.168.1.10:8080" />
        <el-button text type="danger" :icon="Remove" :aria-label="'移除目标地址 ' + (index + 1)" @click="removeTarget(index)" />
      </div>
      <el-button :icon="Plus" @click="form.targetList.push('')">添加目标地址</el-button>
      <p :id="helpId" class="target-hint ops-muted">填写域名或 IP 与端口。HTTPS 会透传客户端发送的 SNI，无需额外开启。</p>
    </div>
  </el-form-item>
  <el-form-item label="负载均衡" prop="strategy">
    <el-select v-model="form.strategy">
      <el-option v-for="(label, value) in targetStrategies" :key="value" :label="label" :value="value" />
    </el-select>
  </el-form-item>
</template>

<script setup>
import { Plus, Remove } from '@element-plus/icons-vue'
import { targetStrategies } from '@/utils/target-policy'

const props = defineProps({
  form: { type: Object, required: true },
  helpId: { type: String, required: true },
  required: Boolean
})

function removeTarget(index) {
  const targets = props.form.targetList
  targets.splice(index, 1)
  if (!targets.length) targets.push('')
}

function validateTargets(_rule, value, callback) {
  callback(value.some(address => address.trim()) ? undefined : new Error('请至少填写一个目标地址'))
}
</script>

<style scoped>
.target-addresses { grid-column: 1 / -1; }
.target-list { display: grid; gap: 8px; width: 100%; }
.target-item { display: flex; align-items: center; gap: 8px; }
.target-item .el-input { min-width: 0; }
.target-list > .el-button { justify-self: start; }
.target-hint { margin: 4px 0 0; font-size: var(--ops-text-xs); line-height: 1.5; }
</style>
