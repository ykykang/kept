import { prefValue, setPref, usePref } from '@/lib/prefs'

/**
 * Template ekstraksi email (pratinjau CMS). Disimpan di server (scope email)
 * dan dipakai parser sungguhan. Pola memakai regex dengan grup ( ) untuk nilai yang diambil.
 */

export interface InboxTemplate {
  id: string
  name: string
  enabled: boolean
  /** alamat pengirim mengandung teks ini (huruf besar/kecil diabaikan) */
  sender: string
  /** subjek mengandung teks ini (kosong = bebas) */
  subjectHas: string
  type: 'expense' | 'income' | 'transfer'
  /** nilai tetap bila ada; kalau kosong dipakai pola merchant */
  merchant: string
  category: string
  account: string
  amountRe: string
  dateRe: string
  merchantRe: string
  accountRe: string
}

const blank = { subjectHas: '', merchant: '', category: '', account: '', dateRe: '', merchantRe: '', accountRe: '' }

const SEED: InboxTemplate[] = [
  { ...blank, id: 't1', name: 'Grab', enabled: true, sender: 'grab.com', type: 'expense', merchant: 'Grab', category: 'Transportasi',
    amountRe: 'Total\\s*Rp\\s?([\\d.,]+)', dateRe: 'Tanggal\\s+(.+)', accountRe: 'Metode bayar\\s+(.+)' },
  { ...blank, id: 't2', name: 'BCA transfer keluar', enabled: true, sender: 'bca.co.id', subjectHas: 'Transfer berhasil', type: 'expense', account: 'BCA',
    amountRe: 'Transfer berhasil\\s*Rp\\s?([\\d.,]+)', merchantRe: 'ke\\s+(.+)', dateRe: 'Waktu\\s+(.+)' },
  { ...blank, id: 't3', name: 'Tokopedia', enabled: true, sender: 'tokopedia.com', subjectHas: 'dibayar', type: 'expense', merchant: 'Tokopedia', category: 'Belanja',
    amountRe: 'Total pembayaran\\s*Rp\\s?([\\d.,]+)', dateRe: 'Dibayar\\s+(\\d{1,2} \\w{3} \\d{4})', accountRe: 'via\\s+(\\w+)' },
  { ...blank, id: 't4', name: 'Netflix', enabled: true, sender: 'netflix.com', type: 'expense', merchant: 'Netflix', category: 'Hiburan', account: 'BCA',
    amountRe: 'Jumlah\\s*Rp\\s?([\\d.,]+)', dateRe: 'Tanggal\\s+(.+)' },
  { ...blank, id: 't5', name: 'Spotify', enabled: false, sender: 'spotify.com', type: 'expense', merchant: 'Spotify', category: 'Hiburan', account: 'BCA',
    amountRe: 'Rp\\s?([\\d.,]+)' },
]

const cur = () => prefValue<InboxTemplate[]>('email', 'templates') ?? SEED
const putT = (n: InboxTemplate[]) => setPref('email', 'templates', n)

export const templateActions = {
  save: (t: InboxTemplate) => putT(cur().some(x => x.id === t.id) ? cur().map(x => x.id === t.id ? t : x) : [...cur(), t]),
  remove: (id: string) => putT(cur().filter(x => x.id !== id)),
  toggle: (id: string) => putT(cur().map(x => x.id === id ? { ...x, enabled: !x.enabled } : x)),
  reset: () => putT(SEED),
  newId: () => 't' + Date.now(),
}

/** Template ekstraksi dari server (scope email); contoh bila belum pernah diubah. */
export const useTemplates = () => usePref<InboxTemplate[]>('email', 'templates', SEED)[0]

/* ---------- aturan klasifikasi ---------- */

export type RuleField = 'any' | 'merchant' | 'subject' | 'sender'
export interface InboxRule {
  id: string; name: string; enabled: boolean
  field: RuleField
  /** kata yang dicari (tidak peka huruf besar/kecil); pisahkan dengan | untuk beberapa alternatif */
  value: string
  type: '' | 'expense' | 'income' | 'transfer'
  category: string
  /** akun tujuan untuk transfer, mis. Tunai */
  toAccount: string
}

const RULE_SEED: InboxRule[] = [
  { id: 'r1', name: 'Tarik tunai', enabled: true, field: 'any', value: 'tarik tunai|cash withdrawal', type: 'transfer', category: '', toAccount: 'Tunai' },
  { id: 'r2', name: 'Transfer ke warung', enabled: true, field: 'merchant', value: 'warung|kantin|depot', type: 'expense', category: 'Makanan', toAccount: '' },
]
const curR = () => prefValue<InboxRule[]>('email', 'rules') ?? RULE_SEED
const putR = (n: InboxRule[]) => setPref('email', 'rules', n)

export const ruleActions = {
  save: (r: InboxRule) => putR(curR().some(x => x.id === r.id) ? curR().map(x => x.id === r.id ? r : x) : [...curR(), r]),
  remove: (id: string) => putR(curR().filter(x => x.id !== id)),
  toggle: (id: string) => putR(curR().map(x => x.id === id ? { ...x, enabled: !x.enabled } : x)),
  /** geser urutan: aturan di atas dicek lebih dulu */
  move: (id: string, dir: -1 | 1) => {
    const l = curR(), i = l.findIndex(x => x.id === id), j = i + dir
    if (i < 0 || j < 0 || j >= l.length) return
    const n = [...l]; [n[i], n[j]] = [n[j], n[i]]; putR(n)
  },
  reset: () => putR(RULE_SEED),
  newId: () => 'r' + Date.now(),
}
export const useRules = () => usePref<InboxRule[]>('email', 'rules', RULE_SEED)[0]
export const blankRule = (): InboxRule => ({ id: '', name: '', enabled: true, field: 'any', value: '', type: '', category: '', toAccount: '' })

export const RULE_FIELDS: { value: RuleField; label: string }[] = [
  { value: 'any', label: 'Isi email' }, { value: 'merchant', label: 'Penerima / merchant' }, { value: 'subject', label: 'Subjek' }, { value: 'sender', label: 'Pengirim' },
]

const ruleHit = (r: InboxRule, v: { text: string; merchant: string; subject: string; sender: string }) => {
  const hay = (r.field === 'merchant' ? v.merchant : r.field === 'subject' ? v.subject : r.field === 'sender' ? v.sender : `${v.subject}\n${v.text}`).toLowerCase()
  return r.value.split('|').map(x => x.trim().toLowerCase()).filter(Boolean).some(x => hay.includes(x))
}

export const blankTemplate = (): InboxTemplate => ({ ...blank, id: '', name: '', enabled: true, sender: '', type: 'expense', amountRe: '' })

/** Pesan error bila pola bukan regex yang valid; '' bila aman. */
export function reError(src: string): string {
  if (!src) return ''
  try { new RegExp(src, 'i'); return '' } catch (e) { return e instanceof Error ? e.message : 'Pola tidak valid' }
}

/** "1.250.000" / "1,250,000" / "85.000,50" → angka. Titik/koma dengan 3 digit di belakang = pemisah ribuan. */
export function parseAmount(raw: string): number {
  const s = raw.replace(/[^\d.,]/g, '')
  if (!s) return 0
  const last = Math.max(s.lastIndexOf('.'), s.lastIndexOf(','))
  if (last === -1) return Number(s)
  const tail = s.slice(last + 1)
  if (tail.length === 3) return Number(s.replace(/[.,]/g, ''))
  return Number(s.slice(0, last).replace(/[.,]/g, '') + '.' + tail)
}

const grab = (re: string, text: string) => {
  if (!re) return ''
  try { const m = new RegExp(re, 'i').exec(text); return (m?.[1] ?? '').trim() } catch { return '' }
}

export interface ParseResult {
  template: InboxTemplate | null
  amount: number; amountRaw: string; merchant: string; date: string; account: string; category: string; type: 'expense' | 'income' | 'transfer'
  /** akun tujuan (transfer) dan nama aturan yang dipakai */
  toAccount: string; rule: string
  /** tiap nilai harus muncul persis di teks email */
  proven: { amount: boolean; merchant: boolean; date: boolean; account: boolean }
}

export function runTemplates(tpls: InboxTemplate[], sender: string, subject: string, text: string, rls: InboxRule[] = curR()): ParseResult {
  const s = sender.toLowerCase(), sub = subject.toLowerCase()
  const t = tpls.find(x => x.enabled && s.includes(x.sender.toLowerCase()) && (!x.subjectHas || sub.includes(x.subjectHas.toLowerCase()))) ?? null
  const empty = { template: null, amount: 0, amountRaw: '', merchant: '', date: '', account: '', category: '', type: 'expense' as const, toAccount: '', rule: '', proven: { amount: false, merchant: false, date: false, account: false } }
  if (!t) return empty
  const amountRaw = grab(t.amountRe, text)
  const merchantRead = t.merchant || grab(t.merchantRe, text)
  const date = grab(t.dateRe, text)
  const accRead = grab(t.accountRe, text) || t.account
  const has = (v: string) => !!v && text.toLowerCase().includes(v.toLowerCase())
  const out: ParseResult = {
    template: t, amountRaw, amount: parseAmount(amountRaw), merchant: merchantRead, date, account: accRead, category: t.category, type: t.type, toAccount: '', rule: '',
    proven: { amount: !!amountRaw, merchant: !t.merchant && has(merchantRead) || !!t.merchant, date: has(date), account: has(accRead) },
  }
  // aturan klasifikasi: yang pertama cocok menang, menimpa jenis dan kategori hasil template
  const hit = rls.find(r => r.enabled && r.value.trim() && ruleHit(r, { text, merchant: merchantRead, subject, sender }))
  if (hit) {
    out.rule = hit.name
    if (hit.type) out.type = hit.type
    if (hit.category) out.category = hit.category
    if (hit.type === 'transfer') { out.toAccount = hit.toAccount; out.category = '' }
  }
  return out
}

export const SAMPLES: { label: string; sender: string; subject: string; text: string }[] = [
  { label: 'Contoh transfer ke warung', sender: 'notifikasi@bca.co.id', subject: 'Transfer berhasil', text: 'Transfer berhasil Rp 85.000\nke Warung Bu Tini\ndari rekening BCA ••4821\nWaktu  14 Des 2026 12:03' },
  { label: 'Contoh tarik tunai', sender: 'notifikasi@bca.co.id', subject: 'Transfer berhasil', text: 'Transfer berhasil Rp 500.000\nke ATM BCA Tarik Tunai\ndari rekening BCA ••4821\nWaktu  13 Des 2026 17:40' },
]

export const SAMPLE_EMAIL = {
  sender: 'no-reply@grab.com', subject: 'Struk perjalananmu',
  text: 'Terima kasih sudah naik Grab.\nTanggal  14 Des 2026, 08:15\nTotal  Rp 32.000\nMetode bayar  GoPay',
}
