export interface ToastLike {
  add: (options: Record<string, unknown>) => unknown
}

function execCommandCopy(text: string, container: HTMLElement): boolean {
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', '')
  textarea.setAttribute('aria-hidden', 'true')
  textarea.tabIndex = -1
  textarea.style.position = 'fixed'
  textarea.style.top = '0'
  textarea.style.left = '0'
  textarea.style.width = '2px'
  textarea.style.height = '2px'
  textarea.style.padding = '0'
  textarea.style.border = '0'
  textarea.style.outline = 'none'
  textarea.style.boxShadow = 'none'
  textarea.style.background = 'transparent'
  textarea.style.opacity = '0'
  textarea.style.fontSize = '16px'
  textarea.style.pointerEvents = 'none'

  const activeElement = document.activeElement instanceof HTMLElement ? document.activeElement : null
  const selection = document.getSelection()
  const savedRanges: Range[] = []
  if (selection) {
    for (let i = 0; i < selection.rangeCount; i++) {
      savedRanges.push(selection.getRangeAt(i).cloneRange())
    }
  }

  container.appendChild(textarea)
  try {
    textarea.focus({ preventScroll: true })
    textarea.select()
    textarea.setSelectionRange(0, text.length)
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    textarea.remove()
    if (selection) {
      selection.removeAllRanges()
      for (const range of savedRanges) {
        try {
          selection.addRange(range)
        } catch {
          // Ignore detached ranges
        }
      }
    }
    if (activeElement && activeElement.isConnected) {
      try {
        activeElement.focus({ preventScroll: true })
      } catch {
        // Ignore focus restoration errors
      }
    }
  }
}

/**
 * Synchronous clipboard fallback that works on non-HTTPS origins (e.g. http://<ip>:18080)
 * and inside focus-trapped modals/slideovers (Reka UI / Nuxt UI Dialog).
 */
export function legacyCopyText(value: string): boolean {
  if (typeof document === 'undefined' || !document.body) return false
  const activeEl = document.activeElement instanceof HTMLElement ? document.activeElement : null
  const dialogContainer = activeEl?.closest<HTMLElement>('[role="dialog"], dialog')
  if (dialogContainer && dialogContainer.isConnected) {
    if (execCommandCopy(value, dialogContainer)) return true
  }
  return execCommandCopy(value, document.body)
}

export async function writeClipboardText(value: string): Promise<boolean> {
  const text = String(value ?? '')
  if (!text) return false

  if (globalThis.isSecureContext && typeof globalThis.navigator?.clipboard?.writeText === 'function') {
    try {
      await globalThis.navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall back to execCommand when Clipboard API fails (e.g. iframe or permission denial)
    }
  }

  return legacyCopyText(text)
}

export async function copyTextWithToast(
  value: string,
  toast: ToastLike,
  messages: {
    success: string
    error: string
    icon?: string
  }
): Promise<boolean> {
  const ok = await writeClipboardText(value)
  if (ok) {
    toast.add({
      title: messages.success,
      color: 'success',
      ...(messages.icon ? { icon: messages.icon } : {})
    })
  } else {
    toast.add({
      title: messages.error,
      color: 'error'
    })
  }
  return ok
}
