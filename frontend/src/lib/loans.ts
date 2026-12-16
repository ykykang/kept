import { loanOutstanding } from './calc'
import { parseDate, today } from './format'
import { tr } from './i18n'
import type { AppState, Loan } from './types'

const utc = (s: string) => { const { y, m, d } = parseDate(s); return Date.UTC(y, m - 1, d) }
/** Selisih hari dari hari ini ke tanggal (negatif = sudah lewat). */
export const daysUntil = (date: string) => Math.round((utc(date) - utc(today())) / 86400000)

export const dueText = (date: string) => {
  const n = daysUntil(date)
  if (n < 0) return tr('Terlewat {n} hari', { n: -n })
  if (n === 0) return tr('Jatuh tempo hari ini')
  return tr('dalam {n} hari', { n })
}

/** Pinjaman belum lunas yang jatuh tempo dalam `days` hari ke depan atau sudah terlewat, urut tanggal. */
export function dueLoans(S: AppState, days = 7): Loan[] {
  return S.loans
    .filter(l => l.due && loanOutstanding(l) > 0 && daysUntil(l.due) <= days)
    .sort((a, b) => (a.due < b.due ? -1 : a.due > b.due ? 1 : 0))
}

export interface PersonGroup {
  key: string; name: string; loans: Loan[]
  /** sisa bersih: positif = orang itu berhutang padamu */
  net: number; lent: number; borrowed: number; total: number; paid: number
  nextDue: string; settled: boolean
}

export function groupByPerson(loans: Loan[]): PersonGroup[] {
  const map = new Map<string, PersonGroup>()
  loans.forEach(l => {
    const key = l.person.trim().toLowerCase()
    let g = map.get(key)
    if (!g) { g = { key, name: l.person.trim(), loans: [], net: 0, lent: 0, borrowed: 0, total: 0, paid: 0, nextDue: '', settled: true }; map.set(key, g) }
    g.loans.push(l)
    const out = loanOutstanding(l)
    if (l.dir === 'lent') g.lent += out; else g.borrowed += out
    g.total += l.amount; g.paid += Math.min(l.paid, l.amount)
    if (out > 0) {
      g.settled = false
      if (l.due && (!g.nextDue || l.due < g.nextDue)) g.nextDue = l.due
    }
  })
  map.forEach(g => { g.net = g.lent - g.borrowed; g.loans.sort((a, b) => (a.date < b.date ? 1 : -1)) })
  return [...map.values()]
}
