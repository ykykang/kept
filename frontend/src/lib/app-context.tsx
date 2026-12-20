import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { api, ApiError, setUnauthorizedHandler } from '@/lib/api'
import { tr } from '@/lib/i18n'
import { useCycleDay } from '@/lib/cycle'
import { currentPeriod, setCurrency, setFx, setMasked, today } from '@/lib/format'
import { multiCurrency } from '@/lib/calc'
import { resolveFeatures, type ExplicitFeatures, type FeatureKey, type FeatureMap } from '@/lib/features'
import { LEGACY_NAMES, configurePrefs, loadPrefs, usePref, usePrefScope } from '@/lib/prefs'
import { useRecentTx } from '@/lib/ledger'
import type { AppState, Tx, User, View, Recurring } from '@/lib/types'

export interface TxFormOpts {
  /** id of the transaction (or recurring template if rec) being edited; empty = new */
  id?: string
  /** true = form for a recurring transaction template */
  rec?: boolean
  /** initial values for a new transaction, e.g. {type:'transfer', to: accId} */
  preset?: Partial<Tx & Recurring>
  /** the transaction being edited, when the caller already has it (saves fetching it by id) */
  tx?: Tx
}

type Status = 'loading' | 'anon' | 'authed' | 'error'

interface Ctx {
  status: Status
  authMessage: string
  errorMessage: string
  user: User | null
  S: AppState
  /** the newest transactions (the last few hundred): what suggestions and favourites are learned from */
  recent: Tx[]
  month: string
  setMonth: (m: string) => void
  /** start day of the monthly period (1 = calendar) */
  cycle: number
  setCycle: (d: number) => void
  view: View
  setView: (v: View) => void
  txForm: TxFormOpts | null
  openTxForm: (o?: TxFormOpts) => void
  closeTxForm: () => void
  /** Re-fetch state from the server. */
  reload: () => Promise<void>
  /** Run an API mutation, then reload. Errors are shown as a toast. Returns true on success. */
  mutate: (fn: () => Promise<unknown>, okMsg?: string) => Promise<boolean>
  /** Called after a successful login/register. */
  onAuthed: (u: User) => Promise<void>
  logout: () => Promise<void>
  retry: () => void
  /** command palette ⌘K */
  paletteOpen: boolean
  setPaletteOpen: (o: boolean) => void
  /** update user data (e.g. after email verification) */
  refreshUser: () => Promise<void>
  /** optional features (default + manual choice) */
  features: FeatureMap
  /** privacy mode: amounts are hidden */
  hideAmounts: boolean
  setHideAmounts: (v: boolean) => void
  setFeature: (k: FeatureKey, v: boolean) => void
}

export const emptyState: AppState = {
  accounts: [], recurring: [], buckets: [], categories: [], incomeTypes: [], budgetBase: {}, goals: [], loans: [], transactionCount: 0,
  currency: 'IDR', fx: {}, fxManual: [], fxUpdated: '',
}

/** How many of the newest transactions suggestions and favourites look at. */
const RECENT = 300

const AppCtx = createContext<Ctx>(null as unknown as Ctx)
export const useApp = () => useContext(AppCtx)

const VIEWS: View[] = ['dashboard', 'transactions', 'accounts', 'loans', 'investments', 'budget', 'goals', 'recurring', 'reports', 'settings', 'profile']
function viewFromHash(): View {
  const raw = location.hash.replace(/^#\/?/, '')
  const v = (LEGACY_NAMES[raw] ?? raw) as View // old links (#/transaksi) keep working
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
  setCurrency(S.currency) // read by fmt/convert across the app; idempotent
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
  const recent = useRecentTx(RECENT, S, status === 'authed')
  const [paletteOpen, setPaletteOpen] = useState(false)
  useEffect(() => { setTxForm(null) }, [view])
  const [hideAmounts, setHideAmounts] = usePref<boolean>('general', 'hideAmounts', false)
  setMasked(hideAmounts) // read by fmt across the app; idempotent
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
    setS({ ...emptyState, ...await api<AppState>('GET', '/api/v1/bootstrap') })
  }, [])

  // shell settings are loaded before display (menu, start of month, language); the rest load per page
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

  // Rates refresh automatically once per session when there is a foreign-currency account and rates are not from today
  const fxTried = useRef(false)
  useEffect(() => {
    if (status !== 'authed' || fxTried.current || !multiCurrency(S) || S.fxUpdated >= today()) return
    fxTried.current = true
    api('POST', '/api/fx/refresh').then(reload).catch(() => { /* fallback rates stay in use */ })
  }, [status, S, reload])

  const mutate = useCallback(async (fn: () => Promise<unknown>, okMsg?: string) => {
    try {
      await fn()
      await reload()
      if (okMsg) toast.success(okMsg)
      return true
    } catch (e) {
      if (!(e instanceof ApiError && e.expired)) toast.error(e instanceof Error ? e.message : tr('Terjadi kesalahan'))
      try { await reload() } catch { /* ignore */ }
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
    try { await api('POST', '/api/auth/logout') } catch { /* stay logged out */ }
    toAnon()
  }, [toAnon])

  const value = useMemo<Ctx>(() => ({
    status, authMessage, errorMessage, user, S, recent, month, setMonth, cycle, setCycle, view, setView,
    txForm, openTxForm: (o = {}) => setTxForm(o), closeTxForm: () => setTxForm(null),
    reload, mutate, onAuthed, logout, retry: boot, paletteOpen, setPaletteOpen,
    features, setFeature, hideAmounts, setHideAmounts,
    refreshUser: async () => { try { const me = await api<{ user: User }>('GET', '/api/auth/me'); setUser(me.user) } catch { /* ignore */ } },
  }), [status, paletteOpen, features, setFeature, hideAmounts, setHideAmounts, authMessage, errorMessage, user, S, recent, month, cycle, view, txForm, reload, mutate, onAuthed, logout, boot])

  return <AppCtx.Provider value={value}>{children}</AppCtx.Provider>
}
