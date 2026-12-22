export default defineNuxtRouteMiddleware(async (to) => {
  if (!import.meta.client) return

  const session = useCloseAiSession()
  const isLoginRoute = to.path === '/login'

  if (!session.authenticated.value) {
    const raw = window.localStorage.getItem('closeai-admin-session')
    if (raw) {
      try {
        await session.loadIdentity()
      } catch {
        session.clear()
      }
    }
  }

  if (!session.authenticated.value && !isLoginRoute) {
    return navigateTo({
      path: '/login',
      query: to.fullPath !== '/' ? { redirect: to.fullPath } : undefined
    })
  }

  if (session.authenticated.value && isLoginRoute) {
    return navigateTo('/')
  }
})
