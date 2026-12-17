import { bamt, catOf, inMonth, isAdjust } from './calc'
import { addDays, fmt, periodOf, today } from './format'
import { tr } from './i18n'
import type { AppState, Tx } from './types'

type NewTx = Pick<Tx, 'type' | 'date' | 'amount' | 'acc' | 'cat' | 'itype'> & { id?: string }

/** Transactions in S plus the new tx (not doubled if the id already exists). */
function withNew(S: AppState, tx: NewTx): NewTx[] {
  const all: NewTx[] = tx.id && S.tx.some(t => t.id === tx.id) ? S.tx : [...S.tx, tx]
  return all
}

/** Number of consecutive days (counting back from today) with >=1 transaction, including the new tx. */
export function streakDays(S: AppState, tx?: NewTx): number {
  const days = new Set(S.tx.map(t => t.date))
  if (tx) days.add(tx.date)
  let n = 0
  let d = today()
  while (days.has(d)) { n++; d = addDays(d, -1) }
  return n
}

/** Toast description after recording: this month's total + streak days. '' for transfers. */
export function savedFeedback(S: AppState, tx: NewTx): string {
  if (tx.type === 'transfer') return ''
  const m = periodOf(tx.date)
  const all = withNew(S, tx)
  let base = ''
  if (tx.type === 'expense') {
    const sum = (f: (t: NewTx) => boolean) => all.filter(t => t.type === 'expense' && !isAdjust(t) && inMonth(t.date, m) && f(t)).reduce((s, t) => s + bamt(S, t), 0)
    const c = tx.cat ? catOf(S, tx.cat) : undefined
    base = c ? tr('{name} bulan ini {amount}', { name: c.name, amount: fmt(sum(t => t.cat === tx.cat)) }) : tr('Pengeluaran bulan ini {amount}', { amount: fmt(sum(() => true)) })
  } else {
    const total = all.filter(t => t.type === 'income' && !isAdjust(t) && inMonth(t.date, m)).reduce((s, t) => s + bamt(S, t), 0)
    base = tr('Pemasukan bulan ini {amount}', { amount: fmt(total) })
  }
  const n = streakDays(S, tx)
  return n >= 2 ? tr('{base} · {n} hari beruntun mencatat', { base, n }) : base
}
