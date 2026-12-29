import { computed, onMounted, ref } from 'vue'
import { getRoutingNodes } from '@/api/node'

export function useRoutingNodes() {
  const nodeList = ref([])
  const nodesById = computed(() => new Map(nodeList.value.map(node => [node.id, node])))
  const nodeOptionsLoading = ref(false)
  const nodeOptionsError = ref(false)

  async function fetchNodes() {
    if (nodeOptionsLoading.value) return
    nodeOptionsLoading.value = true
    try {
      nodeList.value = await getRoutingNodes()
      nodeOptionsError.value = false
    } catch {
      nodeOptionsError.value = true
    } finally {
      nodeOptionsLoading.value = false
    }
  }

  onMounted(fetchNodes)
  return { nodeList, nodesById, nodeOptionsLoading, nodeOptionsError, fetchNodes }
}
