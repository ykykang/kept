import { useSyncExternalStore } from 'react'
import { en } from '@/lib/en'

export type Lang = 'id' | 'en'
const KEY = 'kept_lang'

function initial(): Lang {
  try { const v = localStorage.getItem(KEY); if (v === 'id' || v === 'en') return v } catch { /* ignore */ }
  return 'id'
}

let current: Lang = initial()
const subs = new Set<() => void>()

export const getLang = () => current
export function setLang(l: Lang) {
  if (l === current) return
  current = l
  try { localStorage.setItem(KEY, l) } catch { /* ignore */ }
  document.documentElement.lang = l
  subs.forEach(f => f())
}
if (typeof document !== 'undefined') document.documentElement.lang = current

/** Locale for Intl / toLocale*String. */
export const locale = () => (current === 'en' ? 'en-US' : 'id-ID')

/**
 * Translate: key = the Indonesian text as-is. Without a dictionary entry → the Indonesian text is returned.
 * Variables: tr('Halo, {name}', { name }) → use {name} in the key and dictionary.
 */
export function tr(s: string, vars?: Record<string, string | number>): string {
  let out = current === 'en' ? (en[s] ?? s) : s
  const ci = out.indexOf('‖')
  if (ci >= 0) out = out.slice(0, ci) // 'Text‖context' without a dictionary entry → shows 'Text'
  if (vars) for (const k in vars) out = out.split('{' + k + '}').join(String(vars[k]))
  return out
}

/** Hook: the component re-renders when the language changes. */
export function useT() {
  const l = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, getLang)
  return { t: tr, lang: l }
}
