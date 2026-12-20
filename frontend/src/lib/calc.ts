import type { Account, AccType, AppState, Freq, PeriodSummary, Position, Recurring, Tx } from './types'
import { addDays, addMonths, baseCur, convert, periodOf } from './format'
import { tr } from './i18n'

export const ACC_TYPES: Record<AccType, { label: string; group: 'cash' | 'invest' }> = {
  bank: { label: 'Bank', group: 'cash' },
  cash: { label: 'Cash', group: 'cash' },
  ewallet: { label: 'E-Wallet', group: 'cash' },
  investment: { label: 'Sekuritas (RDN)', group: 'invest' },
}
export type { Position }
export const GROUPS = { cash: 'Kas & Bank', invest: 'Investasi' } as const

/** Accounts split by parent group (Kas & Bank, Investasi), in display order; empty groups are dropped. */
export function groupAccounts<T extends { type: AccType }>(accounts: T[]): { group: keyof typeof GROUPS; label: string; accounts: T[] }[] {
  return (Object.keys(GROUPS) as (keyof typeof GROUPS)[])
    .map(group => ({ group, label: GROUPS[group], accounts: accounts.filter(a => ACC_TYPES[a.type].group === group) }))
    .filter(g => g.accounts.length > 0)
}

/** Select groups for an account dropdown: one group per parent, option value from `value` (id by default). */
export function accountSelectGroups(accounts: Account[], value: (a: Account) => string = a => a.id) {
  return groupAccounts(accounts).map(g => ({ label: g.label, options: g.accounts.map(a => ({ value: value(a), label: a.name })) }))
}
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

/** Balance per account, as the server reports it (opening balance + all transactions). For investment accounts this is the RDN cash balance (excluding stocks). */
export function balances(S: AppState): Balances {
  const b: Balances = {}
  S.accounts.forEach(a => { b[a.id] = a.balance })
  return b
}

export const val = (a: Account, b: Balances) => b[a.id]

/** The goals kept in an account, the money they hold and what is left of the balance, all in the account's currency. */
export function allocation(S: AppState, a: Account, balance: number) {
  const mine = S.goals.filter(g => g.acc === a.id)
  const set = convert(mine.reduce((s, g) => s + g.progress, 0), baseCur(), a.currency || 'IDR')
  return { goals: mine, set, free: balance - set }
}

export const loanOutstanding = (l: { amount: number; paid: number }) => Math.max(l.amount - l.paid, 0)
/** Remaining receivables (lent) and remaining debts (borrowed) not yet settled. */
export function loanTotals(S: AppState) {
  let lent = 0, borrowed = 0
  S.loans.forEach(l => { if (l.dir === 'lent') lent += loanOutstanding(l); else borrowed += loanOutstanding(l) })
  return { lent, borrowed }
}

export const inMonth = (date: string, m: string) => periodOf(date) === m
/** Balance adjustment transactions do not count as income/expense. */
export const ADJUST = 'Penyesuaian'
/** Loan itype: money in/out from debts and receivables, not income/expense. */
export const LOAN_TYPE = 'Pinjaman'
/** Buying/selling stocks moves money into the portfolio, not an expense/income. */
export const TRADE_TYPES = ['Beli saham', 'Jual saham']
export const isAdjust = (t: { itype: string }) => t.itype === ADJUST || t.itype === LOAN_TYPE || TRADE_TYPES.includes(t.itype)
/** The month's budget: what the server counted for the period (income without dividends, spending per category) against the buckets' shares. */
export function budgetCalc(S: AppState, month: string, sum: PeriodSummary) {
  const manual = S.budgetBase[month] > 0
  const base = manual ? S.budgetBase[month] : sum.budgetIncome
  const sp = sum.spentByCategory
  const rows = S.buckets.map(bk => {
    const cats = S.categories.filter(c => c.bucket === bk.id)
    const spent = cats.reduce((s, c) => s + (sp[c.id] || 0), 0)
    const alloc = (base * bk.pct) / 100
    return { bk, cats, spent, alloc, left: alloc - spent }
  })
  return { base, manual, rows, sp }
}

/** Per-category budget: only categories with a limit; the rest are counted as "no limit". */
export function categoryBudget(S: AppState, sum: PeriodSummary) {
  const sp = sum.spentByCategory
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

/** Number of shares per 1 lot on the Indonesian exchange. */
export const LOT = 100
