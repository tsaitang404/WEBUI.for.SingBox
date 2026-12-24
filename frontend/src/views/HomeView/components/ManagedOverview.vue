<script setup lang="ts">
import { ref, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { liveConfig, type LiveConfig } from '@/utils/liveConfig'
import { formatBytes } from '@/utils'
const { t } = useI18n()
const state = ref<LiveConfig>()
const busy = ref(false)
const error = ref('')
const updated = ref('')
let timer: ReturnType<typeof setInterval> | undefined
async function refresh() {
  if (busy.value) return
  busy.value = true
  try {
    state.value = await liveConfig()
    error.value = ''
    updated.value = new Date().toLocaleTimeString()
  } catch (e) {
    state.value = undefined
    error.value = e instanceof Error ? e.message : String(e)
  } finally { busy.value = false }
}
onMounted(() => { void refresh(); timer = setInterval(refresh, 10000) })
onBeforeUnmount(() => { if (timer) clearInterval(timer) })
</script>

<template>
  <div class="managed-overview">
    <Card :title="t('liveConfig.name')">
      <template #extra><Button type="text" :loading="busy" @click="refresh">{{ t('common.refresh') }}</Button></template>
      <div v-if="error" role="alert">{{ t('liveConfig.unavailable') }}: {{ error }}</div>
      <div v-else-if="state">
        <div class="metrics">
          <div><small>{{ t('liveConfig.status') }}</small><strong>{{ t(state.running ? 'liveConfig.running' : 'liveConfig.stopped') }}</strong></div>
          <div><small>{{ t('liveConfig.outlet') }}</small><strong>{{ state.current || '—' }}</strong></div>
          <div><small>{{ t('profile.step.outbounds') }}</small><strong>{{ state.nodes.length }}</strong></div>
          <div><small>{{ t('kernel.route.tab.rules') }}</small><strong>{{ state.rules.length }}</strong></div>
        </div>
        <p>{{ t('liveConfig.fallback') }}: {{ state.fallback.join(' → ') }}</p>
        <p>{{ t('liveConfig.updated') }}: {{ updated }}</p>
      </div>
      <p v-else>{{ t('liveConfig.loading') }}</p>
    </Card>
    <Card v-if="state" :title="t('liveConfig.traffic')">
      <div v-if="state.traffic" class="metrics">
        <div><small>{{ t('subscribes.upload') }}</small><strong>{{ formatBytes(state.traffic.upload) }}</strong></div>
        <div><small>{{ t('subscribes.download') }}</small><strong>{{ formatBytes(state.traffic.download) }}</strong></div>
        <div><small>{{ t('home.overview.connections') }}</small><strong>{{ state.traffic.connections }}</strong></div>
      </div>
      <p v-else>{{ t('liveConfig.telemetryUnavailable') }}</p>
    </Card>
    <Card v-if="state" :title="t('liveConfig.health')">
      <div v-for="name in ['silk','soul']" :key="name" class="health-line">
        <strong>{{ name }}</strong><span>{{ t('liveConfig.health_' + (state.health?.[name] || 'unknown')) }}</span>
      </div>
      <p>{{ t('liveConfig.healthNotice') }}</p>
    </Card>
    <Card :title="t('liveConfig.manage')">
      <div class="links">
        <RouterLink v-for="entry in [{path:'/profiles',label:'router.profiles'},{path:'/subscriptions',label:'router.subscriptions'},{path:'/rulesets',label:'router.rulesets'},{path:'/scheduledtasks',label:'router.scheduledtasks'}]" :key="entry.path" :to="entry.path">{{ t(entry.label) }}</RouterLink>
      </div>
    </Card>
  </div>
</template>
<style scoped>
.managed-overview { display: grid; gap: 12px; padding-bottom: 12px; }
.metrics { display: grid; grid-template-columns: repeat(2,minmax(0,1fr)); gap: 12px; margin: 8px 0; }
.metrics div { display: flex; flex-direction: column; gap: 4px; overflow-wrap: anywhere; }
.metrics strong { font-size: 18px; }
.health-line { display: flex; align-items: center; justify-content: space-between; padding: 8px 0; }
.links { display: flex; gap: 12px; flex-wrap: wrap; }
.links a { padding: 10px; min-height: 44px; color: var(--primary-color); }
</style>
