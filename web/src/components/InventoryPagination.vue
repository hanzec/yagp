<template>
  <footer class="inventory-pagination" :class="{ 'separate-size': separateSize }">
    <span class="ops-muted"><slot /></span>
    <div class="inventory-page-controls">
      <el-select v-if="separateSize" v-model="pageSize" class="inventory-page-size" :aria-label="'每页' + label + '数'" @change="$emit('size-change')">
        <el-option v-for="size in sizes" :key="size" :label="size + ' 条/页'" :value="size" />
      </el-select>
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="sizes"
        :pager-count="5"
        :layout="separateSize ? 'prev, pager, next' : 'sizes, prev, pager, next'"
        :aria-label="label + '列表分页'"
        @current-change="$emit('current-change')"
      />
    </div>
  </footer>
</template>

<script setup>
defineProps({
  label: { type: String, required: true },
  total: { type: Number, required: true },
  separateSize: Boolean
})
defineEmits(['current-change', 'size-change'])
const page = defineModel('page', { type: Number, required: true })
const pageSize = defineModel('pageSize', { type: Number, required: true })
const sizes = [10, 20, 50, 100]
</script>

<style scoped>
.inventory-pagination {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
  padding: 12px var(--ops-card-padding);
  border-top: 1px solid var(--ops-border);
  font-size: var(--ops-text-sm);
}
.inventory-pagination.separate-size { gap: 10px; font-size: inherit; }
.inventory-page-controls { display: flex; align-items: center; flex-wrap: wrap; max-width: 100%; gap: 8px; }
.inventory-page-size { width: 112px; }
.inventory-pagination :deep(.el-pagination) { max-width: 100%; flex-wrap: wrap; gap: 8px 4px; white-space: normal; }
.separate-size :deep(.el-pagination) { row-gap: 4px; }

@media (max-width: 700px) {
  .inventory-page-controls :deep(.el-pagination button),
  .inventory-page-controls :deep(.el-pager li),
  .separate-size :deep(.el-select__wrapper) { min-height: 44px; }
}
</style>
