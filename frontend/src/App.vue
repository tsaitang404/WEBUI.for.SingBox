<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { apiCall } from '@/bridge/http'

import { loadAuthToken, initWebSocket } from '@/bridge'
import {
  NavigationBar,
  TitleBar,
  SplashView,
  AboutView,
  CommandView,
  FullScreenLoading,
} from '@/components'
import { useBackendEvents } from '@/hooks/useBackendEvents'
import LoginView from '@/views/LoginView.vue'
import * as Stores from '@/stores'
import { sleep, message } from '@/utils'

const router = useRouter()
const appInitialized = ref(false)

const loading = ref(true)
const percent = ref(0)
const hasError = ref(false)

const appStore = Stores.useAppStore()
const appSettings = Stores.useAppSettingsStore()
appSettings.setupAppSettings()
const appConfig = Stores.useAppConfigStore()
const kernelApiStore = Stores.useKernelApiStore()
const subscribesStore = Stores.useSubscribesStore()
const { setupBackendEvents, syncConfigStores } = useBackendEvents()

const handleRestartCore = async () => {
  try {
    await kernelApiStore.restartCore()
  } catch (e: any) {
    message.error(e.message || e)
  }
}

window.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    const closeFn = appStore.modalStack.at(-1)
    closeFn?.()
  }
})

const initApp = async () => {
  if (appInitialized.value) {
    return
  }

  const authed = await loadAuthToken().catch(() => false)
  const showError = (err: string) => {
    hasError.value = true
    message.error(err)
  }
  if (!authed) {
    loading.value = false
    return
  }

  setupBackendEvents()
  initWebSocket(appSettings.sessionInfo.cacheToken)

  try {
    await Promise.all([
      appStore.setupAppVersion(),
      appStore.setupPlatform(),
      appConfig.setupAppConfig(),
      subscribesStore.setupSubscribes(),
      syncConfigStores(),
    ])

    if (appStore.platformOS === 'android') {
      appStore.hotspotManaged = await apiCall<{ flag: boolean }>('/hotspot/state')
        .then(result => result.flag).catch(() => false)
      if (appStore.hotspotManaged) {
        const active = router.currentRoute.value.name
        if (active !== 'Hotspot' && active !== 'Settings') await router.replace('/hotspot')
      }
    }

    const startTime = performance.now()
    percent.value = 40

    const duration = performance.now() - startTime
    percent.value = duration < 500 ? 80 : 100

    await sleep(Math.max(0, 1000 - duration))
  } catch (e: any) {
    showError(e.message || e)
  } finally {
    appInitialized.value = true
    loading.value = false
    if (!appStore.hotspotManaged) kernelApiStore.initCoreState()
  }
}

const handleAuthenticated = () => {
  appSettings.sessionInfo.authEnabled = true
  appSettings.sessionInfo.requireLogin = false
  if (appInitialized.value) {
    location.reload()
    return
  }
  initApp()
}

if (!appSettings.sessionInfo.requireLogin) {
  initApp()
}
</script>

<template>
  <FullScreenLoading
    v-if="appStore.isAppReloading"
    message="about.waitingForServiceRestart"
  />
  <LoginView v-if="appSettings.sessionInfo.requireLogin" @authenticated="handleAuthenticated" />
  <div v-else class="app-shell">
    <div class="app-zoomed">
      <SplashView v-if="loading">
        <Progress
          :percent="percent"
          :status="hasError ? 'danger' : 'primary'"
          :radius="10"
          type="circle"
        />
      </SplashView>
      <template v-else>
        <TitleBar />
        <div class="workspace flex-1 overflow-y-auto flex flex-col p-8">
          <NavigationBar />
          <div class="workspace-view flex flex-col overflow-y-auto mt-8 px-8 h-full">
            <RouterView #="{ Component }">
              <KeepAlive>
                <component :is="Component" />
              </KeepAlive>
            </RouterView>
          </div>
        </div>
      </template>

      <Modal
        v-model:open="appStore.showAbout"
        :cancel="false"
        :submit="false"
        mask-closable
        min-width="50"
      >
        <AboutView />
      </Modal>

      <Menu
        v-model="appStore.menuShow"
        :position="appStore.menuPosition"
        :menu-list="appStore.menuList"
      />

      <Tips
        v-model="appStore.tipsShow"
        :position="appStore.tipsPosition"
        :message="appStore.tipsMessage"
      />

      <CommandView v-if="!loading" />

      <div
        v-if="!appStore.hotspotManaged && (kernelApiStore.needRestart || kernelApiStore.restarting)"
        class="restart-core fixed right-32 bottom-32"
      >
        <Button
          v-tips="'home.overview.restart'"
          :loading="kernelApiStore.restarting"
          icon="restart"
          class="rounded-full w-42 h-42 shadow"
          @click="handleRestartCore"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.app-shell {
  height: 100vh;
  overflow: hidden;
  background:
    linear-gradient(90deg, rgba(0, 89, 214, 0.16), transparent 24% 76%, rgba(5, 62, 142, 0.16)),
    var(--bg-color);
}

.app-zoomed {
  zoom: 1.25;
  width: 80vw;
  height: 80vh;
  margin: 0 auto;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

@media (max-width: 640px) {
  .app-shell { height: 100dvh; background: var(--bg-color); }
  .app-zoomed { zoom: 1; width: 100%; height: 100%; }
  .workspace { min-height: 0; padding: 0 10px env(safe-area-inset-bottom, 0px); overflow: hidden; }
  .workspace-view { flex: 1; height: auto; min-height: 0; padding: 0 0 12px; }
  .restart-core { right: 12px; bottom: calc(12px + env(safe-area-inset-bottom, 0px)); }
}
</style>
