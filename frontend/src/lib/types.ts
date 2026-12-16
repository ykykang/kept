export type AccType = 'bank' | 'cash' | 'ewallet' | 'investment'
export type TxType = 'income' | 'expense' | 'transfer'
export type Freq = 'daily' | 'weekly' | 'monthly' | 'yearly'

export interface Account {
  id: string; name: string; type: AccType; opening: number
  market: number | null; marketBase: number | null; marketDate: string | null
  /** jatuh tempo piutang (YYYY-MM-DD atau '') dan catatan */
  due: string; note: string
  /** mata uang akun (kode ISO, mis. IDR) */ currency: string
}
export interface Tx {
  id: string; type: TxType; date: string; amount: number
  acc: string; to: string; cat: string; itype: string; note: string; rid: string
  /** transfer antar mata uang: jumlah yang diterima akun tujuan (0 = sama dengan amount) */ toAmount: number
  /** nominal asli bila dibayar dalam mata uang lain dari akunnya (amount sudah dikonversi) */ origAmount: number; origCur: string
}
export interface Recurring {
  id: string; type: TxType; amount: number; acc: string; to: string; cat: string
  itype: string; note: string; freq: Freq; next: string; day: number; active: boolean
}
export interface Bucket { id: string; name: string; pct: number }
/** limit = batas pengeluaran bulanan (0 = tanpa batas) */
export interface Category { id: string; name: string; bucket: string; limit: number }
export interface LoanPayment { id: string; date: string; amount: number; acc: string; note: string }
/** lent = kamu meminjamkan (piutang); borrowed = kamu berhutang. */
export interface Loan {
  id: string; person: string; dir: 'lent' | 'borrowed'; amount: number; date: string; due: string; note: string
  /** akun yang dipakai saat pinjaman dibuat ('' = tidak mengubah saldo akun) */
  acc: string
  paid: number; payments: LoanPayment[]
}
export interface Goal {
  id: string; name: string; target: number; deadline: string
  /** id akun yang ditautkan ('' = pakai `saved` manual) */
  acc: string; saved: number; note: string
}
/** Catatan portofolio: beli/jual saham atau dividen di akun RDN (akun bertipe investasi). */
export interface InvEvent {
  id: string; kind: 'buy' | 'sell' | 'dividend'; acc: string; ticker: string; date: string
  /** lembar */ qty: number; price: number; fee: number
  /** total uang yang berpindah di RDN */ amount: number; note: string; txId: string
}
export interface InvPrice { ticker: string; price: number; date: string }
export interface Snapshot { month: string; book: number; actual: number; cash: number; invest: number; recv: number }
export interface AppState {
  goals: Goal[]; snapshots: Snapshot[]; loans: Loan[]
  invEvents: InvEvent[]; invPrices: InvPrice[]
  accounts: Account[]; tx: Tx[]; recurring: Recurring[]
  buckets: Bucket[]; categories: Category[]; incomeTypes: string[]
  budgetBase: Record<string, number>
  /** mata uang dasar user */ currency: string
  /** kurs per 1 USD untuk semua mata uang yang didukung */ fx: Record<string, number>
  fxManual: string[]; fxUpdated: string
}
export interface User { id: string; email: string; name: string; verified: boolean; plan: string }
export type View = 'dashboard' | 'transactions' | 'accounts' | 'loans' | 'investments' | 'budget' | 'goals' | 'recurring' | 'reports' | 'settings' | 'profile'
