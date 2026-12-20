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
/** An account as the server reports it: plus its balance (RDN cash for investment accounts; stocks are not in it) and whether anything references it. */
export interface AccountView extends Account { balance: number; inUse: boolean }
export interface Tx {
  id: string; type: TxType; date: string; amount: number
  acc: string; to: string; cat: string; itype: string; note: string; rid: string
  /** cross-currency transfer: amount received by the destination account (0 = same as amount) */ toAmount: number
  /** original amount when paid in a currency other than the account's (amount is already converted) */ origAmount: number; origCur: string
  /** savings goal this money counts toward ('' or missing = none) */ goal?: string
}
export interface Recurring {
  id: string; type: TxType; amount: number; acc: string; to: string; cat: string
  itype: string; note: string; freq: Freq; next: string; day: number; active: boolean
  /** savings goal every generated transaction counts toward ('' or missing = none) */ goal?: string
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
  /** worked out by the server: money collected so far in the base currency (never below zero), and the number of transactions tagged with the goal */
  progress: number; deposits: number
}
/** Portfolio record: stock buy/sell or dividend on an RDN account (an investment-type account). */
export interface InvEvent {
  id: string; kind: 'buy' | 'sell' | 'dividend'; acc: string; ticker: string; date: string
  /** shares */ qty: number; price: number; fee: number
  /** total money moved in the RDN */ amount: number; note: string; txId: string
}
export interface InvPrice { ticker: string; price: number; date: string }
/** One stock position at one broker, worked out by the server. price is null until a price is entered (value then falls back to cost). */
export interface Position {
  acc: string; ticker: string
  /** shares held */ qty: number
  /** cost of the position still held */ cost: number; avg: number
  price: number | null; priceDate: string | null
  value: number; pl: number; plPct: number
  div: number; divYear: number; realized: number
}
/** What the server works out for a period (GET /api/v1/summary). All amounts are in the base currency. */
export interface PeriodSummary {
  income: number
  /** income without dividends (investment returns are not the salary a budget is based on) */ budgetIncome: number
  /** income per income type; income without a type is under '' */ incomeByType: Record<string, number>
  expense: number
  /** expenses and categorised transfers per category */ spentByCategory: Record<string, number>
  /** expenses only per category; uncategorised ones are under '' */ expenseByCategory: Record<string, number>
  /** expenses per day (YYYY-MM-DD) */ expenseByDay: Record<string, number>
  /** biggest expenses first */ largest: Tx[]
  /** days (YYYY-MM-DD, oldest first) on which something was recorded */ activeDays: string[]
  /** transactions in the period */ count: number
}
/** Wealth right now (stocks at the last price) and its monthly history (GET /api/v1/networth). */
export interface Networth { cash: number; invest: number; recv: number; total: number; snapshots: Snapshot[] }
/** Positions, events (newest first) and prices of the investments screen (GET /api/v1/investments). */
export interface Investments {
  positions: Position[]; open: Position[]
  byAcc: Record<string, { value: number; cost: number; pl: number }>
  events: InvEvent[]; prices: InvPrice[]
  /** this year's returns recorded by hand as plain income in a securities account */ legacyIncome: number
}
export interface Snapshot { month: string; book: number; actual: number; cash: number; invest: number; recv: number }
/**
 * What the app keeps in memory: the data that is bounded by what a person sets up by hand. Everything that grows
 * with history (transactions, investment events, month totals, net worth) is asked of the server by the screen that needs it.
 */
export interface AppState {
  goals: Goal[]; loans: Loan[]
  accounts: AccountView[]; recurring: Recurring[]
  buckets: Bucket[]; categories: Category[]; incomeTypes: string[]
  budgetBase: Record<string, number>
  /** how many transactions the user has in all */ transactionCount: number
  /** user's base currency */ currency: string
  /** rates per 1 USD for all supported currencies */ fx: Record<string, number>
  fxManual: string[]; fxUpdated: string
}
export interface User { id: string; email: string; name: string; verified: boolean; plan: string }
export type View = 'dashboard' | 'transactions' | 'accounts' | 'loans' | 'investments' | 'budget' | 'goals' | 'recurring' | 'reports' | 'settings' | 'profile'
