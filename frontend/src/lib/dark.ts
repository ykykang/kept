import { useSyncExternalStore } from 'react'
import { onGeneralLoaded, prefValue, setPref } from '@/lib/prefs'

/** Theme choice: follow system (default), light, or dark. Stored on the account; localStorage is only a cache so public pages do not flicker. */
export type ThemeMode = 'system' | 'light' | 'dark'
const KEY = 'keuangan_theme'
const mq = () => matchMedia('(prefers-color-scheme: dark)')
const subs = new Set<() => void>()

const valid = (v: unknown): v is ThemeMode => v === 'system' || v === 'light' || v === 'dark'
let mode: ThemeMode = (() => { try { const v = localStorage.getItem(KEY); if (valid(v)) return v } catch { /* ignore */ } return 'system' })()

export const isDark = () => document.documentElement.classList.contains('dark')
const paint = () => {
  document.documentElement.classList.toggle('dark', mode === 'dark' || (mode === 'system' && mq().matches))
  subs.forEach(f => f())
}

function apply(m: ThemeMode) {
  mode = m
  try { localStorage.setItem(KEY, m) } catch { /* ignore */ }
  paint()
}

export const getThemeMode = () => mode
/** Initial (before login): browser cache; without a cache follow the system. */
export function initTheme() {
  paint()
  mq().addEventListener('change', () => { if (mode === 'system') paint() })
}
export function setThemeMode(m: ThemeMode) { apply(m); setPref('general', 'theme', m) }
/** Light <-> dark shortcut (user menu, command palette): picks an explicit mode. */
export const toggleTheme = () => setThemeMode(isDark() ? 'light' : 'dark')

/** Hook: the component re-renders when the mode or effective theme changes. */
export function useTheme() {
  const m = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, getThemeMode)
  const dark = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, isDark)
  return { mode: m, dark, setMode: setThemeMode }
}

// after account settings load, the server's choice replaces the cache
onGeneralLoaded(() => { const v = prefValue<string>('general', 'theme'); if (valid(v)) apply(v) })
