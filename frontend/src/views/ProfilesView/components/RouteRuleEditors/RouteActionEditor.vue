<script setup lang="ts">
import RouteOptionsEditor from './RouteOptionsEditor.vue'

defineProps<{ outboundOnly?: boolean; outboundOptions: { label: string; value: string }[] }>()
const model = defineModel<IActionOptions>({ required: true })
</script>

<template>
  <div class="form-item action-field action-field-wide">
    {{ $t('kernel.route.rules.outbound') }}
    <Select v-model="model.outbound" :options="outboundOptions" clearable />
  </div>
  <RouteOptionsEditor v-if="!outboundOnly" v-model="model" />
</template>
