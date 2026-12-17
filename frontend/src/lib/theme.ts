import { BanknoteIcon, LandmarkIcon, SmartphoneIcon, TrendingUpIcon, type LucideIcon } from 'lucide-react'
import type { AccType } from '@/lib/types'

/** Icon + soft color per account type. Classes are written in full so Tailwind recognizes them. */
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
/** Color (CSS var) for a bucket; order is used when the id is not a default one. */
export const bucketColor = (id: string, index = 0) => KNOWN[id] ?? FALLBACK[index % FALLBACK.length]

/** Savings-type bucket: exceeding its allocation is GOOD, not a problem. */
export const isSavingsBucket = (id: string, name: string) => id === 'goal' || /goal|tabung|invest|saving/i.test(name)
