import { useSyncExternalStore } from 'react'
import { en } from '@/lib/en'

export type Lang = 'id' | 'en'
const KEY = 'kept_lang'

function initial(): Lang {
  try { const v = localStorage.getItem(KEY); if (v === 'id' || v === 'en') return v } catch { /* abaikan */ }
  return 'id'
}

let current: Lang = initial()
const subs = new Set<() => void>()

export const getLang = () => current
export function setLang(l: Lang) {
  if (l === current) return
  current = l
  try { localStorage.setItem(KEY, l) } catch { /* abaikan */ }
  document.documentElement.lang = l
  subs.forEach(f => f())
}
if (typeof document !== 'undefined') document.documentElement.lang = current

/** Locale untuk Intl / toLocale*String. */
export const locale = () => (current === 'en' ? 'en-US' : 'id-ID')

/**
 * Terjemahkan: kunci = teks Indonesia apa adanya. Tanpa entri kamus → teks Indonesia dikembalikan.
 * Variabel: tr('Halo, {name}', { name }) → pakai {nama} di kunci dan kamus.
 */
export function tr(s: string, vars?: Record<string, string | number>): string {
  let out = current === 'en' ? (en[s] ?? s) : s
  const ci = out.indexOf('‖')
  if (ci >= 0) out = out.slice(0, ci) // 'Teks‖konteks' tanpa entri kamus → tampil 'Teks'
  if (vars) for (const k in vars) out = out.split('{' + k + '}').join(String(vars[k]))
  return out
}

/** Hook: komponen dirender ulang saat bahasa berganti. */
export function useT() {
  const l = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, getLang)
  return { t: tr, lang: l }
}
