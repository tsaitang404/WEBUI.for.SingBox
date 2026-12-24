<script setup lang="ts">
import { computed, h, inject, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/Button/index.vue'
import { useRulesetsStore, useSubscribesStore } from '@/stores'
import { compatibleNodes, compatibleRuleSuffixes, liveConfig, type LiveConfig, type LiveNode } from '@/utils/liveConfig'
import { message } from '@/utils'

const props = defineProps<{ id: string; kind: 'nodes' | 'rules' }>()
const { t } = useI18n()
const subscriptions = useSubscribesStore()
const rulesets = useRulesetsStore()
const cancel = inject<() => void>('cancel')
const submit = inject<() => void>('submit')
const snapshot = ref<LiveConfig>()
const nodes = ref<LiveNode[]>([])
const suffixes = ref<string[]>([])
const selected = ref<string[]>([])
const outbound = ref('default-egress')
const skipped = ref(0)
const slots = ref(0)
const busy = ref(false)
const error = ref('')
const candidates = computed(() => props.kind === 'nodes'
  ? nodes.value.map(n => ({ key: n.tag, label: n.tag + ' · ' + n.server + ':' + n.port }))
  : suffixes.value.map(suffix => ({ key: suffix, label: suffix })))
const targets = computed(() => ['direct','default-egress',...(snapshot.value?.nodes.map(n => n.tag) || [])])
async function load() {
  busy.value = true
  selected.value = []
  snapshot.value = undefined
  error.value = ''
  try {
    const s = await liveConfig()
    if (props.kind === 'nodes') {
      const { content } = await subscriptions.getSubscriptionContentWithRevision(props.id)
      const result = compatibleNodes(content || '[]', s)
      nodes.value = result.candidates
      skipped.value = result.skipped
      slots.value = result.slots
    } else {
      const content = await rulesets.getRulesetContent(props.id)
      const result = compatibleRuleSuffixes(content, s)
      suffixes.value = result.candidates
      skipped.value = result.skipped
      slots.value = result.slots
    }
    snapshot.value = s
    outbound.value = 'default-egress'
  } catch (e) { error.value = e instanceof Error ? e.message : String(e) }
  finally { busy.value = false }
}
async function apply() {
  const s = snapshot.value
  if (!s || busy.value || !selected.value.length || selected.value.length > slots.value) return
  busy.value = true
  error.value = ''
  try {
    const names = new Set(selected.value)
    await liveConfig({
      revision: s.revision,
      nodes: props.kind === 'nodes' ? [...s.nodes, ...nodes.value.filter(n => names.has(n.tag))] : s.nodes,
      rules: props.kind === 'rules' ? [...s.rules, ...suffixes.value.filter(v => names.has(v)).map(domain => ({domain, outbound:outbound.value}))] : s.rules,
    })
    message.success('common.success')
    submit?.()
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
    // No retry against a stale snapshot. User must reload before applying again.
    snapshot.value = undefined
    selected.value = []
  } finally { busy.value = false }
}
onMounted(load)
defineExpose({ modalSlots: {
  cancel: () => h(Button, { disabled:busy.value,onClick:cancel }, () => t('common.cancel')),
  submit: () => h(Button, { type:'primary',loading:busy.value,disabled:!snapshot.value || !selected.value.length || selected.value.length > slots.value,onClick:apply }, () => t('liveConfig.applySelected')),
}})
</script>
<template>
  <div class="live-import">
    <p>{{ t('liveConfig.importNotice') }}</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <Button v-if="error" type="text" :loading="busy" @click="load">{{ t('common.refresh') }}</Button>
    <template v-if="snapshot">
      <p>{{ t('liveConfig.importCount', { count:candidates.length, skipped, slots }) }}</p>
      <label v-if="kind === 'rules'">
        {{ t('liveConfig.outlet') }}
        <select v-model="outbound"><option v-for="tag in targets" :key="tag">{{ tag }}</option></select>
      </label>
      <div v-if="candidates.length===0">{{ t('liveConfig.noCompatible') }}</div>
      <label v-for="item in candidates" :key="item.key" class="check-row">
        <input v-model="selected" type="checkbox" :value="item.key" :disabled="busy || (!selected.includes(item.key) && selected.length>=slots)" />
        <span>{{ item.label }}</span>
      </label>
    </template>
  </div>
</template>
<style scoped>
.check-row { display:flex; align-items:center; gap:12px; min-height:44px; overflow-wrap:anywhere; }
.check-row input { width:20px; height:20px; flex-shrink:0; }
.live-import { display:grid; gap:8px; }
select { margin-left:8px; min-height:44px; background:var(--card-bg); color:inherit; }
</style>
