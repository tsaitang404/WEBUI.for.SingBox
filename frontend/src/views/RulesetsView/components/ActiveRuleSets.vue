<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { liveConfig, type LiveConfig } from '@/utils/liveConfig'
const { t } = useI18n()
const state = ref<LiveConfig>()
const busy = ref(false)
const error = ref('')
async function refresh() {
  if (busy.value) return
  busy.value = true
  try { state.value = await liveConfig(); error.value = '' }
  catch (e) { state.value = undefined; error.value = e instanceof Error ? e.message : String(e) }
  finally { busy.value = false }
}
onMounted(refresh)
</script>
<template>
  <Card :title="t('liveConfig.activeRulesets')" class="mb-8">
    <template #extra><Button type="text" :loading="busy" @click="refresh">{{ t('common.refresh') }}</Button></template>
    <p v-if="error" role="alert">{{ t('liveConfig.unavailable') }}: {{ error }}</p>
    <template v-else-if="state">
      <div v-for="r in (state.ruleSets ?? state.china.map(tag => ({tag,type:'',format:''})))" :key="r.tag" class="active-entry">
        <strong>{{ r.tag }}</strong><span>{{ [r.type,r.format].filter(Boolean).join(' / ') || t('liveConfig.fixed') }}</span>
      </div>
      <p>{{ t('liveConfig.fixed') }}: {{ state.china.join(', ') }} → direct</p>
      <p>{{ state.openai.join(', ') }} → soul</p>
      <p>{{ t('kernel.route.tab.rules') }}: {{ state.rules.length }}</p>
      <RouterLink to="/profiles">{{ t('liveConfig.editActiveRules') }}</RouterLink>
    </template>
    <p v-else>{{ t('liveConfig.loading') }}</p>
  </Card>
</template>
<style scoped>
.active-entry { display:flex; align-items:center; justify-content:space-between; gap:8px; padding:8px 0; flex-wrap:wrap; }
p { overflow-wrap:anywhere; }
a { color:var(--primary-color); display:inline-block; padding:10px 0; }
</style>
