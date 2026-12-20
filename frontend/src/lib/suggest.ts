import { addDays, today } from './format'
import { isAdjust } from './calc'
import { getLang, tr } from './i18n'
import { prefValue, setPref } from './prefs'
import type { AppState, Tx, TxType } from './types'

interface Last { acc: string; to: string; cat: string; itype: string }
type Store = Partial<Record<TxType, Partial<Last>>> & { acc?: string }

const read = (): Store => (prefValue<Store>('transactions', 'last') ?? {})

/** Last account/category used for a transaction type. */
export function lastUsed(type: TxType): Partial<Last> & { anyAcc?: string } {
  const s = read()
  return { ...(s[type] ?? {}), anyAcc: s.acc }
}

export function rememberUsed(t: { type: TxType; acc: string; to?: string; cat?: string; itype?: string }) {
  try {
    const s = { ...read() }
    s[t.type] = { acc: t.acc, to: t.to ?? '', cat: t.cat ?? '', itype: t.itype ?? '' }
    s.acc = t.acc
    setPref('transactions', 'last', s)
  } catch { /* ignore */ }
}

const STOP = new Set(['dan', 'di', 'ke', 'dari', 'yang', 'untuk', 'pakai', 'via', 'the', 'bayar', 'beli'])
const words = (s: string) => s.toLowerCase().replace(/[^a-z0-9\s]/g, ' ').split(/\s+/).filter(w => w.length >= 3 && !STOP.has(w) && !/^\d+$/.test(w))

/** Category suggestion (id) from words in the note, based on frequency in the recent history. '' when none. */
export function suggestCategory(S: AppState, note: string, recent: readonly Tx[]): string {
  const q = words(note)
  if (!q.length) return ''
  const first = q[0]
  const score: Record<string, number> = {}
  for (const t of recent) {
    if (!t.cat || !t.note) continue
    const w = words(t.note)
    if (!w.length) continue
    for (const k of q) {
      if (w.includes(k)) score[t.cat] = (score[t.cat] || 0) + (k === first ? 2 : 1) + (w[0] === k ? 1 : 0)
    }
  }
  let best = '', n = 0
  for (const [c, v] of Object.entries(score)) if (v > n && S.categories.some(x => x.id === c)) { best = c; n = v }
  return best
}

/** Compact amount: 25rb, 1,5jt. */
export function shortMoney(n: number): string {
  const f = (v: number, u: string) => { const s = (Math.round(v * 10) / 10).toString(); return (getLang() === 'en' ? s : s.replace('.', ',')) + u }
  if (n >= 1e6) return f(n / 1e6, tr('jt'))
  if (n >= 1e3) return f(n / 1e3, tr('rb'))
  return String(n)
}

export interface Favorite { key: string; label: string; tx: Pick<Tx, 'type' | 'amount' | 'acc' | 'to' | 'cat' | 'itype' | 'note'> }

/** Frequently repeated transactions (>=2x in 90 days, among the recent ones), for one-click logging chips. */
export function favorites(S: AppState, recent: readonly Tx[], n = 5): Favorite[] {
  const since = addDays(today(), -90)
  const g = new Map<string, { count: number; last: string; t: Tx }>()
  for (const t of recent) {
    if (t.date < since || t.type === 'transfer' || isAdjust(t)) continue
    // the amount is not part of the key: use the last amount
    const key = [t.type, t.acc, t.cat, t.note.trim().toLowerCase()].join('|')
    const e = g.get(key)
    if (!e) g.set(key, { count: 1, last: t.date, t })
    else { e.count++; if (t.date >= e.last) { e.last = t.date; e.t = t } }
  }
  const all = [...g.entries()]
  const byFreq = all.filter(([, e]) => e.count >= 2)
    .sort((a, b) => b[1].count - a[1].count || b[1].last.localeCompare(a[1].last))
  // fill the remaining slots with the most recent different transactions
  const rest = all.filter(([, e]) => e.count < 2)
    .sort((a, b) => b[1].last.localeCompare(a[1].last))
  return [...byFreq, ...rest].slice(0, n).map(([key, { t }]) => {
    const name = t.note.trim() || S.categories.find(c => c.id === t.cat)?.name || (t.type === 'income' ? (t.itype ? tr(t.itype) : tr('Pemasukan')) : tr('Pengeluaran'))
    return { key, label: `${name} · ${shortMoney(t.amount)}`, tx: { type: t.type, amount: t.amount, acc: t.acc, to: '', cat: t.cat, itype: t.itype, note: t.note } }
  })
}
