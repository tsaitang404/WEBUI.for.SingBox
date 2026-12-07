<script setup lang="ts">
import { computed, h, inject, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import Button from '@/components/Button/index.vue'
import ResourceConflictNotice from '@/components/ResourceConflictNotice/index.vue'
import { liveConfig, parseLiveRules, toLiveRules, type LiveConfig } from '@/utils/liveConfig'
import { message } from '@/utils'
import RouteRulesConfig from './RouteRulesConfig.vue'

const { t } = useI18n()
const emit = defineEmits<{ saved: [] }>()
const cancel = inject<() => void>('cancel')
const submit = inject<() => void>('submit')
const editor = useTemplateRef('editor')
const snapshot = ref<LiveConfig>()
const rules = ref<IRule[]>([])
const pending = ref(false)
const conflict = ref(false)
const outlets = computed(() =>
  ['direct', 'default-egress', ...(snapshot.value?.nodes.map(n => n.tag) || [])]
    .map(tag => ({ label: tag, value: tag })),
)

async function load() {
  pending.value = true
  try {
    snapshot.value = await liveConfig()
    rules.value = toLiveRules(snapshot.value.rules)
    conflict.value = false
  } catch (error) {
    message.error(String(error))
  } finally {
    pending.value = false
  }
}
async function save() {
  if (!snapshot.value || pending.value || conflict.value) return
  pending.value = true
  try {
    await liveConfig({
      revision: snapshot.value.revision,
      nodes: snapshot.value.nodes,
      rules: parseLiveRules(rules.value),
    })
    emit('saved')
    submit?.()
  } catch (error) {
    if (error instanceof Error && error.message.startsWith('configuration changed;')) {
      conflict.value = true
    } else {
      message.error(String(error))
    }
  } finally {
    pending.value = false
  }
}
onMounted(load)

defineExpose({
  modalSlots: {
    toolbar: () => h(Button, {
      icon: 'add', type: 'text', 'aria-label': t('common.add'),
      disabled: !snapshot.value || pending.value || conflict.value,
      onClick: () => editor.value?.handleAdd(),
    }),
    cancel: () => h(Button, { disabled: pending.value, onClick: cancel }, () => t('common.cancel')),
    submit: () => h(Button, {
      type: 'primary', loading: pending.value, disabled: !snapshot.value || conflict.value,
      onClick: save,
    }, () => t('common.save')),
  },
})
</script>

<template>
  <ResourceConflictNotice
    v-if="conflict" kind="changed" :loading="pending" @reload="load"
  />
  <template v-if="snapshot">
    <RouteRulesConfig
      ref="editor" v-model="rules" :inbound-options="[]" :outbound-options="outlets"
      :server-options="[]" :rule-set="[]" suffix-only
    />
    <details class="mt-8">
      <summary>{{ t('liveConfig.fixed') }}</summary>
      <p v-if="snapshot.openai?.length">soul: {{ snapshot.openai.join(', ') }}</p>
      <p v-if="snapshot.china?.length">direct: {{ snapshot.china.join(', ') }}</p>
    </details>
  </template>
</template>
