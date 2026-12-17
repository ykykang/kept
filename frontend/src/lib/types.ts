export type AccType = 'bank' | 'cash' | 'ewallet' | 'investment'
export type TxType = 'income' | 'expense' | 'transfer'
export type Freq = 'daily' | 'weekly' | 'monthly' | 'yearly'

export interface Account {
  id: string; name: string; type: AccType; opening: number
  market: number | null; marketBase: number | null; marketDate: string | null
  /** receivable due date (YYYY-MM-DD or '') and note */
  due: string; note: string
  /** account currency (ISO code, e.g. IDR) */ currency: string
}
export interface Tx {
  id: string; type: TxType; date: string; amount: number
  acc: string; to: string; cat: string; itype: string; note: string; rid: string
  /** cross-currency transfer: amount received by the destination account (0 = same as amount) */ toAmount: number
  /** original amount when paid in a currency other than the account's (amount is already converted) */ origAmount: number; origCur: string
}
export interface Recurring {
  id: string; type: TxType; amount: number; acc: string; to: string; cat: string
  itype: string; note: string; freq: Freq; next: string; day: number; active: boolean
}
export interface Bucket { id: string; name: string; pct: number }
/** limit = monthly spending limit (0 = no limit) */
export interface Category { id: string; name: string; bucket: string; limit: number }
export interface LoanPayment { id: string; date: string; amount: number; acc: string; note: string }
/** lent = you lent money (receivable); borrowed = you owe money (debt). */
export interface Loan {
  id: string; person: string; dir: 'lent' | 'borrowed'; amount: number; date: string; due: string; note: string
  /** account used when the loan was created ('' = does not change account balance) */
  acc: string
  paid: number; payments: LoanPayment[]
}
export interface Goal {
  id: string; name: string; target: number; deadline: string
  /** id of the linked account ('' = use manual `saved`) */
  acc: string; saved: number; note: string
}
/** Portfolio record: stock buy/sell or dividend on an RDN account (an investment-type account). */
export interface InvEvent {
  id: string; kind: 'buy' | 'sell' | 'dividend'; acc: string; ticker: string; date: string
  /** shares */ qty: number; price: number; fee: number
  /** total money moved in the RDN */ amount: number; note: string; txId: string
}
export interface InvPrice { ticker: string; price: number; date: string }
export interface Snapshot { month: string; book: number; actual: number; cash: number; invest: number; recv: number }
export interface AppState {
  goals: Goal[]; snapshots: Snapshot[]; loans: Loan[]
  invEvents: InvEvent[]; invPrices: InvPrice[]
  accounts: Account[]; tx: Tx[]; recurring: Recurring[]
  buckets: Bucket[]; categories: Category[]; incomeTypes: string[]
  budgetBase: Record<string, number>
  /** user's base currency */ currency: string
  /** rates per 1 USD for all supported currencies */ fx: Record<string, number>
  fxManual: string[]; fxUpdated: string
}
export interface User { id: string; email: string; name: string; verified: boolean; plan: string }
export type View = 'dashboard' | 'transactions' | 'accounts' | 'loans' | 'investments' | 'budget' | 'goals' | 'recurring' | 'reports' | 'settings' | 'profile'
