import { useCallback } from 'react'
import { setCycleDay } from '@/lib/format'
import { usePref } from '@/lib/prefs'

/** Tanggal mulai periode bulanan per user (1-28), disimpan di server. 1 = bulan kalender. */
export function useCycleDay(_userId?: string | number) {
  const [raw, setRaw] = usePref<number>('general', 'cycleDay', 1)
  const day = Number.isInteger(raw) && raw >= 1 && raw <= 28 ? raw : 1
  const set = useCallback((d: number) => setRaw(d), [setRaw])
  setCycleDay(day) // dibaca fungsi periode di seluruh aplikasi; idempoten
  return [day, set] as const
}
