import type { Account, AccType, AppState, Freq, Recurring, Tx } from './types'
import { addDays, addMonths, baseCur, convert, periodOf } from './format'
import { tr } from './i18n'

export const ACC_TYPES: Record<AccType, { label: string; group: 'cash' | 'invest' }> = {
  bank: { label: 'Bank', group: 'cash' },
  cash: { label: 'Cash', group: 'cash' },
  ewallet: { label: 'E-Wallet', group: 'cash' },
  investment: { label: 'Sekuritas (RDN)', group: 'invest' },
}
export const GROUPS = { cash: 'Kas & Bank', invest: 'Investasi' } as const
export const FREQS: Record<Freq, string> = { daily: 'Harian', weekly: 'Mingguan', monthly: 'Bulanan', yearly: 'Tahunan' }

export type Balances = Record<string, number>

/** Account currency (IDR when the account is not found). */
export const accCur = (S: AppState, id: string) => S.accounts.find(a => a.id === id)?.currency || 'IDR'
const curMaps = new WeakMap<Account[], Map<string, string>>()
const curMap = (S: AppState) => {
  let m = curMaps.get(S.accounts)
  if (!m) { m = new Map(S.accounts.map(a => [a.id, a.currency || 'IDR'])); curMaps.set(S.accounts, m) }
  return m
}
/** Transaction amount in the base currency (amount is stored in its account's currency). */
export const bamt = (S: AppState, t: Pick<Tx, 'acc' | 'amount'>) => convert(t.amount, curMap(S).get(t.acc) || 'IDR')
/** Amount received by a transfer's destination account. */
export const recvOf = (t: Pick<Tx, 'amount' | 'toAmount'>) => t.toAmount > 0 ? t.toAmount : t.amount
/** Is there an account in a currency other than the base currency? */
export const multiCurrency = (S: AppState) => S.accounts.some(a => (a.currency || 'IDR') !== baseCur())

/** Balance per account: opening balance + all transactions. For investment accounts this is the RDN cash balance (excluding stocks). */
export function balances(S: AppState): Balances {
  const b: Balances = {}
  S.accounts.forEach(a => { b[a.id] = +a.opening || 0 })
  S.tx.forEach(t => {
    if (t.type === 'income') { if (t.acc in b) b[t.acc] += t.amount }
    else if (t.type === 'expense') { if (t.acc in b) b[t.acc] -= t.amount }
    else { if (t.acc in b) b[t.acc] -= t.amount; if (t.to in b) b[t.to] += recvOf(t) }
  })
  return b
}

export const val = (a: Account, b: Balances) => b[a.id]

export const loanOutstanding = (l: { amount: number; paid: number }) => Math.max(l.amount - l.paid, 0)
/** Remaining receivables (lent) and remaining debts (borrowed) not yet settled. */
export function loanTotals(S: AppState) {
  let lent = 0, borrowed = 0
  S.loans.forEach(l => { if (l.dir === 'lent') lent += loanOutstanding(l); else borrowed += loanOutstanding(l) })
  return { lent, borrowed }
}

export function totals(S: AppState) {
  const b = balances(S)
  const r = { cash: 0, invest: 0, recv: 0, total: 0 }
  const pf = portfolio(S)
  S.accounts.forEach(a => { const v = convert(val(a, b) + (pf.byAcc[a.id]?.value ?? 0), a.currency || 'IDR'); r[ACC_TYPES[a.type].group] += v; r.total += v })
  const { lent, borrowed } = loanTotals(S)
  r.recv += lent - borrowed; r.total += lent - borrowed
  return r
}

export const inMonth = (date: string, m: string) => periodOf(date) === m
/** Balance adjustment transactions do not count as income/expense. */
export const ADJUST = 'Penyesuaian'
/** Loan itype: money in/out from debts and receivables, not income/expense. */
export const LOAN_TYPE = 'Pinjaman'
/** Buying/selling stocks moves money into the portfolio, not an expense/income. */
export const TRADE_TYPES = ['Beli saham', 'Jual saham']
export const isAdjust = (t: { itype: string }) => t.itype === ADJUST || t.itype === LOAN_TYPE || TRADE_TYPES.includes(t.itype)
export const monthIncome = (S: AppState, m: string) =>
  S.tx.filter(t => t.type === 'income' && !isAdjust(t) && inMonth(t.date, m)).reduce((s, t) => s + bamt(S, t), 0)
/** Income for the budget base: dividends are not counted (investment returns, not salary). */
export const budgetIncome = (S: AppState, m: string) =>
  S.tx.filter(t => t.type === 'income' && !isAdjust(t) && inMonth(t.date, m) && t.itype.trim().toLowerCase() !== 'dividen').reduce((s, t) => s + bamt(S, t), 0)
export const monthExpense = (S: AppState, m: string) =>
  S.tx.filter(t => t.type === 'expense' && !isAdjust(t) && inMonth(t.date, m)).reduce((s, t) => s + bamt(S, t), 0)

/** Usage per category; transfers with a category (e.g. depositing an investment into a Goal) are counted. */
export function spendByCat(S: AppState, m: string): Record<string, number> {
  const r: Record<string, number> = {}
  S.tx.forEach(t => {
    if (inMonth(t.date, m) && !isAdjust(t) && (t.type === 'expense' || t.type === 'transfer') && t.cat) r[t.cat] = (r[t.cat] || 0) + bamt(S, t)
  })
  return r
}

export function budgetCalc(S: AppState, month: string) {
  const manual = S.budgetBase[month] > 0
  const base = manual ? S.budgetBase[month] : budgetIncome(S, month)
  const sp = spendByCat(S, month)
  const rows = S.buckets.map(bk => {
    const cats = S.categories.filter(c => c.bucket === bk.id)
    const spent = cats.reduce((s, c) => s + (sp[c.id] || 0), 0)
    const alloc = (base * bk.pct) / 100
    return { bk, cats, spent, alloc, left: alloc - spent }
  })
  return { base, manual, rows, sp }
}

/** Per-category budget: only categories with a limit; the rest are counted as "no limit". */
export function categoryBudget(S: AppState, month: string) {
  const sp = spendByCat(S, month)
  const all = S.categories.map(c => ({ c, spent: sp[c.id] || 0, limit: c.limit || 0 }))
  const rows = all.filter(r => r.limit > 0)
    .map(r => ({ ...r, left: r.limit - r.spent, pct: (r.spent / r.limit) * 100 }))
    .sort((a, b) => b.pct - a.pct)
  const free = all.filter(r => !(r.limit > 0)).sort((a, b) => b.spent - a.spent)
  return {
    rows, free,
    totalLimit: rows.reduce((s, r) => s + r.limit, 0),
    totalSpent: rows.reduce((s, r) => s + r.spent, 0),
    freeSpent: free.reduce((s, r) => s + r.spent, 0),
  }
}

export const accName = (S: AppState, id: string) => S.accounts.find(a => a.id === id)?.name ?? tr('(dihapus)')
export const catOf = (S: AppState, id: string) => S.categories.find(c => c.id === id)

/** Next date for a recurring transaction (the server uses the same logic). */
export function advance(r: Pick<Recurring, 'freq' | 'next' | 'day'>): string {
  if (r.freq === 'daily') return addDays(r.next, 1)
  if (r.freq === 'weekly') return addDays(r.next, 7)
  if (r.freq === 'yearly') return addMonths(r.next, 12, r.day)
  return addMonths(r.next, 1, r.day)
}

export const uid = () => Math.random().toString(36).slice(2, 10)

/** One stock position at one broker. */
export interface Position {
  acc: string; ticker: string
  /** shares held */ qty: number
  /** cost of the position still held */ cost: number; avg: number
  /** last price (null = not entered, value is computed from cost) */ price: number | null; priceDate: string | null
  value: number; pl: number; plPct: number
  div: number; divYear: number; realized: number
}

/** Compute positions from buy/sell records (moving-average cost) and the last price. */
export function portfolio(S: AppState) {
  const prices: Record<string, { price: number; date: string }> = {}
  S.invPrices.forEach(p => { prices[p.ticker] = { price: p.price, date: p.date } })
  const year = String(new Date().getFullYear())
  const map = new Map<string, Position>()
  const get = (acc: string, ticker: string) => {
    const k = acc + '\0' + ticker
    let p = map.get(k)
    if (!p) { p = { acc, ticker, qty: 0, cost: 0, avg: 0, price: null, priceDate: null, value: 0, pl: 0, plPct: 0, div: 0, divYear: 0, realized: 0 }; map.set(k, p) }
    return p
  }
  S.invEvents.forEach(e => {
    const p = get(e.acc, e.ticker)
    if (e.kind === 'buy') { p.qty += e.qty; p.cost += e.amount }
    else if (e.kind === 'sell') {
      const avg = p.qty > 0 ? p.cost / p.qty : 0
      p.realized += e.amount - avg * e.qty
      p.qty -= e.qty; p.cost -= avg * e.qty
      if (p.qty < 1e-9) { p.qty = 0; p.cost = 0 }
    } else { p.div += e.amount; if (e.date.startsWith(year)) p.divYear += e.amount }
  })
  const positions = [...map.values()]
  const byAcc: Record<string, { value: number; cost: number; pl: number }> = {}
  positions.forEach(p => {
    const pr = prices[p.ticker]
    p.price = pr?.price ?? null; p.priceDate = pr?.date ?? null
    p.avg = p.qty > 0 ? p.cost / p.qty : 0
    p.value = p.qty > 0 ? (p.price != null ? p.price * p.qty : p.cost) : 0
    p.pl = p.value - p.cost
    p.plPct = p.cost > 0 ? (p.pl / p.cost) * 100 : 0
    const t = (byAcc[p.acc] ??= { value: 0, cost: 0, pl: 0 })
    t.value += p.value; t.cost += p.cost; t.pl += p.pl
  })
  const open = positions.filter(p => p.qty > 0).sort((a, b) => b.value - a.value)
  return { positions, open, byAcc }
}

/** Number of shares per 1 lot on the Indonesian exchange. */
export const LOT = 100
