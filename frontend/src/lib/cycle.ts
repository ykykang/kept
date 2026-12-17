import { useCallback } from 'react'
import { setCycleDay } from '@/lib/format'
import { usePref } from '@/lib/prefs'

/** Start day of the monthly period per user (1-28), stored on the server. 1 = calendar month. */
export function useCycleDay(_userId?: string | number) {
  const [raw, setRaw] = usePref<number>('general', 'cycleDay', 1)
  const day = Number.isInteger(raw) && raw >= 1 && raw <= 28 ? raw : 1
  const set = useCallback((d: number) => setRaw(d), [setRaw])
  setCycleDay(day) // read by the period functions across the app; idempotent
  return [day, set] as const
}
