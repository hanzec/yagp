import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'

export function copiedName(name) {
  const suffix = '-copy'
  // The API counts Unicode code points, so keep surrogate pairs intact at the limit.
  return [...name].slice(0, 100 - suffix.length).join('') + suffix
}

export function useInventoryList(loadPage) {
  const items = ref([])
  const total = ref(null)
  const loading = ref(true)
  const loadError = ref(false)
  let activeRequest = null

  async function fetchData(silent = false) {
    if (silent && (activeRequest || loadError.value)) return
    // A user action supersedes an older request. A polling tick waits for it to finish.
    const request = Symbol()
    activeRequest = request
    if (!silent) loading.value = true
    try {
      const { data } = await loadPage()
      if (activeRequest !== request) return
      items.value = data.list || []
      total.value = data.total || 0
      loadError.value = false
    } catch {
      if (activeRequest === request) loadError.value = true
    } finally {
      if (activeRequest === request) {
        activeRequest = null
        loading.value = false
      }
    }
  }
  return { items, total, loading, loadError, fetchData }
}

// Polling and pagination use the last submitted values, not edits still in the form.
export function useInventoryFilters(emptyFilters, onApply) {
  const filters = reactive({ ...emptyFilters })
  const applied = reactive({ ...emptyFilters })
  const hasFilters = computed(() => Object.values(applied).some(Boolean))

  function applyFilters() {
    for (const [key, value] of Object.entries(filters)) {
      applied[key] = typeof value === 'string' ? value.trim() : value
    }
    onApply()
  }

  function clearFilters() {
    Object.assign(filters, emptyFilters)
    applyFilters()
  }

  return { filters, applied, hasFilters, applyFilters, clearFilters }
}

export function usePagedInventory(loadPage, emptyFilters) {
  const page = ref(1)
  const pageSize = ref(10)
  const search = useInventoryFilters(emptyFilters, () => {
    list.items.value = []
    list.total.value = 0
    if (page.value === 1) list.fetchData()
    else page.value = 1
  })
  const list = useInventoryList(() => loadPage({ page: page.value, pageSize: pageSize.value, ...search.applied }))

  watch([page, pageSize], () => list.fetchData())
  onMounted(list.fetchData)
  return { ...list, ...search, page, pageSize }
}

export function useInventoryPolling(refresh, interval = 5000) {
  let timer
  onMounted(() => {
    timer = setInterval(() => {
      if (!document.hidden) refresh(true)
    }, interval)
  })
  onBeforeUnmount(() => clearInterval(timer))
}

export async function loadAllPages(loadPage) {
  const rows = []
  const pageSize = 100
  for (let page = 1; ; page++) {
    const { data } = await loadPage({ page, pageSize })
    const batch = data.list || []
    rows.push(...batch)
    if (rows.length >= data.total || batch.length < pageSize) return rows
  }
}
