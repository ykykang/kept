import { toast } from 'sonner'
import { tr } from '@/lib/i18n'

const bundle = (html: string) => html.match(/\/assets\/index-[\w-]+\.js/)?.[0] ?? ''

/**
 * Deteksi versi baru: bandingkan nama bundle di index.html dengan yang sedang berjalan.
 * Di landing/halaman masuk (tanpa data yang bisa hilang) halaman dimuat ulang sendiri;
 * di dalam aplikasi cukup tampilkan toast agar input yang sedang diisi tidak hilang.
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
    } catch { /* offline: abaikan */ }
  }
  document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') void check() })
  setInterval(() => { if (document.visibilityState === 'visible') void check() }, 120_000)
}
