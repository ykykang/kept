import { accCur, balances, catOf, loanOutstanding } from '@/lib/calc'
import type { FeatureMap } from '@/lib/features'
import { addDays, dateLabel, fmt, parseDate, today } from '@/lib/format'
import { locale, tr } from '@/lib/i18n'
import { dueLoans, dueText } from '@/lib/loans'
import type { AppState, View } from '@/lib/types'

export interface Notice { key: string; title: string; sub: string; view: View; urgent?: boolean }

const dueShort = (d: string) => { const { y, m, d: dd } = parseDate(d); return new Date(y, m - 1, dd).toLocaleDateString(locale(), { day: 'numeric', month: 'short' }) }

/** Semua notifikasi turunan dari data: saldo negatif, hutang/piutang jatuh tempo, tagihan berulang. */
export function notifications(S: AppState, features: FeatureMap): Notice[] {
  const t = today(), soon = addDays(t, 14)
  const bal = balances(S)
  const out: Notice[] = []

  if (features.loans) for (const l of dueLoans(S, 7)) {
    const late = l.due < t
    out.push({
      key: 'loan' + l.id + l.due,
      title: l.dir === 'lent' ? tr('Tagih {person}', { person: l.person }) : tr('Bayar hutang ke {person}', { person: l.person }),
      sub: `${fmt(loanOutstanding(l))} · ${late ? dueText(l.due).toLowerCase() : tr('jatuh tempo {date}', { date: dueShort(l.due) })}`,
      view: 'loans', urgent: late,
    })
  }
  if (features.recurring) S.recurring.filter(r => r.active && r.next <= soon).sort((a, b) => (a.next < b.next ? -1 : 1)).forEach(r =>
    out.push({
      key: 'rec' + r.id + r.next,
      title: r.note || catOf(S, r.cat)?.name || (r.type === 'income' ? tr('Pemasukan berulang') : tr('Tagihan berulang')),
      sub: `${r.next < t ? tr('Terlewat') : tr('Jatuh tempo')} ${dateLabel(r.next)} · ${fmt(r.amount, accCur(S, r.acc))}`,
      view: 'recurring', urgent: r.next < t,
    }))
  S.accounts.filter(a => bal[a.id] < -0.5).forEach(a =>
    out.push({ key: 'neg' + a.id, title: tr('Saldo {name} negatif', { name: a.name }), sub: fmt(bal[a.id], a.currency), view: 'accounts', urgent: true }))
  return out
}
