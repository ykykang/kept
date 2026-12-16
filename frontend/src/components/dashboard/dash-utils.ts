import { isSavingsBucket } from '@/lib/theme'
import { parseDate } from '@/lib/format'

export type BucketTone = 'ok' | 'warn' | 'over' | 'done'

/**
 * Status pemakaian bucket. Bucket tabungan/goal: melebihi 100% = target tercapai (bagus).
 * Bucket pengeluaran: >100% = melebihi, 80-100% = hampir habis.
 */
export function bucketStatus(id: string, name: string, spent: number, alloc: number) {
  const savings = isSavingsBucket(id, name)
  const pct = alloc > 0 ? (spent / alloc) * 100 : spent > 0 ? Infinity : 0
  const tone: BucketTone = savings
    ? pct >= 100 && alloc > 0 ? 'done' : 'ok'
    : pct > 100 ? 'over' : pct >= 80 ? 'warn' : 'ok'
  return { savings, pct, tone }
}

export const pctText = (p: number) => (Number.isFinite(p) ? `${Math.round(p)}%` : '—')
export const barWidth = (p: number) => `${Math.min(Number.isFinite(p) ? p : 100, 100)}%`

export const daysSince = (date: string) => {
  const { y, m, d } = parseDate(date)
  return Math.floor((Date.now() - new Date(y, m - 1, d).getTime()) / 86_400_000)
}
