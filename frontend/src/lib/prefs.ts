import { useCallback, useEffect, useSyncExternalStore } from 'react'
import { api } from '@/lib/api'
import { setLang, type Lang } from '@/lib/i18n'

/**
 * Pengaturan per pengguna yang disimpan di server, dipisah menurut area (scope):
 * tiap halaman hanya memuat scope miliknya. Server menyimpan; browser hanya cache di memori.
 * Pengguna lama: bila server belum punya scope itu, nilai dari localStorage dipindahkan sekali.
 */

export type Scope = 'general' | 'features' | 'budget' | 'accounts' | 'transactions' | 'dashboard' | 'tour' | 'email'
type Data = Record<string, unknown>

interface Slot { data: Data; loaded: boolean; loading: Promise<void> | null; dirty: Data; timer: ReturnType<typeof setTimeout> | null }

const slots = new Map<Scope, Slot>()
const listeners = new Set<() => void>()
let userId = ''
const emit = () => listeners.forEach(f => f())
const subscribe = (f: () => void) => { listeners.add(f); return () => { listeners.delete(f) } }

const slot = (s: Scope): Slot => {
  let x = slots.get(s)
  if (!x) { x = { data: {}, loaded: false, loading: null, dirty: {}, timer: null }; slots.set(s, x) }
  return x
}

const lsJSON = (k: string): unknown => { try { return JSON.parse(localStorage.getItem(k) ?? 'null') } catch { return null } }
const lsStr = (k: string) => { try { return localStorage.getItem(k) } catch { return null } }
/** Nama lama (Indonesia) -> nama baru (Inggris) untuk kunci fitur dan halaman. */
export const LEGACY_NAMES: Record<string, string> = {'transaksi':'transactions','akun':'accounts','pinjaman':'loans','investasi':'investments','tujuan':'goals','berulang':'recurring','laporan':'reports','setting':'settings','profil':'profile'}
const OLD_VIEWS = ['dashboard', ...Object.keys(LEGACY_NAMES), 'budget']

/** Nilai lama di localStorage, dipakai sekali untuk memindahkan pengaturan ke server. */
const LEGACY: Record<Scope, (uid: string) => Data> = {
  general: uid => {
    const o: Data = {}
    const lang = lsStr('kept_lang'); if (lang === 'id' || lang === 'en') o.lang = lang
    const theme = lsStr('keuangan_theme'); if (theme === 'dark' || theme === 'light') o.theme = theme
    const cd = Number(lsStr(`kept_cycle_day_${uid}`)); if (Number.isInteger(cd) && cd >= 1 && cd <= 28 && cd !== 1) o.cycleDay = cd
    if (lsStr('keuangan_onboarded') === '1') o.onboarded = true
    const seen = lsJSON(`kept_seen_notif_${uid}`); if (Array.isArray(seen) && seen.length) o.notifSeen = seen.slice(-200)
    return o
  },
  features: uid => {
    const o: Data = {}; const raw = lsJSON(`keuangan_features_${uid}`)
    if (raw && typeof raw === 'object') for (const [k, v] of Object.entries(raw)) if (typeof v === 'boolean') o[LEGACY_NAMES[k] ?? k] = v
    return o
  },
  budget: uid => (lsStr(`kept_budget_mode_${uid}`) === 'kategori' ? { mode: 'kategori' } : {}),
  accounts: uid => { const t = lsJSON(`kept_card_theme_${uid}`); return t && typeof t === 'object' && Object.keys(t).length ? { themes: t } : {} },
  transactions: () => { const l = lsJSON('keuangan_last'); return l && typeof l === 'object' && Object.keys(l).length ? { last: l } : {} },
  dashboard: uid => (lsStr(`kept_started_hidden_${uid}`) === '1' ? { startedHidden: true } : {}),
  tour: uid => {
    const o: Data = {}
    if (lsStr(`kept_tour_done_${uid}`)) o.done = true
    const seen: Record<string, boolean> = {}
    for (const v of OLD_VIEWS) if (lsStr(`kept_ptour_${uid}_${v}`)) seen[LEGACY_NAMES[v] ?? v] = true
    if (Object.keys(seen).length) o.seen = seen
    return o
  },
  email: () => {
    const o: Data = {}
    const t = lsJSON('keuangan_inbox_templates'); if (Array.isArray(t)) o.templates = t
    const r = lsJSON('keuangan_inbox_rules'); if (Array.isArray(r)) o.rules = r
    return o
  },
}

/** Dipanggil setelah masuk (userId) atau keluar (''). Menghapus semua cache. */
export function configurePrefs(id: string) {
  for (const x of slots.values()) if (x.timer) clearTimeout(x.timer)
  slots.clear()
  userId = id
  emit()
}

const generalHooks: (() => void)[] = []
/** Daftarkan fungsi yang dijalankan setelah scope general dimuat dari server (mis. menerapkan tema). */
export const onGeneralLoaded = (f: () => void) => { generalHooks.push(f) }

function applyGeneral(d: Data) {
  if (d.lang === 'id' || d.lang === 'en') setLang(d.lang as Lang)
  generalHooks.forEach(f => f())
}

export function loadPrefs(scope: Scope): Promise<void> {
  const x = slot(scope)
  if (!userId) return Promise.resolve()
  if (x.loaded) return Promise.resolve()
  if (x.loading) return x.loading
  const uid = userId
  x.loading = (async () => {
    try {
      const r = await api<{ data: Data; exists: boolean }>('GET', `/api/prefs/${scope}`)
      if (uid !== userId) return
      let data = r.data ?? {}
      if (!r.exists) {
        const legacy = LEGACY[scope](uid)
        if (Object.keys(legacy).length) {
          data = legacy
          api('PUT', `/api/prefs/${scope}`, { data: legacy }).catch(() => { /* dicoba lagi saat dibuka berikutnya */ })
        }
      }
      x.data = { ...data, ...x.dirty }
      x.loaded = true
      if (scope === 'general') applyGeneral(x.data)
    } catch { /* tetap pakai nilai bawaan; dicoba lagi saat komponen dipasang ulang */ }
    finally { x.loading = null; emit() }
  })()
  return x.loading
}

async function flush(scope: Scope) {
  const x = slot(scope)
  if (x.timer) { clearTimeout(x.timer); x.timer = null }
  const send = x.dirty
  if (!userId || Object.keys(send).length === 0) return
  x.dirty = {}
  try { await api('PUT', `/api/prefs/${scope}`, { data: send }) }
  catch { x.dirty = { ...send, ...x.dirty } } // simpan lagi untuk percobaan berikutnya
}

export const flushPrefs = () => { for (const s of slots.keys()) void flush(s) }
if (typeof document !== 'undefined') document.addEventListener('visibilitychange', () => { if (document.visibilityState === 'hidden') flushPrefs() })

export const prefValue = <T,>(scope: Scope, key: string): T | undefined => slot(scope).data[key] as T | undefined

export function setPref(scope: Scope, key: string, value: unknown) {
  if (!userId) return
  const x = slot(scope)
  x.data = value === undefined || value === null ? Object.fromEntries(Object.entries(x.data).filter(([k]) => k !== key)) : { ...x.data, [key]: value }
  x.dirty = { ...x.dirty, [key]: value === undefined ? null : value }
  if (x.timer) clearTimeout(x.timer)
  x.timer = setTimeout(() => { void flush(scope) }, 500)
  emit()
}

const uidSnap = () => userId

/** Satu nilai pengaturan. Mengembalikan [nilai, ubah, siap]; `siap` true setelah scope dimuat dari server. */
export function usePref<T>(scope: Scope, key: string, fallback: T) {
  const uid = useSyncExternalStore(subscribe, uidSnap)
  const raw = useSyncExternalStore(subscribe, () => slot(scope).data[key])
  const ready = useSyncExternalStore(subscribe, () => slot(scope).loaded)
  useEffect(() => { if (uid) void loadPrefs(scope) }, [uid, scope, ready])
  const set = useCallback((v: T) => setPref(scope, key, v), [scope, key])
  return [(raw === undefined ? fallback : raw) as T, set, ready] as const
}

/** Seluruh scope sebagai objek (mis. saklar fitur). */
export function usePrefScope(scope: Scope) {
  const uid = useSyncExternalStore(subscribe, uidSnap)
  const data = useSyncExternalStore(subscribe, () => slot(scope).data)
  const ready = useSyncExternalStore(subscribe, () => slot(scope).loaded)
  useEffect(() => { if (uid) void loadPrefs(scope) }, [uid, scope, ready])
  const set = useCallback((k: string, v: unknown) => setPref(scope, k, v), [scope])
  return [data, set, ready] as const
}

/** Ganti bahasa: tampilan langsung berubah, lalu disimpan ke akun. */
export function setLangSynced(l: Lang) { setLang(l); setPref('general', 'lang', l) }
