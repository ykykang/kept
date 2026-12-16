import { useSyncExternalStore } from 'react'
import { onGeneralLoaded, prefValue, setPref } from '@/lib/prefs'

/** Pilihan tema: ikut sistem (bawaan), terang, atau gelap. Disimpan di akun; localStorage hanya cache agar halaman publik tidak berkedip. */
export type ThemeMode = 'system' | 'light' | 'dark'
const KEY = 'keuangan_theme'
const mq = () => matchMedia('(prefers-color-scheme: dark)')
const subs = new Set<() => void>()

const valid = (v: unknown): v is ThemeMode => v === 'system' || v === 'light' || v === 'dark'
let mode: ThemeMode = (() => { try { const v = localStorage.getItem(KEY); if (valid(v)) return v } catch { /* abaikan */ } return 'system' })()

export const isDark = () => document.documentElement.classList.contains('dark')
const paint = () => {
  document.documentElement.classList.toggle('dark', mode === 'dark' || (mode === 'system' && mq().matches))
  subs.forEach(f => f())
}

function apply(m: ThemeMode) {
  mode = m
  try { localStorage.setItem(KEY, m) } catch { /* abaikan */ }
  paint()
}

export const getThemeMode = () => mode
/** Awal (sebelum masuk): cache browser; tanpa cache ikut sistem. */
export function initTheme() {
  paint()
  mq().addEventListener('change', () => { if (mode === 'system') paint() })
}
export function setThemeMode(m: ThemeMode) { apply(m); setPref('general', 'theme', m) }
/** Pintasan terang <-> gelap (menu pengguna, palet perintah): memilih mode eksplisit. */
export const toggleTheme = () => setThemeMode(isDark() ? 'light' : 'dark')

/** Hook: komponen dirender ulang saat mode atau tema efektif berubah. */
export function useTheme() {
  const m = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, getThemeMode)
  const dark = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, isDark)
  return { mode: m, dark, setMode: setThemeMode }
}

// setelah pengaturan akun dimuat, pilihan dari server menggantikan cache
onGeneralLoaded(() => { const v = prefValue<string>('general', 'theme'); if (valid(v)) apply(v) })
