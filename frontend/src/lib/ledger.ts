import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { periodEnd, periodStart } from '@/lib/format'
import type { Account, AccountView, Investments, Networth, PeriodSummary, Tx } from '@/lib/types'

export type { AccountView }

/** Filter of the v1 transaction endpoints. Empty values are ignored. */
export interface TxFilter { from?: string; to?: string; account?: string; category?: string; type?: string; q?: string }
export interface TxPage { items: Tx[]; nextCursor?: string }
/** income/expense are in the base currency; count = matches of the filter, total = all of the user's transactions. */
export interface TxSummary { income: number; expense: number; count: number; total: number }

const PAGE = 100
const MAX_PAGE = 200

/** Canonical query string of a filter; also used as the identity of a filter in hooks. */
export function txQuery(f: TxFilter, extra: Record<string, string> = {}): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries({ ...f, ...extra })) if (v) p.set(k, v)
  return p.toString()
}

export const fetchTxPage = (query: string, cursor = '', limit = PAGE) => {
  const p = new URLSearchParams(query)
  p.set('limit', String(limit))
  if (cursor) p.set('cursor', cursor)
  return api<TxPage>('GET', '/api/v1/transactions?' + p)
}
export const fetchTxSummary = (query: string) => api<TxSummary>('GET', '/api/v1/transactions/summary?' + query)

/** Every transaction matching the filter (follows the cursor to the end). For exports. */
export async function fetchAllTx(query: string): Promise<Tx[]> {
  const out: Tx[] = []
  let cursor = ''
  do {
    const page = await fetchTxPage(query, cursor, MAX_PAGE)
    out.push(...page.items)
    cursor = page.nextCursor ?? ''
  } while (cursor)
  return out
}

/**
 * The first page of a transaction listing plus "load more". It refetches whenever the filter
 * (query) or refreshKey changes, and ignores answers that arrive after a newer request started.
 */
export function useTxList(query: string, refreshKey: unknown) {
  // `settled` = the query the items belong to
  const [state, setState] = useState({ items: [] as Tx[], next: '', ready: false, failed: false, settled: '' })
  const [loadingMore, setLoadingMore] = useState(false)
  const latest = useRef(0)

  useEffect(() => {
    const id = ++latest.current
    fetchTxPage(query)
      .then(p => { if (id === latest.current) setState({ items: p.items, next: p.nextCursor ?? '', ready: true, failed: false, settled: query }) })
      .catch(() => { if (id === latest.current) setState(s => ({ ...s, ready: true, failed: true, settled: query })) })
  }, [query, refreshKey])

  const loadMore = useCallback(async () => {
    const id = latest.current
    setLoadingMore(true)
    try {
      const p = await fetchTxPage(query, state.next)
      if (id === latest.current) setState(s => ({ ...s, items: [...s.items, ...p.items], next: p.nextCursor ?? '', ready: true, failed: false }))
    } finally { setLoadingMore(false) }
  }, [query, state.next])

  // the previous items stay in place while a new filter loads, so the UI can dim them instead of blanking
  const refreshing = state.ready && state.settled !== query
  return { items: state.items, ready: state.ready, failed: state.failed, refreshing, hasMore: state.next !== '', loadMore, loadingMore }
}

/** Totals of a filter; null until the first answer. */
export function useTxSummary(query: string, refreshKey: unknown): TxSummary | null {
  const [summary, setSummary] = useState<TxSummary | null>(null)
  const latest = useRef(0)
  useEffect(() => {
    const id = ++latest.current
    fetchTxSummary(query).then(s => { if (id === latest.current) setSummary(s) }).catch(() => { /* keep the previous totals */ })
  }, [query, refreshKey])
  return summary
}

/** The plain account, without the derived fields (what an update request sends back). */
export function toAccount(v: AccountView): Account {
  const { balance, inUse, ...account } = v
  void balance; void inUse
  return account
}

/** The user's accounts with balances from the server; refetches when refreshKey changes. */
export function useAccountViews(refreshKey: unknown) {
  const [state, setState] = useState({ accounts: [] as AccountView[], ready: false, failed: false })
  const latest = useRef(0)
  useEffect(() => {
    const id = ++latest.current
    api<AccountView[]>('GET', '/api/v1/accounts')
      .then(accounts => { if (id === latest.current) setState({ accounts, ready: true, failed: false }) })
      .catch(() => { if (id === latest.current) setState(s => ({ ...s, ready: true, failed: true })) })
  }, [refreshKey])
  return state
}

/** A period with nothing in it; what a screen shows before the server has answered. */
export const emptySummary: PeriodSummary = {
  income: 0, budgetIncome: 0, incomeByType: {}, expense: 0, spentByCategory: {}, expenseByCategory: {}, expenseByDay: {}, largest: [], activeDays: [], count: 0,
}

/**
 * Something the server works out (a summary, net worth, ...). It refetches when path or refreshKey changes and
 * ignores answers that arrive after a newer request started. The previous answer stays in place while the next one
 * loads, so a screen can dim it instead of blanking. data is null until the first answer.
 */
export function useServerData<T>(path: string, refreshKey: unknown) {
  const [state, setState] = useState<{ data: T | null; failed: boolean; settled: string }>({ data: null, failed: false, settled: '' })
  const latest = useRef(0)
  useEffect(() => {
    const id = ++latest.current
    api<T>('GET', path)
      .then(data => { if (id === latest.current) setState({ data, failed: false, settled: path }) })
      .catch(() => { if (id === latest.current) setState(s => ({ ...s, failed: true, settled: path })) })
  }, [path, refreshKey])
  return { data: state.data, ready: state.data !== null, failed: state.failed, refreshing: state.data !== null && state.settled !== path }
}

/** Totals of a period (from/to inclusive, as periodStart/periodEnd give them). top = how many biggest expenses to list. */
export function usePeriodSummary(from: string, to: string, refreshKey: unknown, opts: SummaryOpts = {}) {
  return useServerData<PeriodSummary>(summaryPath(from, to, opts), refreshKey)
}

interface SummaryOpts { account?: string; top?: number }
const summaryPath = (from: string, to: string, opts: SummaryOpts) =>
  '/api/v1/summary?' + txQuery({ from, to, account: opts.account }, opts.top ? { top: String(opts.top) } : {})

/** The same totals, fetched once (for code that is not a component, e.g. the toast after saving). */
export const fetchPeriodSummary = (from: string, to: string, opts: SummaryOpts = {}) => api<PeriodSummary>('GET', summaryPath(from, to, opts))

/** Totals of a budget month (from its first to its last day). The part of the budget that needs them waits for the answer, showing zeros until then. */
export function useMonthSummary(month: string, refreshKey: unknown, opts: SummaryOpts = {}) {
  const r = usePeriodSummary(periodStart(month), periodEnd(month), refreshKey, opts)
  return { ...r, summary: r.data ?? emptySummary }
}

/** The newest transactions of a period (a short preview, not the whole list). */
export function useRecentInPeriod(from: string, to: string, limit: number, refreshKey: unknown) {
  const r = useServerData<TxPage>('/api/v1/transactions?' + txQuery({ from, to }, { limit: String(limit) }), refreshKey)
  return { ...r, items: r.data?.items ?? [] }
}

/** Wealth now and month by month. */
export const useNetworth = (refreshKey: unknown) => useServerData<Networth>('/api/v1/networth', refreshKey)

/** An investments screen with nothing in it; what is shown before the server has answered. */
export const emptyInvestments: Investments = { positions: [], open: [], byAcc: {}, events: [], prices: [], legacyIncome: 0 }

/** Positions, events and prices of the investments screen. */
export const useInvestments = (refreshKey: unknown) => useServerData<Investments>('/api/v1/investments', refreshKey)

/**
 * The newest transactions (up to `count`, fetched in pages), for features that learn from recent history:
 * category suggestions and favourites. Refetches when refreshKey changes. Nothing is fetched while disabled.
 */
export function useRecentTx(count: number, refreshKey: unknown, enabled = true) {
  const [rows, setRows] = useState<Tx[]>([])
  useEffect(() => {
    if (!enabled) return
    let live = true
    ;(async () => {
      const out: Tx[] = []
      let cursor = ''
      while (out.length < count) {
        const page = await fetchTxPage('', cursor, Math.min(MAX_PAGE, count - out.length))
        out.push(...page.items)
        cursor = page.nextCursor ?? ''
        if (!cursor) break
      }
      if (live) setRows(out)
    })().catch(() => { /* suggestions are optional */ })
    return () => { live = false }
  }, [count, refreshKey, enabled])
  return enabled ? rows : []
}
