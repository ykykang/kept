import { EmptyBox } from '@/components/dashboard/empty-box'
import { MoreHorizontalIcon, PencilIcon, PlusIcon, RepeatIcon, Trash2Icon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { accCur, accName, catOf, FREQS } from '@/lib/calc'
import { convert, dateLabel, fmt, parseDate, today } from '@/lib/format'
import { tr, useT } from '@/lib/i18n'
import type { Recurring } from '@/lib/types'
import { cn } from '@/lib/utils'

const EXAMPLES = [
  { label: 'Gaji bulanan', preset: { type: 'income', itype: 'Gaji', freq: 'monthly' } },
  { label: 'Tagihan internet', preset: { type: 'expense', note: 'Tagihan internet', freq: 'monthly' } },
  { label: 'Cicilan', preset: { type: 'expense', note: 'Cicilan', freq: 'monthly' } },
] as const

function daysUntil(date: string) {
  const a = parseDate(today()), b = parseDate(date)
  return Math.round((new Date(b.y, b.m - 1, b.d).getTime() - new Date(a.y, a.m - 1, a.d).getTime()) / 86400000)
}

function nextLabel(date: string) {
  const n = daysUntil(date)
  if (n < 0) return tr('Terlewat')
  if (n === 0) return tr('Hari ini')
  if (n === 1) return tr('Besok')
  if (n <= 30) return tr('Dalam {n} hari', { n })
  return dateLabel(date)
}

function recTitle(S: ReturnType<typeof useApp>['S'], r: Recurring) {
  return r.type === 'income' ? r.itype ? tr(r.itype) : tr('Pemasukan') : r.type === 'expense' ? (catOf(S, r.cat)?.name ? tr(catOf(S, r.cat)!.name) : tr('Pengeluaran')) : tr('Transfer')
}

function DueList({ items }: { items: Recurring[] }) {
  const { S, openTxForm } = useApp()
  const { t } = useT()
  const out = items.filter(r => r.type === 'expense').reduce((s, r) => s + convert(r.amount, accCur(S, r.acc)), 0)
  return (
    <section className="flex flex-col gap-2">
      <div className="flex items-baseline justify-between">
        <h2 className="text-sm font-medium">{t('Jatuh tempo ≤30 hari')}</h2>
        {out > 0 && <span className="text-xs text-muted-foreground">{t('Total pengeluaran')} <span className="num text-expense">{fmt(out)}</span></span>}
      </div>
      <ul className="flex flex-col divide-y border-y border-border/60">
        {items.map(r => (
          <li key={r.id} className="flex cursor-pointer items-center gap-3 px-2 py-3 text-sm hover:bg-muted/40"
            onClick={() => openTxForm({ rec: true, id: r.id })}>
            <div className="min-w-0 flex-1">
              <div className="truncate font-medium">{recTitle(S, r)}</div>
              <div className={cn('text-xs', daysUntil(r.next) < 0 ? 'text-expense' : 'text-muted-foreground')}>
                {nextLabel(r.next)} · {dateLabel(r.next)}
              </div>
            </div>
            <Amount value={r.amount} tone={r.type === 'transfer' ? 'none' : r.type} className="font-medium" cur={accCur(S, r.acc)} />
          </li>
        ))}
      </ul>
    </section>
  )
}

function RecRow({ r }: { r: Recurring }) {
  const { S, mutate, openTxForm } = useApp()
  const { t } = useT()
  const title = recTitle(S, r)
  const acc = r.type === 'transfer' ? `${accName(S, r.acc)} → ${accName(S, r.to)}` : accName(S, r.acc)
  const edit = () => openTxForm({ rec: true, id: r.id })
  const toggle = () =>
    mutate(() => api('PUT', '/api/recurring/' + r.id, { ...r, active: !r.active }), r.active ? t('Dijeda') : t('Diaktifkan'))
  const del = () => {
    if (!confirm(t('Hapus transaksi berulang "{title}"?', { title }))) return
    mutate(() => api('DELETE', '/api/recurring/' + r.id), t('Dihapus'))
  }
  return (
    <TableRow className="cursor-pointer" onClick={edit}>
      <TableCell className={cn(!r.active && 'text-muted-foreground')}>
        <div className="font-medium">{title}</div>
        {r.note && <div className="text-xs text-muted-foreground">{r.note}</div>}
        <div className="text-xs text-muted-foreground md:hidden">{t(FREQS[r.freq])} · {acc}</div>
      </TableCell>
      <TableCell className="hidden text-muted-foreground md:table-cell">{t(FREQS[r.freq])}</TableCell>
      <TableCell className="hidden text-muted-foreground md:table-cell">{acc}</TableCell>
      <TableCell className="hidden text-muted-foreground sm:table-cell">{r.active ? nextLabel(r.next) : '-'}</TableCell>
      <TableCell className="text-right">
        <Amount value={r.amount} tone={r.type === 'transfer' ? 'none' : r.type} className="font-medium" cur={accCur(S, r.acc)} />
      </TableCell>
      <TableCell onClick={e => e.stopPropagation()}>
        <Switch size="sm" checked={r.active} onCheckedChange={toggle} aria-label={r.active ? t('Jeda') : t('Aktifkan')} />
      </TableCell>
      <TableCell className="w-10 text-right" onClick={e => e.stopPropagation()}>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" className="text-muted-foreground" aria-label={t('Menu')} />}>
            <MoreHorizontalIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={edit}><PencilIcon />{t('Edit')}</DropdownMenuItem>
            <DropdownMenuItem variant="destructive" onClick={del}><Trash2Icon />{t('Hapus')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
    </TableRow>
  )
}

export default function RecurringPage() {
  const { S, openTxForm } = useApp()
  const { t } = useT()
  const due = S.recurring.filter(r => r.active && daysUntil(r.next) <= 30).sort((a, b) => a.next.localeCompare(b.next))
  const list = [...S.recurring].sort((a, b) => Number(b.active) - Number(a.active) || a.next.localeCompare(b.next))

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('Tagihan & berulang')}
        description={t('Dibuat otomatis saat jatuh tempo, termasuk yang terlewat.')}
        actions={<Button onClick={() => openTxForm({ rec: true })}><PlusIcon />{t('Berulang')}</Button>}
      />

      {list.length === 0 ? (
        <EmptyBox icon={RepeatIcon} title={t('Belum ada transaksi berulang')} description={t('Otomatiskan yang terjadi rutin, seperti gaji, tagihan, atau cicilan.')}>
          <div className="flex flex-wrap justify-center gap-2">
            <Button onClick={() => openTxForm({ rec: true })}><PlusIcon />{t('Berulang')}</Button>
            {EXAMPLES.map(e => (
              <Button key={e.label} variant="outline" onClick={() => openTxForm({ rec: true, preset: e.preset })}>
                {t(e.label)}
              </Button>
            ))}
          </div>
        </EmptyBox>
      ) : (
        <>
        {due.length > 0 && <DueList items={due} />}
        <section className="flex flex-col gap-2">
        <h2 className="text-sm font-medium">{t('Semua transaksi berulang')}</h2>
        <div>
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>{t('Transaksi')}</TableHead>
                <TableHead className="hidden md:table-cell">{t('Frekuensi')}</TableHead>
                <TableHead className="hidden md:table-cell">{t('Akun')}</TableHead>
                <TableHead className="hidden sm:table-cell">{t('Berikutnya')}</TableHead>
                <TableHead className="text-right">{t('Jumlah')}</TableHead>
                <TableHead>{t('Status')}</TableHead>
                <TableHead />
              </TableRow>
            </TableHeader>
            <TableBody>{list.map(r => <RecRow key={r.id} r={r} />)}</TableBody>
          </Table>
        </div>
        </section>
        </>
      )}
    </div>
  )
}
