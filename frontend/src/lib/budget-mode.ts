import { useCallback } from 'react'
import { usePref } from '@/lib/prefs'

/** Budgeting mode: percentage buckets of income, or a nominal limit per category. Stored on the server. */
export type BudgetMode = 'bucket' | 'kategori'

export function useBudgetMode(_userId?: string | number) {
  const [raw, setRaw] = usePref<string>('budget', 'mode', 'bucket')
  const mode: BudgetMode = raw === 'kategori' ? 'kategori' : 'bucket'
  const set = useCallback((m: BudgetMode) => setRaw(m), [setRaw])
  return [mode, set] as const
}
