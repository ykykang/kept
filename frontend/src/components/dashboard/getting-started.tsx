import { CheckIcon, XIcon } from 'lucide-react'
import { useEffect } from 'react'
import { usePref } from '@/lib/prefs'
import { startTour } from '@/components/product-tour'
import { Button } from '@/components/ui/button'
import { useApp } from '@/lib/app-context'
import { useBudgetMode } from '@/lib/budget-mode'
import { useT } from '@/lib/i18n'
import type { PeriodSummary } from '@/lib/types'
import { cn } from '@/lib/utils'

interface Step { key: string; title: string; desc: string; done: boolean; cta: string; run: () => void }

/** List of first steps for new users. Disappears on its own when all are done, or when dismissed. */
export function GettingStarted({ month, summary, onActive }: { month: string; summary: PeriodSummary; onActive?: (active: boolean) => void }) {
  const { t } = useT()
  const { S, user, features, setView, openTxForm } = useApp()
  const [bmode] = useBudgetMode(user?.id)
  const [hidden, setHidden, ready] = usePref<boolean>('dashboard', 'startedHidden', false)

  const steps: Step[] = [
    { key: 'acc', title: 'Tambah akun', desc: 'Rekening, e-wallet, atau dompet tunai.', done: S.accounts.length > 0, cta: 'Tambah', run: () => setView('accounts') },
    { key: 'tx', title: 'Catat transaksi pertama', desc: 'Ketik di kolom atas, mis. “makan 25rb”.', done: S.transactionCount > 0, cta: 'Catat', run: () => openTxForm() },
    ...(features.budget ? [{ key: 'budget', title: 'Atur budget bulanan', desc: 'Batasi pengeluaran per kategori.', done: bmode === 'kategori' ? S.categories.some(c => c.limit > 0) : (S.budgetBase[month] > 0 || summary.budgetIncome > 0), cta: 'Atur', run: () => setView('budget') }] : []),
    ...(features.goals ? [{ key: 'goal', title: 'Buat tujuan tabungan', desc: 'Dana darurat, liburan, atau lainnya.', done: S.goals.length > 0, cta: 'Buat', run: () => setView('goals') }] : []),
    ...(features.recurring ? [{ key: 'rec', title: 'Tambah tagihan berulang', desc: 'Gaji, langganan, atau cicilan.', done: S.recurring.length > 0, cta: 'Tambah', run: () => setView('recurring') }] : []),
  ]
  const doneN = steps.filter(s => s.done).length
  const active = ready && !(hidden || doneN === steps.length)
  useEffect(() => { onActive?.(active) }, [active, onActive])
  if (!active) return null
  const nextKey = steps.find(s => !s.done)?.key
  const close = () => setHidden(true)

  return (
    <section className="flex flex-col gap-4 rounded-3xl bg-muted/50 p-5 md:p-6">
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="font-medium">{t('Mulai dari sini')}</h2>
          <p className="text-sm text-muted-foreground">{t('{done} dari {total} langkah selesai', { done: doneN, total: steps.length })} · <button type="button" onClick={() => startTour()} className="underline underline-offset-2 hover:text-foreground">{t('Lihat tur fitur')}</button></p>
        </div>
        <Button variant="ghost" size="icon-sm" className="-mt-1 -mr-2 text-muted-foreground" aria-label={t('Tutup')} onClick={close}><XIcon /></Button>
      </div>
      <div className="h-1.5 overflow-hidden rounded-full bg-background/80">
        <div className="h-full rounded-full bg-brand transition-all duration-700" style={{ width: `${(doneN / steps.length) * 100}%` }} />
      </div>
      <ul className="flex flex-col">
        {steps.map(s => (
          <li key={s.key} className={cn('flex items-center gap-3 rounded-xl py-2.5', s.key === nextKey && '-mx-3 bg-background/70 px-3')}>
            <span className={cn('flex size-6 shrink-0 items-center justify-center rounded-full border',
              s.done ? 'border-brand bg-brand text-white' : s.key === nextKey ? 'border-foreground/40' : 'border-border')}>
              {s.done && <CheckIcon className="size-3.5" />}
            </span>
            <div className="min-w-0 flex-1">
              <div className={cn('text-sm font-medium', s.done && 'text-muted-foreground line-through')}>{t(s.title)}</div>
              {!s.done && <div className="truncate text-xs text-muted-foreground">{t(s.desc)}</div>}
            </div>
            {!s.done && <Button size="sm" variant={s.key === nextKey ? 'default' : 'outline'} onClick={s.run}>{t(s.cta)}</Button>}
          </li>
        ))}
      </ul>
    </section>
  )
}
