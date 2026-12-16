import type { AppState, View } from '@/lib/types'

export type FeatureKey = 'budget' | 'goals' | 'loans' | 'investments' | 'recurring' | 'reports'

export const FEATURES: { key: FeatureKey; title: string; desc: string; view: View }[] = [
  { key: 'budget', title: 'Budget', desc: 'Bagi pemasukan ke pos 50/30/20 dan pantau pemakaiannya', view: 'budget' },
  { key: 'goals', title: 'Tujuan', desc: 'Target tabungan dengan progres', view: 'goals' },
  { key: 'loans', title: 'Hutang & piutang', desc: 'Catat siapa berhutang padamu dan kamu berhutang ke siapa', view: 'loans' },
  { key: 'investments', title: 'Investasi', desc: 'Pantau akun investasi dan dividen', view: 'investments' },
  { key: 'recurring', title: 'Tagihan & berulang', desc: 'Transaksi otomatis dan pengingat jatuh tempo', view: 'recurring' },
  { key: 'reports', title: 'Laporan', desc: 'Ringkasan bulanan, cetak dan ekspor', view: 'reports' },
]

/** View yang selalu tampil. */
export const CORE_VIEWS: View[] = ['dashboard', 'transactions', 'accounts', 'settings']

export const featureOfView = (v: View) => FEATURES.find(f => f.view === v)?.key

const DEFAULT_PCT: Record<string, number> = { need: 50, want: 20, sosial: 10, goal: 20 }

export type FeatureMap = Record<FeatureKey, boolean>
export type ExplicitFeatures = Partial<FeatureMap>

export function defaultFeatures(S: AppState): FeatureMap {
  const budgetBase = Object.keys(S.budgetBase ?? {}).length > 0
  const customPct = S.buckets.some(b => b.id in DEFAULT_PCT && b.pct !== DEFAULT_PCT[b.id])
  return {
    budget: budgetBase || customPct,
    goals: (S.goals ?? []).length > 0,
    loans: (S.loans ?? []).length > 0,
    investments: S.accounts.some(a => a.type === 'investment'),
    recurring: S.recurring.length > 0,
    reports: false,
  }
}

export function resolveFeatures(S: AppState, explicit: ExplicitFeatures): FeatureMap {
  return { ...defaultFeatures(S), ...explicit }
}
