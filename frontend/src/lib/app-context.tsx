import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { api, ApiError, setUnauthorizedHandler } from '@/lib/api'
import { tr } from '@/lib/i18n'
import { useCycleDay } from '@/lib/cycle'
import { currentPeriod, setCurrency, setFx, setMasked, today } from '@/lib/format'
import { multiCurrency } from '@/lib/calc'
import { resolveFeatures, type ExplicitFeatures, type FeatureKey, type FeatureMap } from '@/lib/features'
import { LEGACY_NAMES, configurePrefs, loadPrefs, usePref, usePrefScope } from '@/lib/prefs'
import type { AppState, Tx, User, View, Recurring } from '@/lib/types'

export interface TxFormOpts {
  /** id transaksi (atau template berulang jika rec) yang diedit; kosong = baru */
  id?: string
  /** true = form untuk template transaksi berulang */
  rec?: boolean
  /** nilai awal untuk transaksi baru, mis. {type:'transfer', to: accId} */
  preset?: Partial<Tx & Recurring>
}

type Status = 'loading' | 'anon' | 'authed' | 'error'

interface Ctx {
  status: Status
  authMessage: string
  errorMessage: string
  user: User | null
  S: AppState
  month: string
  setMonth: (m: string) => void
  /** tanggal mulai periode bulanan (1 = kalender) */
  cycle: number
  setCycle: (d: number) => void
  view: View
  setView: (v: View) => void
  txForm: TxFormOpts | null
  openTxForm: (o?: TxFormOpts) => void
  closeTxForm: () => void
  /** Ambil ulang state dari server. */
  reload: () => Promise<void>
  /** Jalankan mutasi API, lalu reload. Error ditampilkan sebagai toast. Return true jika sukses. */
  mutate: (fn: () => Promise<unknown>, okMsg?: string) => Promise<boolean>
  /** Dipanggil setelah login/register sukses. */
  onAuthed: (u: User) => Promise<void>
  logout: () => Promise<void>
  retry: () => void
  /** palet perintah ⌘K */
  paletteOpen: boolean
  setPaletteOpen: (o: boolean) => void
  /** perbarui data user (mis. setelah verifikasi email) */
  refreshUser: () => Promise<void>
  /** fitur opsional (default + pilihan manual) */
  features: FeatureMap
  /** mode privasi: nominal disembunyikan */
  hideAmounts: boolean
  setHideAmounts: (v: boolean) => void
  setFeature: (k: FeatureKey, v: boolean) => void
}

export const emptyState: AppState = {
  accounts: [], tx: [], recurring: [], buckets: [], categories: [], incomeTypes: [], budgetBase: {}, goals: [], snapshots: [], loans: [], invEvents: [], invPrices: [],
  currency: 'IDR', fx: {}, fxManual: [], fxUpdated: '',
}

const AppCtx = createContext<Ctx>(null as unknown as Ctx)
export const useApp = () => useContext(AppCtx)

const VIEWS: View[] = ['dashboard', 'transactions', 'accounts', 'loans', 'investments', 'budget', 'goals', 'recurring', 'reports', 'settings', 'profile']
function viewFromHash(): View {
  const raw = location.hash.replace(/^#\/?/, '')
  const v = (LEGACY_NAMES[raw] ?? raw) as View // tautan lama (#/transaksi) tetap jalan
  return VIEWS.includes(v) ? v : 'dashboard'
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<Status>('loading')
  const [authMessage, setAuthMessage] = useState('')
  const [errorMessage, setErrorMessage] = useState('')
  const [user, setUser] = useState<User | null>(null)
  const [S, setS] = useState<AppState>(emptyState)
  const [month, setMonth] = useState(today().slice(0, 7))
  const [cycle, setCycle] = useCycleDay(user?.id)
  setCurrency(S.currency) // dibaca fmt/convert di seluruh aplikasi; idempoten
  setFx(S.fx)
  useEffect(() => { setMonth(currentPeriod()) }, [cycle])
  const [view, setViewState] = useState<View>(viewFromHash)
  const setView = useCallback((v: View) => {
    setViewState(v)
    const h = v === 'dashboard' ? '' : '#/' + v
    if (location.hash !== h) history.pushState(null, '', location.pathname + location.search + h)
  }, [])
  useEffect(() => {
    const on = () => setViewState(viewFromHash())
    window.addEventListener('popstate', on)
    window.addEventListener('hashchange', on)
    return () => { window.removeEventListener('popstate', on); window.removeEventListener('hashchange', on) }
  }, [])
  const [txForm, setTxForm] = useState<TxFormOpts | null>(null)
  const [paletteOpen, setPaletteOpen] = useState(false)
  useEffect(() => { setTxForm(null) }, [view])
  const [hideAmounts, setHideAmounts] = usePref<boolean>('general', 'hideAmounts', false)
  setMasked(hideAmounts) // dibaca fmt di seluruh aplikasi; idempoten
  const [featData, setFeatData] = usePrefScope('features')
  const explicit = useMemo<ExplicitFeatures>(() => {
    const o: ExplicitFeatures = {}
    for (const k of ['budget', 'goals', 'loans', 'investments', 'recurring', 'reports'] as const) if (typeof featData[k] === 'boolean') o[k] = featData[k] as boolean
    return o
  }, [featData])
  const features = useMemo(() => resolveFeatures(S, explicit), [S, explicit])
  const setFeature = useCallback((k: FeatureKey, v: boolean) => setFeatData(k, v), [setFeatData])

  const toAnon = useCallback((msg = '') => {
    configurePrefs(''); setUser(null); setS(emptyState); setTxForm(null); setView('dashboard'); setAuthMessage(msg); setStatus('anon')
  }, [])

  useEffect(() => { setUnauthorizedHandler(() => toAnon('Sesi berakhir, silakan masuk lagi')) }, [toAnon])

  const reload = useCallback(async () => {
    const s = await api<AppState>('GET', '/api/state')
    setS({ ...emptyState, ...s, budgetBase: s.budgetBase ?? {}, goals: s.goals ?? [], snapshots: s.snapshots ?? [], loans: s.loans ?? [] })
  }, [])

  // pengaturan kerangka dimuat sebelum tampil (menu, awal bulan, bahasa); sisanya dimuat per halaman
  const startPrefs = useCallback(async (id: string) => {
    configurePrefs(id)
    await Promise.all((['general', 'features', 'budget'] as const).map(loadPrefs))
    void loadPrefs('transactions')
  }, [])

  const boot = useCallback(async () => {
    setStatus('loading')
    try {
      const me = await api<{ user: User }>('GET', '/api/auth/me')
      setUser(me.user)
      await startPrefs(me.user.id)
      await reload()
      setStatus('authed')
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) toAnon()
      else { setErrorMessage(e instanceof Error ? e.message : 'Gagal memuat'); setStatus('error') }
    }
  }, [reload, toAnon, startPrefs])

  useEffect(() => { boot() }, [boot])

  // Kurs diperbarui otomatis sekali per sesi bila ada akun valas dan kurs belum hari ini
  const fxTried = useRef(false)
  useEffect(() => {
    if (status !== 'authed' || fxTried.current || !multiCurrency(S) || S.fxUpdated >= today()) return
    fxTried.current = true
    api('POST', '/api/fx/refresh').then(reload).catch(() => { /* kurs cadangan tetap dipakai */ })
  }, [status, S, reload])

  const mutate = useCallback(async (fn: () => Promise<unknown>, okMsg?: string) => {
    try {
      await fn()
      await reload()
      if (okMsg) toast.success(okMsg)
      return true
    } catch (e) {
      if (!(e instanceof ApiError && e.expired)) toast.error(e instanceof Error ? e.message : tr('Terjadi kesalahan'))
      try { await reload() } catch { /* abaikan */ }
      return false
    }
  }, [reload])

  const onAuthed = useCallback(async (u: User) => {
    setUser(u)
    await startPrefs(u.id)
    await reload()
    setAuthMessage('')
    setStatus('authed')
  }, [reload, startPrefs])

  const logout = useCallback(async () => {
    try { await api('POST', '/api/auth/logout') } catch { /* tetap keluar */ }
    toAnon()
  }, [toAnon])

  const value = useMemo<Ctx>(() => ({
    status, authMessage, errorMessage, user, S, month, setMonth, cycle, setCycle, view, setView,
    txForm, openTxForm: (o = {}) => setTxForm(o), closeTxForm: () => setTxForm(null),
    reload, mutate, onAuthed, logout, retry: boot, paletteOpen, setPaletteOpen,
    features, setFeature, hideAmounts, setHideAmounts,
    refreshUser: async () => { try { const me = await api<{ user: User }>('GET', '/api/auth/me'); setUser(me.user) } catch { /* abaikan */ } },
  }), [status, paletteOpen, features, setFeature, hideAmounts, setHideAmounts, authMessage, errorMessage, user, S, month, cycle, view, txForm, reload, mutate, onAuthed, logout, boot])

  return <AppCtx.Provider value={value}>{children}</AppCtx.Provider>
}
