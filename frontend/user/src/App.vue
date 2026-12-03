<template>
  <div class="min-h-screen bg-background text-foreground flex flex-col">
    <!-- 首次访问还不知道站点用哪套模板时先不渲染外壳，等配置返回（见 shellReady） -->
    <template v-if="shellReady">
      <!-- vault 模板：自带顶栏/页脚的外壳包裹页面（控制台仍走下方分支） -->
      <VaultLayout v-if="activeTemplate === 'vault' && !isResellerConsole">
        <ErrorBoundary>
          <RouterView v-slot="{ Component }">
            <component :is="Component" @vue:mounted="finishStartup" />
          </RouterView>
        </ErrorBoundary>
      </VaultLayout>

      <!-- atelier 模板：Prism 精密科技外壳（悬浮导航 + 点阵画布 + 靛蓝令牌） -->
      <AtelierLayout v-else-if="activeTemplate === 'atelier' && !isResellerConsole">
        <ErrorBoundary>
          <RouterView v-slot="{ Component }">
            <component :is="Component" @vue:mounted="finishStartup" />
          </RouterView>
        </ErrorBoundary>
      </AtelierLayout>

      <!-- classic 模板 / 分销控制台（保持原有结构不变） -->
      <template v-else>
        <Navbar v-if="!isResellerConsole" />
        <main class="flex-1" :class="isResellerConsole ? '' : 'pb-14 lg:pb-0'">
          <ErrorBoundary>
            <RouterView v-slot="{ Component }">
              <component :is="Component" @vue:mounted="finishStartup" />
            </RouterView>
          </ErrorBoundary>
        </main>
        <Footer v-if="!isResellerConsole" />
        <BackToTop v-if="!isResellerConsole" />
        <MobileBottomNav v-if="!isResellerConsole" />
      </template>
    </template>

    <div v-if="!booting && navigationLoading" data-route-loading role="status" :aria-label="t('common.loading')"
      class="pointer-events-none fixed inset-x-0 top-0 z-[60] h-0.5 bg-foreground/25 motion-safe:animate-pulse" />
    <Toast />
    <ConfirmDialog />
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore } from './stores/app'
import { getActiveTemplate, hasTemplateHint, rememberTemplate } from './templates/registry'
import Navbar from './components/Navbar.vue'
import Footer from './components/Footer.vue'
import Toast from './components/Toast.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import ErrorBoundary from './components/ErrorBoundary.vue'
import BackToTop from './components/BackToTop.vue'
import MobileBottomNav from './components/MobileBottomNav.vue'
import { navigationLoading, warmupCommonRoutes } from './router'
import { warmupLocaleMessages } from './i18n'
import { revealAfterHomeStyles, waitForFirstPage } from './utils/storefrontLoading'

// 独立模板外壳按需加载，classic 用户不会拉取其 chunk/样式
const VaultLayout = defineAsyncComponent(() => import('./templates/vault/layout/VaultLayout.vue'))
const AtelierLayout = defineAsyncComponent(() => import('./templates/atelier/layout/AtelierLayout.vue'))

// config 由 router.beforeEach 统一加载，无需在此重复调用
const appStore = useAppStore()
const { t } = useI18n()
const route = useRoute()
const isResellerConsole = computed(() => route.meta.resellerConsole === true)
// getActiveTemplate 读取 appStore.config（响应式），config 加载后会重新计算
const activeTemplate = computed(() => getActiveTemplate())

const boot = document.getElementById('dj-user-boot')
const booting = ref(!!boot)
let handoffStarted = false
async function finishStartup() {
  delete route.meta.homeBootstrap
  if (handoffStarted) return
  handoffStarted = true
  await waitForFirstPage()
  const warmup = () => {
    warmupCommonRoutes()
    warmupLocaleMessages()
  }
  if (!boot) {
    warmup()
    return
  }
  await nextTick()
  const root = document.documentElement
  const reveal = () => {
    boot.setAttribute('data-leaving', '')
    root.classList.remove('dj-user-starting')
    const remove = () => {
      if (!booting.value) return
      boot.remove()
      booting.value = false
      warmup()
    }
    boot.addEventListener('transitionend', (event) => {
      if (event.target === boot && event.propertyName === 'opacity') remove()
    })
    setTimeout(remove, 240)
  }
  const stylesheet = document.querySelector<HTMLLinkElement>('#dj-home-main-css')
  if (stylesheet) {
    const hasMainStyles = () => getComputedStyle(root).getPropertyValue('--dj-home-main-ready').trim() === '1'
    revealAfterHomeStyles(stylesheet, hasMainStyles, reveal, () => boot.setAttribute('data-failed', ''))
  } else {
    reveal()
  }
}

// 模板来自异步的站点配置。已有线索（预览覆盖 / 上次访问记住的模板）时立即渲染外壳；
// 首次访问则等配置返回再渲染，避免先闪一下 classic 外壳。配置加载失败时由首个路由就绪兜底
// （守卫里的加载无论成败都会结束），不会一直停在空白。
const shellReady = ref(hasTemplateHint())
if (!shellReady.value) {
  watch(() => appStore.config, (config) => { if (config) shellReady.value = true }, { immediate: true })
  void useRouter().isReady().catch(() => {}).finally(() => { shellReady.value = true })
}
watch(() => appStore.config?.storefront_template, (value) => rememberTemplate(value), { immediate: true })
</script>
