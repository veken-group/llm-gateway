export default defineNuxtConfig({
  modules: [
    'v-nuxt-ui',
    '@nuxt/ui',
    '@nuxtjs/i18n',
    '@vueuse/nuxt'
  ],
  ssr: false,
  devtools: { enabled: false },
  css: ['~/assets/css/main.css'],
  ui: {
    fonts: false
  },
  compatibilityDate: '2026-11-06',
  runtimeConfig: {
    public: {
      apiBase: '/api/v1'
    }
  },
  i18n: {
    strategy: 'no_prefix',
    locales: [
      { code: 'zh-CN', name: '中文' },
      { code: 'en', name: 'English' }
    ],
    defaultLocale: 'zh-CN'
  },
  vNuxtUI: {
    prefix: 'V',
    features: {
      access: false,
      flow: false,
      code: false,
      excel: false
    }
  },
  nitro: {
    devProxy: {
      '/api/v1': {
        target: 'http://127.0.0.1:8090/api/v1',
        changeOrigin: true
      }
    }
  }
})
