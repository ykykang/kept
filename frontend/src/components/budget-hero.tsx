import { PencilIcon, PiggyBankIcon } from 'lucide-react'
import { useState } from 'react'
import { Amount } from '@/components/amount'
import { MoneyInput } from '@/components/form-bits'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { fmt, monthLabel } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

/** Ubah dasar budget manual (mis. gaji yang direncanakan). Kosong = otomatis dari pemasukan. */
function BaseEditor({ month, manual, current }: { month: string; manual: boolean; current: number }) {
  const { t } = useT()
  const { mutate } = useApp()
  const [open, setOpen] = useState(false)
  const [v, setV] = useState(manual ? String(Math.round(current)) : '')
  const save = async (val: number) => {
    const ok = val > 0
      ? await mutate(() => api('PUT', `/api/budget-base/${month}`, { amount: val }), t('Dasar budget disimpan'))
      : await mutate(() => api('DELETE', `/api/budget-base/${month}`), t('Dasar budget direset'))
    if (ok) setOpen(false)
  }
  return (
    <Popover open={open} onOpenChange={o => { setOpen(o); if (o) setV(manual ? String(Math.round(current)) : '') }}>
      <PopoverTrigger data-tour="budget-base" className="inline-flex h-6 items-center gap-1 rounded-full bg-white/12 px-2.5 text-xs text-white/85 transition-colors outline-none hover:bg-white/20 focus-visible:ring-2 focus-visible:ring-white/60">
        <PencilIcon className="size-3" />{t('Ubah dasar')}
      </PopoverTrigger>
      <PopoverContent align="start" className="w-72 gap-3 p-4">
        <div>
          <p className="text-sm font-medium">{t('Dasar budget')}</p>
          <p className="mt-0.5 text-xs text-muted-foreground">{t('Kosongkan untuk memakai total pemasukan bulan ini. Isi untuk memakai gaji yang direncanakan.')}</p>
        </div>
        <form className="flex flex-col gap-3" onSubmit={e => { e.preventDefault(); void save(+v || 0) }}>
          <MoneyInput value={v} onChange={setV} autoFocus placeholder={t('Otomatis dari pemasukan')} />
          <div className="flex gap-2">
            <Button type="submit" size="sm" className="flex-1">{t('Simpan')}</Button>
            {manual && <Button type="button" size="sm" variant="outline" onClick={() => void save(0)}>{t('Reset')}</Button>}
          </div>
        </form>
      </PopoverContent>
    </Popover>
  )
}

/** Ringkasan utama halaman budget, dipakai kedua cara (bucket dan per kategori). */
export function BudgetHero({ month, base, manual, allocated, spent, pace, note }: {
  month: string; base: number; manual: boolean; allocated: number; spent: number; pace: number | null; note?: string
}) {
  const { t } = useT()
  const left = allocated - spent
  const pct = allocated > 0 ? (spent / allocated) * 100 : 0
  const over = left < 0 && allocated > 0
  const unalloc = base - allocated
  return (
    <section data-tour="budget-hero" className="relative flex flex-col gap-6 overflow-hidden rounded-3xl bg-[oklch(0.3_0.06_165)] p-6 text-white">
      <PiggyBankIcon aria-hidden strokeWidth={1.25} className="pointer-events-none absolute -right-8 -bottom-10 size-60 -rotate-12 text-white/[0.07]" />
      <div className="relative flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-1.5">
          <span className="text-sm text-white/65">{t('Dasar budget · {month}', { month: monthLabel(month) })}</span>
          <Amount value={base} className="text-4xl font-semibold tracking-tight" />
          <div className="mt-1 flex items-center gap-2">
            <span className="rounded-full bg-white/12 px-2.5 py-1 text-xs text-white/75">{manual ? t('Manual') : t('Pemasukan aktual, tanpa dividen')}</span>
            <BaseEditor month={month} manual={manual} current={base} />
          </div>
        </div>
        {allocated > 0 && (
          <div className="text-right">
            <span className="text-sm text-white/65">{over ? t('Melebihi') : t('Sisa')}</span>
            <Amount value={Math.abs(left)} className={cn('block text-2xl font-semibold tracking-tight', over && 'text-rose-200')} />
          </div>
        )}
      </div>

      {allocated > 0 && (
        <div className="relative flex flex-col gap-2">
          <div className="relative h-2.5 overflow-hidden rounded-full bg-white/15">
            <div className={cn('h-full rounded-full transition-all duration-700', over ? 'bg-rose-300' : 'bg-white')} style={{ width: `${Math.min(pct, 100)}%` }} />
          </div>
          {pace != null && <span aria-hidden className="absolute -top-1 h-4.5 w-px bg-white/70" style={{ left: `${pace}%` }} title={t('Posisi seharusnya hari ini')} />}
          <div className="flex justify-between text-xs text-white/60">
            <span>{t('{pct}% terpakai', { pct: Math.round(pct) })}</span>
            {pace != null && <span>{t('Seharusnya {pct}% hari ini', { pct: Math.round(pace) })}</span>}
          </div>
        </div>
      )}

      <div className="relative grid grid-cols-3 gap-3 border-t border-white/15 pt-4">
        {[
          [t('Dialokasikan'), fmt(allocated), ''],
          [t('Terpakai'), fmt(spent), ''],
          [unalloc >= 0 ? t('Belum dialokasikan') : t('Alokasi melebihi dasar'), fmt(Math.abs(unalloc)), unalloc < 0 ? 'text-rose-200' : ''],
        ].map(([l, v, c]) => (
          <div key={l} className="flex flex-col gap-0.5">
            <span className="text-xs text-white/60">{l}</span>
            <span className={cn('num text-sm font-medium', c)}>{v}</span>
          </div>
        ))}
      </div>
      {note && <p className="relative -mt-2 rounded-xl bg-white/10 px-3 py-2 text-xs text-white/80">{note}</p>}
    </section>
  )
}
