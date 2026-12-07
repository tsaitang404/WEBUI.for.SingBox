<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiCall } from '@/bridge/http'

type Node = { tag: string; server: string; port: number; sni: string; password?: string }
type Rule = { domain: string; outbound: string }
type Status = {
  revision: string; nodes: Node[]; rules: Rule[]
  running: boolean; current: string; fallback: string[]; openai: string[]; china: string[]
}
const { t } = useI18n()
const state = ref<Status>()
const nodes = ref<(Node & { fixed?: boolean })[]>([])
const rules = ref<Rule[]>([])
const busy = ref(false)
const note = ref('')
const error = ref(false)
const destinations = computed(() => ['default-egress', 'direct', ...nodes.value.map(n => n.tag).filter(Boolean)])
const label = (s: string) => s === 'direct' ? t('hotspot.direct') : s === 'default-egress' ? t('hotspot.priority') : s === 'silk' ? 'Silk' : s === 'soul' ? 'Soul' : s

async function request(save = false) {
  busy.value = true
  note.value = ''
  error.value = false
  try {
    const args = save ? [{
      revision: state.value?.revision,
      nodes: nodes.value.map(n => ({ tag: n.tag.trim(), server: n.server.trim(), port: n.port, sni: n.sni.trim().toLowerCase(), password: n.password })),
      rules: rules.value.map(r => ({ domain: r.domain.trim().toLowerCase(), outbound: r.outbound })),
    }] : []
    const result = await apiCall<{ flag: boolean; data: Status | string }>(save ? '/hotspot/save' : '/hotspot/state', ...args)
    if (!result.flag || typeof result.data === 'string') throw new Error(String(result.data))
    state.value = result.data
    nodes.value = result.data.nodes.map(n => ({ ...n, password: '', fixed: n.tag === 'silk' || n.tag === 'soul' }))
    rules.value = result.data.rules.map(r => ({ ...r }))
    if (save) note.value = t('hotspot.saved')
  } catch (e) {
    error.value = true
    note.value = e instanceof Error ? e.message : String(e)
  } finally { busy.value = false }
}
onMounted(() => request())
</script>

<template>
  <section class="hotspot-page">
    <header class="hotspot-header">
      <div>
        <h1>{{ t('router.hotspot') }}</h1>
        <p>{{ t('hotspot.single') }}</p>
      </div>
      <button type="button" :disabled="busy" @click="request()">{{ t('common.refresh') }}</button>
    </header>
    <p v-if="note" role="status" :class="{ 'hotspot-error': error }">{{ note }}</p>
    <p v-if="busy" role="status">{{ t('hotspot.working') }}</p>
    <template v-if="state">
      <div class="hotspot-card">
        <strong>{{ state.running ? t('hotspot.running') : t('hotspot.offline') }}</strong>
        <p>{{ t('hotspot.current') }}：{{ state.current ? label(state.current) : '—' }}</p>
        <p>{{ t('hotspot.priority') }}：{{ state.fallback.map(label).join(' → ') }}</p>
        <p>{{ t('hotspot.guards') }}</p>
        <details><summary>{{ t('hotspot.showFixed') }}</summary>
          <p>OpenAI / ChatGPT → Soul</p>
          <p class="hotspot-domains">{{ state.openai.join('、') }}</p>
          <p>{{ t('hotspot.china') }}：{{ state.china.join('、') }}</p>
        </details>
      </div>
      <h2>{{ t('hotspot.nodes') }}</h2>
      <div v-for="(n, i) in nodes" :key="i" class="hotspot-card hotspot-fields">
        <label>{{ t('hotspot.tag') }}<input v-model="n.tag" :disabled="busy || n.fixed" maxlength="32" /></label>
        <label>{{ t('hotspot.server') }}<input v-model="n.server" :disabled="busy" autocapitalize="none" spellcheck="false" /></label>
        <label>{{ t('hotspot.port') }}<input v-model.number="n.port" :disabled="busy" type="number" min="1" max="65535" /></label>
        <label>TLS SNI<input v-model="n.sni" :disabled="busy" autocapitalize="none" spellcheck="false" /></label>
        <label>{{ t('hotspot.password') }}<input v-model="n.password" :disabled="busy" type="password" autocomplete="new-password" :placeholder="t('hotspot.keepPassword')" /></label>
        <button v-if="!n.fixed" type="button" :disabled="busy" @click="nodes.splice(i, 1)">{{ t('common.delete') }}</button>
      </div>
      <button type="button" :disabled="busy || nodes.length >= 10" @click="nodes.push({ tag: '', server: '', port: 443, sni: '', password: '' })">{{ t('hotspot.addNode') }}</button>
      <h2>{{ t('hotspot.rules') }}</h2>
      <p>{{ t('hotspot.rulesHint') }}</p>
      <div v-for="(r, i) in rules" :key="i" class="hotspot-card hotspot-fields">
        <label>{{ t('hotspot.domain') }}<input v-model="r.domain" :disabled="busy" placeholder="example.com" autocapitalize="none" spellcheck="false" /></label>
        <label>{{ t('hotspot.outbound') }}<select v-model="r.outbound" :disabled="busy"><option v-for="name in destinations" :key="name" :value="name">{{ label(name) }}</option></select></label>
        <button type="button" :disabled="busy" @click="rules.splice(i, 1)">{{ t('common.delete') }}</button>
      </div>
      <div class="hotspot-actions">
        <button type="button" :disabled="busy || rules.length >= 48" @click="rules.push({ domain: '', outbound: 'direct' })">{{ t('hotspot.addRule') }}</button>
        <button type="button" class="hotspot-apply" :disabled="busy || !state.running" @click="request(true)">{{ t('hotspot.apply') }}</button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.hotspot-page { overflow-y: auto; min-height: 0; padding: 4px 4px 24px; user-select: text; }
.hotspot-header, .hotspot-actions { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; justify-content: space-between; }
.hotspot-page h1 { font-size: 22px; margin: 4px 0; }
.hotspot-page h2 { font-size: 17px; margin-top: 20px; }
.hotspot-page p { margin: 8px 0; }
.hotspot-card { padding: 12px; margin: 10px 0; border-radius: 8px; color: var(--card-color); background: var(--card-bg); }
.hotspot-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: end; }
.hotspot-fields label { min-width: 0; display: flex; flex-direction: column; gap: 6px; }
.hotspot-page input, .hotspot-page select, .hotspot-page button { min-width: 0; min-height: 44px; font: inherit; color: var(--color); border: 1px solid var(--primary-color); border-radius: 6px; background: var(--bg-color); padding: 6px 10px; box-sizing: border-box; }
.hotspot-page input, .hotspot-page select { width: 100%; font-size: 16px; }
.hotspot-page button { cursor: pointer; }
.hotspot-page button:disabled { opacity: .55; cursor: not-allowed; }
.hotspot-page .hotspot-apply { background: var(--primary-color); color: #fff; }
.hotspot-error { color: #df5f5f; }
.hotspot-domains { overflow-wrap: anywhere; }
@media (max-width: 640px) {
  .hotspot-fields { grid-template-columns: minmax(0, 1fr); }
}
</style>
