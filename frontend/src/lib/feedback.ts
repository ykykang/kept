import { catOf } from './calc'
import { addDays, fmt, periodEnd, periodOf, periodStart, today } from './format'
import { tr } from './i18n'
import { fetchPeriodSummary } from './ledger'
import type { AppState, Tx } from './types'

type NewTx = Pick<Tx, 'type' | 'date' | 'amount' | 'acc' | 'cat' | 'itype'>

/** How far back a streak is counted. A longer one is shown as this many days. */
const STREAK_WINDOW = 90

/** Consecutive days, counting back from today, on which something was recorded. Today's date is `today()`. */
export function streakDays(activeDays: readonly string[]): number {
  const days = new Set(activeDays)
  let n = 0
  let d = today()
  while (days.has(d)) { n++; d = addDays(d, -1) }
  return n
}

/**
 * Toast description after recording: this month's total + streak days. '' for transfers, and when the server cannot be reached.
 * Call it after the transaction was saved: the totals come from the server and already include it.
 */
export async function savedFeedback(S: AppState, tx: NewTx): Promise<string> {
  if (tx.type === 'transfer') return ''
  try {
    const m = periodOf(tx.date)
    const [month, recent] = await Promise.all([
      fetchPeriodSummary(periodStart(m), periodEnd(m)),
      fetchPeriodSummary(addDays(today(), -STREAK_WINDOW), today()),
    ])
    let base: string
    if (tx.type === 'expense') {
      const c = tx.cat ? catOf(S, tx.cat) : undefined
      base = c
        ? tr('{name} bulan ini {amount}', { name: c.name, amount: fmt(month.expenseByCategory[c.id] ?? 0) })
        : tr('Pengeluaran bulan ini {amount}', { amount: fmt(month.expense) })
    } else {
      base = tr('Pemasukan bulan ini {amount}', { amount: fmt(month.income) })
    }
    const n = streakDays(recent.activeDays)
    return n >= 2 ? tr('{base} · {n} hari beruntun mencatat', { base, n }) : base
  } catch {
    return ''
  }
}
