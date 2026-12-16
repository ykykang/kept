import { locale } from '@/lib/i18n'

/** Mata uang yang didukung (kode ISO, nama, jumlah desimal). Sama dengan daftar di server. */
export const CURRENCIES = [
  { code: 'IDR', name: 'Rupiah', dec: 0 }, { code: 'USD', name: 'US Dollar', dec: 2 }, { code: 'EUR', name: 'Euro', dec: 2 },
  { code: 'SGD', name: 'Singapore Dollar', dec: 2 }, { code: 'MYR', name: 'Ringgit', dec: 2 }, { code: 'JPY', name: 'Yen', dec: 0 },
  { code: 'GBP', name: 'Pound Sterling', dec: 2 }, { code: 'AUD', name: 'Australian Dollar', dec: 2 }, { code: 'SAR', name: 'Saudi Riyal', dec: 2 },
  { code: 'CNY', name: 'Yuan', dec: 2 }, { code: 'KRW', name: 'Won', dec: 0 }, { code: 'THB', name: 'Baht', dec: 2 },
  { code: 'AED', name: 'UAE Dirham', dec: 2 }, { code: 'HKD', name: 'Hong Kong Dollar', dec: 2 }, { code: 'INR', name: 'Indian Rupee', dec: 2 },
  { code: 'CHF', name: 'Swiss Franc', dec: 2 }, { code: 'CAD', name: 'Canadian Dollar', dec: 2 }, { code: 'NZD', name: 'New Zealand Dollar', dec: 2 },
  { code: 'PHP', name: 'Philippine Peso', dec: 2 }, { code: 'VND', name: 'Dong', dec: 0 },
] as const
export const curDec = (c: string) => CURRENCIES.find(x => x.code === c)?.dec ?? 2

/** Mata uang dasar dan kurs (per 1 USD). Diset dari state user, dibaca modul format/hitung. */
let BASE = 'IDR'
let FX: Record<string, number> = {}
export const setCurrency = (c: string) => { BASE = CURRENCIES.some(x => x.code === c) ? c : 'IDR' }
export const setFx = (f: Record<string, number>) => { FX = f || {} }
export const baseCur = () => BASE
/** Ubah jumlah antar mata uang lewat kurs; kurs tak dikenal dianggap 1:1. */
export const convert = (n: number, from: string, to: string = BASE) => {
  if (!n || from === to || !FX[from] || !FX[to]) return n || 0
  return (n / FX[from]) * FX[to]
}
const nf: Record<string, Intl.NumberFormat> = {}
/** Format uang. Tanpa `cur` memakai mata uang dasar. */
/** Mode privasi: nominal ditampilkan sebagai titik-titik (mata uang tetap terlihat). */
let MASK = false
export const setMasked = (m: boolean) => { MASK = m }
export const fmt = (n: number, cur: string = BASE) => {
  if (MASK) return `${curSymbol(cur)} ••••••`
  const d = curDec(cur)
  const loc = cur === 'IDR' ? 'id-ID' : locale()
  const f = nf[cur + loc] ??= new Intl.NumberFormat(loc, { style: 'currency', currency: cur, minimumFractionDigits: d, maximumFractionDigits: d, currencyDisplay: cur === 'IDR' ? 'symbol' : 'narrowSymbol' })
  return f.format(n || 0)
}
/** Simbol pendek mata uang (IDR = "Rp"). */
export const curSymbol = (cur: string) => {
  if (cur === 'IDR') return 'Rp'
  return new Intl.NumberFormat(locale(), { style: 'currency', currency: cur, currencyDisplay: 'narrowSymbol' }).formatToParts(0).find(p => p.type === 'currency')?.value ?? cur
}
/** Angka untuk nilai awal input: dibulatkan sesuai desimal mata uang, tanpa nol di belakang. */
export const numStr = (n: number, cur: string = BASE) => String(+(n || 0).toFixed(curDec(cur)))
export const signed = (n: number, cur?: string) => (n > 0 ? '+' : '') + fmt(n, cur)
const pad = (n: number) => String(n).padStart(2, '0')
export const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
export const today = () => ymd(new Date())
export const parseDate = (s: string) => { const [y, m, d] = s.split('-').map(Number); return { y, m, d } }
export const addDays = (s: string, n: number) => { const { y, m, d } = parseDate(s); return ymd(new Date(y, m - 1, d + n)) }
export const addMonths = (s: string, n: number, day: number) => {
  const { y, m } = parseDate(s)
  const t = y * 12 + (m - 1) + n, ny = Math.floor(t / 12), nm = t % 12
  const last = new Date(ny, nm + 1, 0).getDate()
  return `${ny}-${pad(nm + 1)}-${pad(Math.min(day, last))}`
}
/** Hari mulai periode bulanan (1 = kalender biasa; 25 = gajian tiap tanggal 25). Diset dari pengaturan user. */
let CYCLE = 1
export const setCycleDay = (d: number) => { CYCLE = Number.isInteger(d) && d >= 1 && d <= 28 ? d : 1 }
export const cycleDay = () => CYCLE
/** Kunci periode (YYYY-MM = bulan tempat periode dimulai) untuk sebuah tanggal. */
export const periodOf = (date: string) => {
  const { y, m, d } = parseDate(date)
  if (CYCLE > 1 && d < CYCLE) return m === 1 ? `${y - 1}-12` : `${y}-${pad(m - 1)}`
  return `${y}-${pad(m)}`
}
export const currentPeriod = () => periodOf(today())
export const periodStart = (key: string) => `${key}-${pad(CYCLE)}`
/** Hari terakhir periode (inklusif). */
export const periodEnd = (key: string) => addDays(periodStart(shiftMonth(key, 1)), -1)
export const daysBetween = (a: string, b: string) => {
  const pa = parseDate(a), pb = parseDate(b)
  return Math.round((Date.UTC(pb.y, pb.m - 1, pb.d) - Date.UTC(pa.y, pa.m - 1, pa.d)) / 86_400_000)
}
/** Angka biasa dengan pemisah ribuan (tanpa Rp), mis. jumlah lot. */
export const num = (n: number) => new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 }).format(n || 0)
export const monthLabel = (m: string) => {
  const [y, mm] = m.split('-').map(Number)
  if (CYCLE === 1) return new Date(y, mm - 1, 1).toLocaleDateString(locale(), { month: 'long', year: 'numeric' })
  const s = parseDate(periodStart(m)), e = parseDate(periodEnd(m))
  const f = (p: { y: number; m: number; d: number }, year: boolean) =>
    new Date(p.y, p.m - 1, p.d).toLocaleDateString(locale(), { day: 'numeric', month: 'short', ...(year ? { year: 'numeric' } : {}) })
  return `${f(s, s.y !== e.y)} – ${f(e, true)}`
}
export const dateLabel = (s: string) => {
  const { y, m, d } = parseDate(s)
  return new Date(y, m - 1, d).toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' })
}
export const shiftMonth = (month: string, n: number) => addMonths(month + '-01', n, 1).slice(0, 7)
