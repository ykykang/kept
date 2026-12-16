import { useCallback } from 'react'
import { usePref } from '@/lib/prefs'

/** Cara budgeting: bucket persentase dari pemasukan, atau batas nominal per kategori. Disimpan di server. */
export type BudgetMode = 'bucket' | 'kategori'

export function useBudgetMode(_userId?: string | number) {
  const [raw, setRaw] = usePref<string>('budget', 'mode', 'bucket')
  const mode: BudgetMode = raw === 'kategori' ? 'kategori' : 'bucket'
  const set = useCallback((m: BudgetMode) => setRaw(m), [setRaw])
  return [mode, set] as const
}
