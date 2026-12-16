import { shell } from './shell'
import { dashboard } from './dashboard'
import { transactions } from './transactions'
import { forms } from './forms'
import { money } from './money'
import { planning } from './planning'
import { settings } from './settings'
import { landing } from './landing'

/** Kamus Indonesia → Inggris. Kunci = teks Indonesia persis seperti di kode. */
export const en: Record<string, string> = { ...shell, ...dashboard, ...transactions, ...forms, ...money, ...planning, ...settings, ...landing,
  // keputusan akhir untuk kunci yang dipakai di beberapa konteks
  Kategori: 'Category', Akun: 'Accounts', 'Jenis pemasukan': 'Income type', Lanjut: 'Continue', Alokasi: 'Allocation',
  Pengeluaran: 'Expenses', Transaksi: 'Transactions', Selisih: 'Net', Investasi: 'Investments',
  'Reset filter': 'Reset filters', 'Terlalu sering. Coba lagi beberapa saat lagi.': 'Too many requests. Try again in a moment.',
}
