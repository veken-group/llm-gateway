import { legacyCopyText } from '~/utils/clipboard'

export default defineNuxtPlugin(() => {
  if (typeof navigator === 'undefined') return
  if (typeof navigator.clipboard?.writeText === 'function') return

  try {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText(text: string): Promise<void> {
          if (legacyCopyText(String(text ?? ''))) {
            return Promise.resolve()
          }
          return Promise.reject(new Error('Clipboard copy failed'))
        }
      }
    })
  } catch {
    // Ignore if browser marks navigator.clipboard non-configurable; #v/utils/clipboard handles fallback directly.
  }
})
