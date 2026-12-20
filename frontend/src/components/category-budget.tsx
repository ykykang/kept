import { PencilIcon, PiggyBankIcon, XIcon } from 'lucide-react'
import { useState } from 'react'
import { Amount } from '@/components/amount'
import { barWidth } from '@/components/dashboard/dash-utils'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { MoneyInput } from '@/components/form-bits'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { budgetCalc, categoryBudget } from '@/lib/calc'
import { fmt } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { useMonthSummary } from '@/lib/ledger'
import type { Category } from '@/lib/types'
import { cn } from '@/lib/utils'

export const catTone = (pct: number) => (pct > 100 ? 'over' : pct >= 85 ? 'warn' : 'ok') as 'over' | 'warn' | 'ok'
export const toneBar = { over: 'bg-expense', warn: 'bg-warn', ok: 'bg-brand' } as const

/** One category row: usage bar and a limit that can be edited in place. */
function CatRow({ c, spent, limit, base, editing, onEdit, onDone }: { c: Category; spent: number; limit: number; base: number; editing: boolean; onEdit: () => void; onDone: () => void }) {
  const { t } = useT()
  const { mutate } = useApp()
  const [unit, setUnit] = useState<'rp' | '%'>('rp')
  const [v, setV] = useState(limit ? String(Math.round(limit)) : '')
  const [pv, setPv] = useState(limit && base > 0 ? String(Math.round((limit / base) * 1000) / 10) : '')
  const share = base > 0 && limit > 0 ? Math.round((limit / base) * 1000) / 10 : 0
  const draft = unit === '%' ? Math.round((base * (+pv || 0)) / 100) : +v || 0
  const save = async (val: number) => {
    const ok = await mutate(() => api('PUT', '/api/categories/' + c.id, { ...c, limit: val }), val > 0 ? t('Batas disimpan') : t('Batas dihapus'))
    if (ok) onDone()
  }
  const pct = limit > 0 ? (spent / limit) * 100 : 0
  const tone = catTone(pct)
  return (
    <div className="flex flex-col gap-2 py-3">
      <div className="flex items-center justify-between gap-3 text-sm">
        <span className="min-w-0 flex-1 truncate font-medium">{t(c.name)}</span>
        {editing ? (
          <form className="flex flex-wrap items-center justify-end gap-1.5" onSubmit={e => { e.preventDefault(); void save(draft) }}>
            <div className="inline-flex rounded-lg bg-muted p-0.5 text-xs">
              {(['rp', '%'] as const).map(u => (
                <button key={u} type="button" disabled={u === '%' && base <= 0} onClick={() => setUnit(u)}
                  className={cn('rounded-md px-2 py-1 font-medium transition-colors disabled:opacity-40', unit === u ? 'bg-background shadow-sm' : 'text-muted-foreground')}>{u === 'rp' ? 'Rp' : '%'}</button>
              ))}
            </div>
            {unit === 'rp'
              ? <div className="w-36"><MoneyInput value={v} onChange={setV} autoFocus /></div>
              : <div className="flex h-9 w-28 items-center gap-1 rounded-lg border px-3"><input autoFocus inputMode="decimal" value={pv} onChange={e => setPv(e.target.value.replace(/[^\d.,]/g, '').replace(',', '.'))} placeholder="0" className="num w-0 flex-1 bg-transparent text-sm font-medium outline-none" /><span className="text-sm text-muted-foreground">%</span></div>}
            {unit === '%' && <span className="num text-xs text-muted-foreground">= {fmt(draft)}</span>}
            <Button type="submit" size="sm">{t('Simpan')}</Button>
            {limit > 0 && <Button type="button" size="icon-sm" variant="ghost" aria-label={t('Hapus batas')} onClick={() => void save(0)}><XIcon /></Button>}
            <Button type="button" size="sm" variant="ghost" onClick={onDone}>{t('Batal')}</Button>
          </form>
        ) : limit > 0 ? (
          <button type="button" onClick={onEdit} className="group flex items-center gap-2 text-right">
            <span className="num"><Amount value={spent} className={tone === 'over' ? 'text-expense' : ''} /> <span className="text-muted-foreground">/ {fmt(limit)}</span>{share > 0 && <span className="ml-2 text-xs text-muted-foreground">· {t('{pct}% pemasukan', { pct: share })}</span>}</span>
            <PencilIcon className="size-3.5 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" />
          </button>
        ) : (
          <div className="flex items-center gap-3">
            <Amount value={spent} className={spent ? '' : 'text-muted-foreground'} />
            <Button size="sm" variant="outline" onClick={onEdit}>{t('Atur batas')}</Button>
          </div>
        )}
      </div>
      {limit > 0 && (
        <div className="flex items-center gap-3">
          <div className="h-2 flex-1 overflow-hidden rounded-full bg-muted">
            <div className={cn('h-full rounded-full transition-all duration-700', toneBar[tone])} style={{ width: barWidth(pct) }} />
          </div>
          <span className={cn('num w-28 text-right text-xs', tone === 'over' ? 'text-expense' : 'text-muted-foreground')}>
            {tone === 'over' ? t('Melebihi {amount}', { amount: fmt(spent - limit) }) : t('Sisa {amount}', { amount: fmt(limit - spent) })}
          </span>
        </div>
      )}
    </div>
  )
}

/** Per-category budget: each category has its own monthly limit, no percentage buckets. */
export function CategoryBudget() {
  const { S, month } = useApp()
  const { t } = useT()
  const [editing, setEditing] = useState('')
  const { summary } = useMonthSummary(month, S)
  const b = categoryBudget(S, summary)
  const { base } = budgetCalc(S, month, summary)
  if (S.categories.length === 0) {
    return <EmptyBox icon={PiggyBankIcon} title={t('Belum ada kategori')} description={t('Tambah kategori di Pengaturan, lalu beri batas di sini.')} />
  }
  return (
    <div className="flex flex-col gap-6">
      {b.rows.length > 0 && (
        <section data-tour="budget-cats" className="flex flex-col rounded-3xl bg-muted/50 px-5 py-4 md:px-6">
          <h2 className="text-sm font-medium text-muted-foreground">{t('Kategori dengan batas')}</h2>
          <div className="divide-y divide-border/60">
            {b.rows.map(r => <CatRow key={r.c.id + r.limit} c={r.c} spent={r.spent} limit={r.limit} base={base} editing={editing === r.c.id} onEdit={() => setEditing(r.c.id)} onDone={() => setEditing('')} />)}
          </div>
        </section>
      )}

      {b.free.length > 0 && (
        <section data-tour="budget-free" className="flex flex-col rounded-3xl border border-dashed px-5 py-4 md:px-6">
          <h2 className="text-sm font-medium text-muted-foreground">{b.rows.length ? t('Belum diberi batas') : t('Pilih kategori yang ingin dibatasi')}
            {b.freeSpent > 0 && <span className="ml-2 font-normal">· {t('pengeluaran {amount} belum dihitung', { amount: fmt(b.freeSpent) })}</span>}</h2>
          <div className="divide-y divide-border/60">
            {b.free.map(r => <CatRow key={r.c.id} c={r.c} spent={r.spent} limit={0} base={base} editing={editing === r.c.id} onEdit={() => setEditing(r.c.id)} onDone={() => setEditing('')} />)}
          </div>
        </section>
      )}
    </div>
  )
}
