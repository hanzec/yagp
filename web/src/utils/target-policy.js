export const targetStrategies = { round: '轮询', rand: '随机', fifo: '先进先出', hash: '哈希' }

const usesOriginalTarget = config => Boolean(config?.use_original_target || config?.use_clash_ruleset)

const hasRuleSelection = config => Boolean(config?.use_clash_ruleset || config?.ruleset_ids?.length || config?.manual_domains?.length)

export const parseManualDomains = value => value.split(/\r?\n/).map(domain => domain.trim()).filter(Boolean)

export const targetRoutingFields = config => ({
  targetList: config?.targets?.length ? [...config.targets] : [''],
  strategy: config?.strategy || 'round',
  use_original_target: usesOriginalTarget(config),
  match_rules: hasRuleSelection(config),
  ruleset_ids: config?.ruleset_ids?.length ? [...config.ruleset_ids] : config?.use_clash_ruleset ? [1] : [],
  manualDomainsText: (config?.manual_domains || []).join('\n')
})

export const fixedTargetPayload = form => !form || form.use_original_target
  ? { targets: [], strategy: 'round' }
  : { targets: form.targetList.map(address => address.trim()).filter(Boolean), strategy: form.strategy }

export const isLegacyClashSelection = form => form.use_original_target && form.match_rules &&
  form.ruleset_ids.length === 1 && form.ruleset_ids[0] === 1 && !parseManualDomains(form.manualDomainsText).length

export const targetRoutingPayload = (form, previous) => {
  const legacyClash = previous?.use_clash_ruleset && isLegacyClashSelection(form)
  const payload = { use_clash_ruleset: Boolean(legacyClash) }
  if (legacyClash) return payload
  if (usesOriginalTarget(previous) || form.use_original_target) payload.use_original_target = form.use_original_target
  if (hasRuleSelection(previous) || form.use_original_target) {
    payload.ruleset_ids = form.use_original_target && form.match_rules ? [...form.ruleset_ids] : []
    payload.manual_domains = form.use_original_target && form.match_rules ? parseManualDomains(form.manualDomainsText) : []
  }
  return payload
}
