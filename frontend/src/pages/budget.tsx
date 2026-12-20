import { ChevronRightIcon, InfoIcon, PiggyBankIcon } from 'lucide-react'
import { useState } from 'react'
import { Amount } from '@/components/amount'
import { BudgetHero } from '@/components/budget-hero'
import { CategoryBudget } from '@/components/category-budget'
import { barWidth, bucketStatus } from '@/components/dashboard/dash-utils'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { MonthPicker } from '@/components/month-picker'
import { PageHeader } from '@/components/page-header'
import { Segmented } from '@/components/segmented'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useApp } from '@/lib/app-context'
import { budgetCalc, categoryBudget } from '@/lib/calc'
import { useBudgetMode } from '@/lib/budget-mode'
import { useMonthSummary } from '@/lib/ledger'
import { currentPeriod, daysBetween, fmt, periodEnd, periodStart, today } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export default function BudgetPage() {
  const { S, month, user } = useApp()
  const { t } = useT()
  const [mode, setMode] = useBudgetMode(user?.id)
  const { summary } = useMonthSummary(month, S)
  const { base, manual, rows, sp } = budgetCalc(S, month, summary)
  const cb = categoryBudget(S, summary)
  const sum = S.buckets.reduce((s, b) => s + b.pct, 0)
  const [open, setOpen] = useState<Record<string, boolean>>({})

  const isNow = month === currentPeriod()
  const dim = daysBetween(periodStart(month), periodEnd(month)) + 1
  const pace = isNow ? Math.min((daysBetween(periodStart(month), today()) + 1) / dim, 1) * 100 : null

  const modeSwitch = (
    <div data-tour="budget-mode" className="flex flex-col gap-1.5">
      <Segmented<'bucket' | 'kategori'> value={mode} onChange={setMode} className="w-fit"
        options={[{ value: 'bucket', label: t('Bucket %') }, { value: 'kategori', label: t('Per kategori') }]} />
      <p className="text-xs text-muted-foreground">
        {mode === 'bucket' ? t('Bagi pemasukan ke bucket menurut persentase, lalu pantau tiap bucket.') : t('Beri batas bulanan langsung ke tiap kategori, tanpa pembagian persen.')}
      </p>
    </div>
  )
  const header = <PageHeader title={t('Budget')} actions={<MonthPicker />} />

  if (mode === 'kategori') {
    const note = base > 0 && cb.totalLimit > base ? t('Total batas kategori melebihi dasar budget.') : undefined
    return (
      <div className="flex flex-col gap-6">
        {header}
        {modeSwitch}
        <BudgetHero month={month} base={base} manual={manual} allocated={cb.totalLimit} spent={cb.totalSpent} pace={pace} note={note} />
        <CategoryBudget />
      </div>
    )
  }

  if (S.buckets.length === 0 || rows.length === 0) {
    return (
      <div className="flex flex-col gap-6">
        {header}
        {modeSwitch}
        <EmptyBox icon={PiggyBankIcon} title={t('Belum ada bucket')} description={t('Atur bucket budget di Pengaturan.')} />
      </div>
    )
  }

  const allocated = rows.reduce((s, r) => s + r.alloc, 0)
  const spent = rows.reduce((s, r) => s + r.spent, 0)
  const note = sum !== 100 ? t('Total persentase bucket {sum}%, idealnya 100%. Ubah di Pengaturan.', { sum }) : undefined

  return (
    <div className="flex flex-col gap-6">
      {header}
      {modeSwitch}
      <BudgetHero month={month} base={base} manual={manual} allocated={allocated} spent={spent} pace={pace} note={note} />

      <div data-tour="budget-buckets" className="grid gap-4 md:grid-cols-2">
        {rows.map(r => {
          const st = bucketStatus(r.bk.id, r.bk.name, r.spent, r.alloc)
          const isOpen = !!open[r.bk.id]
          let status = t('Aman'), chip = 'bg-income/10 text-income'
          if (base <= 0) { status = '—'; chip = 'bg-muted text-muted-foreground' }
          else if (st.tone === 'done') status = t('Target tercapai')
          else if (st.tone === 'over') { status = t('Melebihi {amount}', { amount: fmt(Math.abs(r.left)) }); chip = 'bg-expense/10 text-expense' }
          else if (st.tone === 'warn') { status = t('Hampir habis'); chip = 'bg-warn/15 text-warn' }
          const fill = st.tone === 'over' ? 'bg-expense' : st.tone === 'warn' ? 'bg-warn' : 'bg-brand'
          const cats = [...r.cats].sort((a, b) => (sp[b.id] || 0) - (sp[a.id] || 0))
          const maxC = Math.max(...cats.map(c => sp[c.id] || 0), 1)
          return (
            <section key={r.bk.id} className="flex flex-col gap-4 rounded-3xl bg-muted/50 p-5">
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-center gap-2">
                  <h2 className="font-medium">{t(r.bk.name)}</h2>
                  <span className="rounded-full bg-background/80 px-2 py-0.5 text-xs text-muted-foreground">{r.bk.pct}%</span>
                </div>
                <span className={cn('rounded-full px-2.5 py-1 text-xs font-medium', chip)}>{status}</span>
              </div>
              <div className="flex items-baseline justify-between gap-3">
                <Amount value={r.spent} className="text-2xl font-semibold tracking-tight" />
                <span className="num text-sm text-muted-foreground">{t('dari {amount}', { amount: fmt(r.alloc) })}</span>
              </div>
              <div className="relative h-2.5 rounded-full bg-background/80">
                <div className={cn('h-full rounded-full transition-all duration-700', st.savings ? 'bg-brand' : fill)} style={{ width: barWidth(st.pct) }} />
                {pace != null && !st.savings && <span aria-hidden title={t('Posisi seharusnya hari ini')} className="absolute -top-1 h-4.5 w-px bg-foreground/50" style={{ left: `${pace}%` }} />}
              </div>
              <button type="button" onClick={() => setOpen(o => ({ ...o, [r.bk.id]: !o[r.bk.id] }))}
                className="flex items-center gap-1 self-start text-xs text-muted-foreground transition-colors hover:text-foreground">
                <ChevronRightIcon className={cn('size-3.5 transition-transform', isOpen && 'rotate-90')} />
                {t('{n} kategori', { n: cats.length })} · {t('Sisa')} <Amount value={r.left} className={cn('ml-0.5', r.left < 0 && !st.savings && 'text-expense')} />
              </button>
              {isOpen && (
                <ul className="flex flex-col gap-2.5 border-t border-border/60 pt-3 animate-in fade-in slide-in-from-top-1 duration-200">
                  {cats.length ? cats.map(c => (
                    <li key={c.id} className="flex items-center gap-3 text-sm">
                      <span className="w-28 shrink-0 truncate text-muted-foreground">{t(c.name)}</span>
                      <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-background/80"><div className="h-full rounded-full bg-foreground/50" style={{ width: `${((sp[c.id] || 0) / maxC) * 100}%` }} /></div>
                      <Amount value={sp[c.id] || 0} className={cn('w-24 text-right', !sp[c.id] && 'text-muted-foreground')} />
                    </li>
                  )) : <li className="text-sm text-muted-foreground">{t('Belum ada kategori di bucket ini.')}</li>}
                </ul>
              )}
            </section>
          )
        })}
      </div>

      <Tooltip>
        <TooltipTrigger render={<span className="inline-flex w-fit cursor-help items-center gap-1.5 text-xs text-muted-foreground" />}>
          <InfoIcon className="size-3.5" />{t('Transfer ber-kategori ikut dihitung')}
        </TooltipTrigger>
        <TooltipContent className="max-w-64">
          {t('Transfer ke akun investasi dengan kategori bucket Goal dihitung sebagai pemakaian budget.')}
        </TooltipContent>
      </Tooltip>
    </div>
  )
}
