// Memory-only short-lived Step-Up Authentication state (never persisted to storage).
let tickTimer: ReturnType<typeof setInterval> | null = null

export function useStepUpAuth() {
  const api = useGatewayApi()
  const token = useState<string>('llm-gateway-step-up-token', () => '')
  const expiresAtMs = useState<number>('llm-gateway-step-up-expires-ms', () => 0)
  const nowMs = useState<number>('llm-gateway-step-up-now-ms', () => Date.now())

  function stopTicker() {
    if (tickTimer) {
      clearInterval(tickTimer)
      tickTimer = null
    }
  }

  function clearLocal() {
    token.value = ''
    expiresAtMs.value = 0
    stopTicker()
  }

  function ensureTicker() {
    if (!import.meta.client || tickTimer) return
    tickTimer = setInterval(() => {
      nowMs.value = Date.now()
      if (!token.value || expiresAtMs.value <= nowMs.value) {
        clearLocal()
      }
    }, 1000)
  }

  const remainingSeconds = computed(() => {
    if (!token.value || !expiresAtMs.value) return 0
    return Math.max(0, Math.floor((expiresAtMs.value - nowMs.value) / 1000))
  })

  const isUnlocked = computed(() => Boolean(token.value) && remainingSeconds.value > 0)

  const formattedRemaining = computed(() => {
    const s = remainingSeconds.value
    const mm = String(Math.floor(s / 60)).padStart(2, '0')
    const ss = String(s % 60).padStart(2, '0')
    return `${mm}:${ss}`
  })

  async function verify(password: string): Promise<string> {
    const res = await api.verifyStepUp(password, 'key_reveal')
    const parsedExp = Date.parse(res.expiresAt)
    const fallbackExp = Date.now() + (res.ttlSeconds || 120) * 1000
    token.value = res.stepUpToken
    nowMs.value = Date.now()
    expiresAtMs.value = Number.isFinite(parsedExp) ? parsedExp : fallbackExp
    ensureTicker()
    return res.stepUpToken
  }

  async function lock(): Promise<void> {
    const hadToken = Boolean(token.value)
    clearLocal()
    if (hadToken) {
      try {
        await api.revokeStepUp()
      } catch {
        // Local memory is already cleared; ignore network errors on best-effort revoke.
      }
    }
  }

  // Clear step-up session automatically when admin signs out.
  watch(() => api.session.authenticated.value, (authenticated) => {
    if (!authenticated) {
      clearLocal()
    }
  })

  return {
    token: readonly(token),
    isUnlocked,
    remainingSeconds,
    formattedRemaining,
    verify,
    lock,
    clearLocal
  }
}
