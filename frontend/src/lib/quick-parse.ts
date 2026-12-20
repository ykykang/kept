import { addDays, today } from './format'
import { lastUsed, suggestCategory } from './suggest'
import type { AppState, Tx, TxType } from './types'

export interface Parsed {
  type: TxType; amount: number; acc: string; to: string; cat: string; itype: string; note: string; date: string
}

const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const UNIT: Record<string, number> = { rb: 1e3, ribu: 1e3, k: 1e3, jt: 1e6, juta: 1e6 }

function toNumber(raw: string, unit?: string): number {
  if (unit) return Math.round(parseFloat(raw.replace(',', '.')) * UNIT[unit.toLowerCase()])
  if (/^\d{1,3}([.,]\d{3})+$/.test(raw)) return +raw.replace(/[.,]/g, '')
  return Math.round(parseFloat(raw.replace(',', '.')))
}

function rpNumber(raw: string): number {
  const r = raw.replace(/[.,]+$/, '')
  if (/^\d{1,3}(\.\d{3})+(,\d+)?$/.test(r)) return Math.round(parseFloat(r.replace(/\./g, '').replace(',', '.')))
  if (/^\d+,\d{1,2}$/.test(r)) return Math.round(parseFloat(r.replace(',', '.')))
  if (/^\d{1,3}(,\d{3})+$/.test(r)) return +r.replace(/,/g, '')
  return Math.round(parseFloat(r.replace(/\./g, '').replace(',', '.')))
}

const NOTIF_VERB = /\b(berhasil|pembayaran|menerima|diterima|debit|kredit|top\s?up|penarikan|pembelian|uang masuk)\b/i
const APP_KEYS: [RegExp, string][] = [
  [/\bbca\b/i, 'bca'], [/\b(bri|brimo)\b/i, 'bri'], [/\b(mandiri|livin)\b/i, 'mandiri'], [/\bbni\b/i, 'bni'],
  [/\bjago\b/i, 'jago'], [/\bsea\s?bank\b/i, 'seabank'], [/\bgo-?pay\b/i, 'gopay'], [/\bovo\b/i, 'ovo'],
  [/\bdana\b/i, 'dana'], [/\bshopee\s?pay\b/i, 'shopeepay'], [/\blink\s?aja\b/i, 'linkaja'],
]
const titleCase = (s: string) => s.toLowerCase().replace(/(^|[\s\-/&])(\p{L})/gu, (_, a, b) => a + b.toUpperCase())

/** Parse a m-banking/e-wallet notification text. null when there is no "Rp amount" pattern. */
export function parseNotif(text: string, S: AppState, recent: readonly Tx[] = []): Parsed | null {
  const t = text.replace(/\s+/g, ' ').trim()
  const m = t.match(/Rp\.?\s?(\d[\d.,]*)/i)
  if (!m) return null
  const amount = rpNumber(m[1])
  if (!(amount > 0)) return null

  const hasOut = /\b(ke|kepada|di|to|at|pembayaran|debit|pembelian|penarikan)\b/i.test(t)
  const type: TxType = /\b(menerima|diterima|masuk|kredit)\b/i.test(t) || (/\bdari\b/i.test(t) && !hasOut) ? 'income' : 'expense'

  const stop = /\s+(?:berhasil|pada|tanggal|tgl|dengan|via|menggunakan|ref|no|sebesar|senilai|rp)\b|[.,;\n]|$/i
  const kw = type === 'income' ? 'ke|di|kepada|to|at|dari' : 'ke|di|kepada|to|at'
  const mm = t.match(new RegExp(`\\b(?:${kw})\\s+(.+?)(?=${stop.source})`, 'i'))
  const merchant = mm ? mm[1].replace(/Rp\.?\s?[\d.,]+/gi, '').trim() : ''
  const note = titleCase(merchant || t.replace(/Rp\.?\s?[\d.,]+/gi, '').replace(/\s+/g, ' ').trim()).slice(0, 40).trim()

  const valid = (id?: string) => !!id && S.accounts.some(a => a.id === id)
  let acc = ''
  for (const [re, key] of APP_KEYS) {
    if (!re.test(t)) continue
    const a = S.accounts.find(x => x.name.toLowerCase().includes(key))
    if (a) { acc = a.id; break }
  }
  const last = lastUsed(type)
  if (!acc) acc = valid(last.acc) ? last.acc! : valid(last.anyAcc) ? last.anyAcc! : S.accounts[0]?.id ?? ''

  let itype = ''
  if (type === 'income') itype = S.incomeTypes.find(i => i.toLowerCase() === 'lainnya') || 'Lainnya'
  const cat = type === 'expense' ? suggestCategory(S, note, recent) : ''
  return { type, amount, acc, to: '', cat, itype, note, date: today() }
}

/** Parse a quick sentence ("makan 25rb bca kemarin") into a transaction. null when there is no amount. */
export function parseQuick(text: string, S: AppState, recent: readonly Tx[] = []): Parsed | null {
  if (text.trim() && (text.trim().length > 35 || /\bRp/i.test(text)) && NOTIF_VERB.test(text)) {
    const n = parseNotif(text, S, recent)
    if (n) return n
  } else if (text.trim().length > 35 && /Rp\s?\d/i.test(text)) {
    const n = parseNotif(text, S, recent)
    if (n) return n
  }
  let rest = ' ' + text.trim() + ' '
  if (!text.trim()) return null

  // date
  let date = today()
  const tgl = rest.match(/\s(?:tgl|tanggal)\.?\s*(\d{1,2})\b/i)
  if (tgl) {
    const d = Math.min(+tgl[1], 31)
    const [y, m] = date.split('-').map(Number)
    const last = new Date(y, m, 0).getDate()
    date = `${y}-${String(m).padStart(2, '0')}-${String(Math.min(d, last)).padStart(2, '0')}`
    rest = rest.replace(tgl[0], ' ')
  } else if (/\skemarin\s/i.test(rest)) { date = addDays(today(), -1); rest = rest.replace(/\skemarin\s/i, ' ') }
  else if (/\shari ini\s/i.test(rest)) rest = rest.replace(/\shari ini\s/i, ' ')

  // amount
  const re = /(rp\.?\s?)?(\d[\d.,]*)\s?(rb|ribu|jt|juta|k)?(?![a-z0-9])/gi
  let pick: { text: string; amount: number; score: number } | null = null
  for (const m of rest.matchAll(re)) {
    const amount = toNumber(m[2].replace(/[.,]+$/, ''), m[3])
    if (!(amount > 0)) continue
    const score = (m[3] || m[1] ? 1e15 : 0) + amount
    if (!pick || score > pick.score) pick = { text: m[0], amount, score }
  }
  if (!pick) return null
  rest = rest.replace(pick.text, ' ')
  const amount = pick.amount

  const low = () => rest.toLowerCase()

  // accounts (longest first), in order of appearance
  const found: { id: string; idx: number }[] = []
  for (const a of [...S.accounts].sort((x, y) => y.name.length - x.name.length)) {
    const nm = a.name.trim().toLowerCase()
    if (!nm) continue
    const idx = low().indexOf(nm)
    if (idx >= 0) {
      found.push({ id: a.id, idx })
      rest = rest.replace(new RegExp(`(\\s(?:di|dari|ke|pakai|pake|via|ke)\\s)?${esc(a.name.trim())}`, 'i'), ' ')
    }
  }
  found.sort((x, y) => x.idx - y.idx)

  // jenis
  const L = low()
  const isTransfer = /\b(transfer|pindah|tf)\b/.test(L)
  const isIncome = !isTransfer && /\b(gaji|masuk|terima|diterima|dividen|bonus|income|trading|capital gain|cuan)\b/.test(L)
  const type: TxType = isTransfer ? 'transfer' : isIncome ? 'income' : 'expense'
  rest = rest.replace(/\b(transfer|pindah|tf|masuk|terima|diterima|income)\b/gi, ' ')

  let itype = ''
  if (type === 'income') {
    const find = (k: string) => S.incomeTypes.find(i => i.toLowerCase() === k)
    const key = /dividen/.test(L) ? 'dividen' : /gaji/.test(L) ? 'gaji' : /capital gain/.test(L) ? 'capital gain' : /trading|cuan/.test(L) ? 'trading' : ''
    itype = (key && find(key)) || S.incomeTypes.find(i => L.includes(i.toLowerCase())) || find('lainnya')
      || (key ? key.replace(/^./, c => c.toUpperCase()) : 'Lainnya')
  }

  const last = lastUsed(type)
  const valid = (id?: string) => !!id && S.accounts.some(a => a.id === id)
  const dflt = valid(last.acc) ? last.acc! : valid(last.anyAcc) ? last.anyAcc! : S.accounts[0]?.id ?? ''
  let acc = found[0]?.id ?? dflt
  let to = ''
  if (type === 'transfer') {
    if (found.length >= 2) { acc = found[0].id; to = found[1].id }
    else if (found.length === 1) { acc = valid(last.acc) && last.acc !== found[0].id ? last.acc! : (S.accounts.find(a => a.id !== found[0].id)?.id ?? acc); to = found[0].id }
  }

  // category
  let cat = ''
  if (type !== 'income') {
    const L2 = low()
    const c = [...S.categories].sort((x, y) => y.name.length - x.name.length).find(c => c.name && L2.includes(c.name.toLowerCase()))
    if (c) { cat = c.id; rest = rest.replace(new RegExp(esc(c.name), 'i'), ' ') }
  }

  let note = rest.replace(/\b(pakai|pake|via|dari|ke|di)\b\s*$/i, '').replace(/\s+/g, ' ').trim()
  if (type === 'income' && note.toLowerCase() === itype.toLowerCase()) note = ''
  if (type !== 'income' && !cat) cat = suggestCategory(S, note, recent) || (type === 'expense' ? '' : '')
  return { type, amount, acc, to, cat, itype, note, date }
}
