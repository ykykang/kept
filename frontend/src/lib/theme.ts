import { BanknoteIcon, LandmarkIcon, SmartphoneIcon, TrendingUpIcon, type LucideIcon } from 'lucide-react'
import type { AccType } from '@/lib/types'

/** Ikon + warna lembut per jenis akun. Kelas ditulis penuh agar Tailwind mengenalinya. */
export const ACC_STYLE: Record<AccType, { icon: LucideIcon; chip: string }> = {
  bank: { icon: LandmarkIcon, chip: 'bg-bucket-need/12 text-bucket-need' },
  cash: { icon: BanknoteIcon, chip: 'bg-income/12 text-income' },
  ewallet: { icon: SmartphoneIcon, chip: 'bg-bucket-want/12 text-bucket-want' },
  investment: { icon: TrendingUpIcon, chip: 'bg-bucket-goal/15 text-bucket-goal' },
}

const FALLBACK = ['var(--bucket-need)', 'var(--bucket-want)', 'var(--bucket-sosial)', 'var(--bucket-goal)', 'var(--chart-5)']
const KNOWN: Record<string, string> = {
  need: 'var(--bucket-need)', want: 'var(--bucket-want)', sosial: 'var(--bucket-sosial)', goal: 'var(--bucket-goal)',
}
/** Warna (CSS var) untuk sebuah bucket; urutan dipakai bila id bukan bawaan. */
export const bucketColor = (id: string, index = 0) => KNOWN[id] ?? FALLBACK[index % FALLBACK.length]

/** Bucket bertipe tabungan: melebihi alokasi itu BAGUS, bukan masalah. */
export const isSavingsBucket = (id: string, name: string) => id === 'goal' || /goal|tabung|invest|saving/i.test(name)
