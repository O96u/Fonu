// For a dialog or drawer, keep the fallback textarea inside its focus trap.
// A resolved write/execCommand result acknowledges the browser's operation;
// it cannot guarantee that a hosting WebView exposes it to the OS clipboard.
export async function copyToClipboard(text: string, container?: HTMLElement | null): Promise<boolean> {
  if (!text) return false
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Clipboard permission or secure-context restriction.
    }
  }
  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null
  const root = container || active?.closest<HTMLElement>('[role="dialog"], .n-drawer, .n-modal') || document.body
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.readOnly = true
  textarea.setAttribute('aria-label', '复制文本')
  Object.assign(textarea.style, { position: 'fixed', left: '0', top: '0', width: '1px', height: '1px', opacity: '0', pointerEvents: 'none', fontSize: '16px' })
  try {
    root.appendChild(textarea)
    textarea.focus({ preventScroll: true })
    textarea.select()
    textarea.setSelectionRange(0, text.length)
    if (document.activeElement !== textarea || textarea.selectionEnd - textarea.selectionStart !== text.length) return false
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    textarea.remove()
    if (active?.isConnected) active.focus({ preventScroll: true })
  }
}
