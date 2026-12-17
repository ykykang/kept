import { toast } from 'sonner'
import { tr } from '@/lib/i18n'

const bundle = (html: string) => html.match(/\/assets\/index-[\w-]+\.js/)?.[0] ?? ''

/**
 * New-version detection: compare the bundle name in index.html with the one running.
 * On the landing/login pages (no data to lose) the page reloads itself;
 * inside the app only show a toast so input being typed is not lost.
 */
export function watchForUpdates() {
  const running = bundle(document.documentElement.innerHTML) || document.querySelector<HTMLScriptElement>('script[src*="/assets/index-"]')?.src.replace(location.origin, '') || ''
  if (!running) return
  let notified = false
  const check = async () => {
    try {
      const res = await fetch('/index.html', { cache: 'no-store' })
      if (!res.ok) return
      const latest = bundle(await res.text())
      if (!latest || latest === running) return
      if (document.getElementById('fitur') || !document.querySelector('[data-slot="sidebar-wrapper"]')) { location.reload(); return }
      if (notified) return
      notified = true
      toast(tr('Versi baru tersedia'), { duration: Infinity, action: { label: tr('Muat ulang'), onClick: () => location.reload() } })
    } catch { /* offline: ignore */ }
  }
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') void check() })
  setInterval(() => { if (document.visibilityState === 'visible') void check() }, 120_000)
}
