<script setup lang="ts">
import { useI18n } from 'vue-i18n'

import routes from '@/router/routes'

const { t } = useI18n()
</script>

<template>
  <nav class="primary-nav flex items-center justify-center">
    <div v-for="r in routes" :key="r.path">
      <RouterLink v-slot="{ navigate, href, isActive }" :to="r.path" custom>
        <a class="nav-link" :href="href" :aria-current="isActive ? 'page' : undefined" @click="navigate">
          <Button :type="isActive ? 'link' : 'text'" :icon="r.meta && r.meta.icon">
            {{ (r.meta && t(r.meta.name)) || r.name }}
          </Button>
        </a>
      </RouterLink>
    </div>
  </nav>
</template>

<style scoped>
.nav-link { display: block; text-decoration: none; }
@media (max-width: 640px) {
  .primary-nav {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    flex: none;
    gap: 4px;
    padding-bottom: 6px;
    border-bottom: 1px solid var(--border-color, #8884);
  }
  .nav-link :deep(.gui-button) {
    width: 100%;
    min-height: 44px;
    padding: 4px;
    font-size: 12px;
    white-space: normal;
  }
  .nav-link :deep(svg) { flex-shrink: 0; }
}
</style>
