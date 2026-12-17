import { useSyncExternalStore } from 'react'
import { addDays, today } from '@/lib/format'

/** PREVIEW: sample data in localStorage. Not yet connected to a real email receiver. */

export type InboxStatus = 'new' | 'approved' | 'rejected'
export type Confidence = 'high' | 'medium' | 'low'
export type Hit = 'amount' | 'merchant' | 'date' | 'acc'

export interface InboxItem {
  id: string
  status: InboxStatus
  type: 'expense' | 'income' | 'transfer'
  amount: number
  date: string
  merchant: string
  /** guessed account / category name (matched against the user's data when displayed) */
  accHint: string
  /** destination account (transfers only, e.g. cash withdrawal) */
  toAccHint?: string
  catHint: string
  /** name of the classification rule that changed the parsed result */
  rule?: string
  sender: string
  subject: string
  confidence: Confidence
  duplicate?: string
  /** the email text that was read; `hit` marks the extracted parts */
  lines: { text: string; hit?: Hit }[][]
}

const KEY = 'keuangan_inbox_preview_v3'
const d = (n: number) => addDays(today(), -n)

const SEED = (): InboxItem[] => [
  {
    id: 'i1', status: 'new', type: 'expense', amount: 32000, date: d(0), merchant: 'Grab', accHint: 'GoPay', catHint: 'Transportasi',
    sender: 'no-reply@grab.com', subject: 'Struk perjalananmu', confidence: 'high',
    lines: [[{ text: 'Terima kasih sudah naik ' }, { text: 'Grab', hit: 'merchant' }, { text: '.' }], [{ text: 'Tanggal  ' }, { text: '14 Des 2026, 08:15', hit: 'date' }], [{ text: 'Total  ' }, { text: 'Rp 32.000', hit: 'amount' }], [{ text: 'Metode bayar  ' }, { text: 'GoPay', hit: 'acc' }]],
  },
  {
    id: 'i2', status: 'new', type: 'expense', amount: 85000, date: d(0), merchant: 'Warung Bu Tini', accHint: 'BCA', catHint: 'Makanan',
    sender: 'notifikasi@bca.co.id', subject: 'Transfer berhasil', confidence: 'high', rule: 'Transfer ke warung',
    lines: [[{ text: 'Transfer berhasil ' }, { text: 'Rp 85.000', hit: 'amount' }], [{ text: 'ke ' }, { text: 'Warung Bu Tini', hit: 'merchant' }], [{ text: 'dari rekening ' }, { text: 'BCA', hit: 'acc' }, { text: ' ••4821' }], [{ text: 'Waktu  ' }, { text: '14 Des 2026 12:03', hit: 'date' }]],
  },
  {
    id: 'i3', status: 'new', type: 'expense', amount: 189000, date: d(1), merchant: 'Tokopedia', accHint: 'Jago', catHint: 'Belanja',
    sender: 'cs@tokopedia.com', subject: 'Pesananmu sudah dibayar', confidence: 'medium',
    lines: [[{ text: 'Pembayaran untuk pesanan #TKP8821 diterima.' }], [{ text: 'Subtotal  Rp 174.000' }], [{ text: 'Ongkos kirim  Rp 15.000' }], [{ text: 'Total pembayaran  ' }, { text: 'Rp 189.000', hit: 'amount' }], [{ text: 'Dibayar ' }, { text: '13 Des 2026', hit: 'date' }, { text: ' via ' }, { text: 'Jago', hit: 'acc' }]],
  },
  {
    id: 'i4', status: 'new', type: 'income', amount: 8500000, date: d(2), merchant: 'Gaji PT Maju Jaya', accHint: 'Mandiri', catHint: '',
    sender: 'hr@majujaya.co.id', subject: 'Slip gaji Desember', confidence: 'medium',
    lines: [[{ text: 'Gaji bulan Desember telah ditransfer ke ' }, { text: 'Mandiri', hit: 'acc' }, { text: '.' }], [{ text: 'Penerimaan bersih  ' }, { text: 'Rp 8.500.000', hit: 'amount' }], [{ text: 'Tanggal  ' }, { text: '12 Des 2026', hit: 'date' }]],
  },
  {
    id: 'i5', status: 'new', type: 'expense', amount: 186000, date: d(3), merchant: 'Netflix', accHint: 'BCA', catHint: 'Hiburan',
    sender: 'info@netflix.com', subject: 'Pembayaran Netflix berhasil', confidence: 'high', duplicate: 'Netflix · Rp 186.000 · 5 Des',
    lines: [[{ text: 'Pembayaran ' }, { text: 'Netflix', hit: 'merchant' }, { text: ' bulan ini berhasil.' }], [{ text: 'Jumlah  ' }, { text: 'Rp 186.000', hit: 'amount' }], [{ text: 'Tanggal  ' }, { text: '11 Des 2026', hit: 'date' }]],
  },
  {
    id: 'i6', status: 'new', type: 'expense', amount: 0, date: d(4), merchant: '', accHint: '', catHint: '',
    sender: 'halo@tokokopi.id', subject: 'Terima kasih atas kunjunganmu', confidence: 'low',
    lines: [[{ text: 'Hai! Terima kasih sudah mampir di Toko Kopi.' }], [{ text: 'Kami senang melayanimu, sampai jumpa lagi dan jangan lupa cek promo bulan ini.' }]],
  },
  {
    id: 'i9', status: 'new', type: 'transfer', amount: 500000, date: d(1), merchant: 'Tarik tunai', accHint: 'BCA', toAccHint: 'Tunai', catHint: '', rule: 'Tarik tunai',
    sender: 'notifikasi@bca.co.id', subject: 'Transfer berhasil', confidence: 'medium',
    lines: [[{ text: 'Transfer berhasil ' }, { text: 'Rp 500.000', hit: 'amount' }], [{ text: 'ke ' }, { text: 'ATM BCA Tarik Tunai', hit: 'merchant' }], [{ text: 'dari rekening ' }, { text: 'BCA', hit: 'acc' }], [{ text: 'Waktu  ' }, { text: '13 Des 2026 17:40', hit: 'date' }]],
  },
  {
    id: 'i7', status: 'approved', type: 'expense', amount: 59000, date: d(6), merchant: 'Spotify', accHint: 'BCA', catHint: 'Hiburan',
    sender: 'no-reply@spotify.com', subject: 'Struk Spotify Premium', confidence: 'high',
    lines: [[{ text: 'Spotify Premium  ' }, { text: 'Rp 59.000', hit: 'amount' }]],
  },
  {
    id: 'i8', status: 'rejected', type: 'expense', amount: 0, date: d(7), merchant: '', accHint: '', catHint: '',
    sender: 'promo@tokopedia.com', subject: 'Diskon 50% hanya hari ini', confidence: 'low',
    lines: [[{ text: 'Belanja sekarang dan dapatkan diskon hingga 50%.' }]],
  },
]

const TESTS: Omit<InboxItem, 'id' | 'status' | 'date'>[] = [
  { type: 'expense', amount: 47500, merchant: 'Gojek', accHint: 'GoPay', catHint: 'Transportasi', sender: 'no-reply@gojek.com', subject: 'Struk GoRide', confidence: 'high',
    lines: [[{ text: 'Perjalanan GoRide selesai.' }], [{ text: 'Total  ' }, { text: 'Rp 47.500', hit: 'amount' }], [{ text: 'Bayar dengan  ' }, { text: 'GoPay', hit: 'acc' }]] },
  { type: 'expense', amount: 128000, merchant: 'Shopee', accHint: 'DANA', catHint: 'Belanja', sender: 'no-reply@shopee.co.id', subject: 'Pembayaran berhasil', confidence: 'medium',
    lines: [[{ text: 'Total pembayaran  ' }, { text: 'Rp 128.000', hit: 'amount' }], [{ text: 'Metode  ' }, { text: 'DANA', hit: 'acc' }]] },
]

function load(): InboxItem[] {
  try { const r = JSON.parse(localStorage.getItem(KEY) ?? 'null'); if (Array.isArray(r)) return r } catch { /* ignore */ }
  return SEED()
}

let items: InboxItem[] = load()
const subs = new Set<() => void>()
const commit = (next: InboxItem[]) => {
  items = next
  try { localStorage.setItem(KEY, JSON.stringify(next)) } catch { /* ignore */ }
  subs.forEach(f => f())
}

export const inboxActions = {
  setStatus: (ids: string[], status: InboxStatus) => commit(items.map(i => ids.includes(i.id) ? { ...i, status } : i)),
  update: (id: string, patch: Partial<InboxItem>) => commit(items.map(i => i.id === id ? { ...i, ...patch } : i)),
  addTest: () => {
    const t = TESTS[Math.floor(Math.random() * TESTS.length)]
    commit([{ ...t, id: 'i' + Date.now(), status: 'new', date: today() }, ...items])
  },
  reset: () => commit(SEED()),
}

/** Request the Inbox panel to open (from the bell); also read when Home has just appeared. */
let panelWanted = false
export const requestInboxPanel = () => { panelWanted = true; window.dispatchEvent(new Event('open-inbox-panel')) }
export const takeInboxPanelRequest = () => { const w = panelWanted; panelWanted = false; return w }

export function useInbox() {
  const list = useSyncExternalStore(f => { subs.add(f); return () => { subs.delete(f) } }, () => items)
  return { items: list, pending: list.filter(i => i.status === 'new').length }
}

/** Sample forwarding address (random, fixed per device). */
export function inboxAddress(regen = false) {
  const k = 'keuangan_inbox_token'
  let tok = localStorage.getItem(k)
  if (!tok || regen) { tok = Math.random().toString(36).slice(2, 6); localStorage.setItem(k, tok) }
  return `u-${tok}@in.kept.app`
}
