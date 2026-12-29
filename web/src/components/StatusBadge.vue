<template>
  <span class="ops-status" :class="'is-' + (state?.tone || 'muted')">{{ state?.label || fallback }}</span>
</template>

<script setup>
defineProps({
  state: Object,
  fallback: { type: String, default: '未知' }
})
</script>
