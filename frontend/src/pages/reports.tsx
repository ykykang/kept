import { ArrowDownIcon, ArrowUpIcon, DownloadIcon, PrinterIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Amount } from '@/components/amount'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { MonthPicker } from '@/components/month-picker'
import { PageHeader } from '@/components/page-header'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useApp } from '@/lib/app-context'
import { accCur, accName, bamt, catOf } from '@/lib/calc'
import { fmt, monthLabel, periodEnd, periodStart, shiftMonth } from '@/lib/format'
import { tr, useT } from '@/lib/i18n'
import { emptySummary, fetchAllTx, txQuery, useMonthSummary } from '@/lib/ledger'
import type { PeriodSummary } from '@/lib/types'
import { cn } from '@/lib/utils'
import { FileTextIcon } from 'lucide-react'

/** What a month's report shows, from the server's totals for the period. */
function summarize(sum: PeriodSummary) {
  const byType: Record<string, number> = {}
  for (const [k, v] of Object.entries(sum.incomeByType)) byType[k || 'Lainnya'] = (byType[k || 'Lainnya'] || 0) + v
  const { income, expense } = sum
  return { exp: sum.largest, income, expense, net: income - expense, rate: income > 0 ? ((income - expense) / income) * 100 : null, byCat: sum.expenseByCategory, byType }
}

function Delta({ cur, prev, goodUp = true }: { cur: number; prev: number; goodUp?: boolean }) {
  const { t: tl } = useT()
  void goodUp
  const d = cur - prev
  if (Math.abs(d) < 0.5) return <span className="text-xs text-muted-foreground">{tl('sama dengan bulan lalu')}</span>
  const Icon = d > 0 ? ArrowUpIcon : ArrowDownIcon
  return (
    <span className="num inline-flex items-center gap-0.5 text-xs text-muted-foreground">
      <Icon className="size-3" />{tl('{amount} vs bulan lalu', { amount: fmt(Math.abs(d)) })}
    </span>
  )
}

const csv = (v: string | number) => `"${String(v).replace(/"/g, '""')}"`

export default function ReportsPage() {
  const { S, month } = useApp()
  const { t: tl } = useT()
  const now = useMonthSummary(month, S, { top: 10 })
  const before = useMonthSummary(shiftMonth(month, -1), S)
  const cur = summarize(now.data ?? emptySummary)
  const prev = summarize(before.data ?? emptySummary)
  const loading = !now.ready || !before.ready || now.refreshing || before.refreshing
  const bucketOf = (catId: string) => {
    const c = catOf(S, catId)
    return c ? S.buckets.find(b => b.id === c.bucket)?.name ?? '' : ''
  }
  const catRows = Object.entries(cur.byCat).sort((a, b) => b[1] - a[1])
  const top = cur.exp
  const typeRows = Object.entries(cur.byType).sort((a, b) => b[1] - a[1])

  const exportCsv = async () => {
    let rows: string[]
    try {
      const all = await fetchAllTx(txQuery({ from: periodStart(month), to: periodEnd(month) }))
      rows = all.sort((a, b) => (a.date < b.date ? -1 : 1)).map(t =>
        [t.date, t.type, accName(S, t.acc), t.type === 'transfer' ? accName(S, t.to) : '', catOf(S, t.cat)?.name ?? '', t.itype, t.note, t.amount, accCur(S, t.acc)].map(csv).join(','))
    } catch (e) { toast.error(e instanceof Error ? e.message : tl('Gagal export')); return }
    const head = ['tanggal', 'jenis', 'akun', 'tujuan', 'kategori', 'jenis pemasukan', 'catatan', 'jumlah', 'mata uang'].map(h => tr(h))
    const blob = new Blob(['﻿' + [head.map(csv).join(','), ...rows].join('\n')], { type: 'text/csv;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = `${tr('transaksi')}-${month}.csv`
    a.click()
    URL.revokeObjectURL(a.href)
  }

  const cards = [
    { l: tl('Pemasukan'), n: <Amount value={cur.income} tone="income" />, d: <Delta cur={cur.income} prev={prev.income} /> },
    { l: tl('Pengeluaran'), n: <Amount value={cur.expense} tone="expense" />, d: <Delta cur={cur.expense} prev={prev.expense} /> },
    { l: tl('Selisih'), n: <Amount value={cur.net} sign tone="auto" />, d: <Delta cur={cur.net} prev={prev.net} /> },
    {
      l: tl('Tingkat tabungan'), n: <span className="num">{cur.rate == null ? '—' : `${Math.round(cur.rate)}%`}</span>,
      d: <span className="text-xs text-muted-foreground">{prev.rate == null ? tl('bulan lalu —') : tl('bulan lalu {pct}%', { pct: Math.round(prev.rate) })}</span>,
    },
  ]

  const wrap = ''
  const th = 'px-4'

  if (S.transactionCount === 0) {
    return (
      <div className="flex flex-col gap-8">
        <PageHeader title={tl('Laporan')} />
        <EmptyBox icon={FileTextIcon} title={tl('Belum ada data laporan')} description={tl('Laporan muncul setelah kamu mencatat transaksi pertama.')} />
      </div>
    )
  }

  return (
    <div aria-busy={loading} className={cn('flex flex-col gap-8 transition-opacity duration-200', loading && 'opacity-60')}>
      <PageHeader
        title={tl('Laporan')}
        description={monthLabel(month)}
        actions={
          <div className="flex flex-wrap items-center gap-2 print:hidden">
            <MonthPicker />
            <Button variant="outline" onClick={() => window.print()}><PrinterIcon />{tl('Cetak / PDF')}</Button>
            <Button variant="outline" onClick={exportCsv}><DownloadIcon />{tl('Ekspor CSV')}</Button>
          </div>
        }
      />

      <section className="grid grid-cols-2 gap-x-6 gap-y-6 lg:grid-cols-4 lg:divide-x">
        {cards.map(c => (
          <div key={c.l} className="flex flex-col gap-1.5 lg:pl-6 lg:first:pl-0">
            <span className="text-sm text-muted-foreground">{c.l}</span>
            <span className="text-2xl font-medium">{c.n}</span>
            {c.d}
          </div>
        ))}
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="font-medium">{tl('Pengeluaran per kategori')}</h2>
        <div className={wrap}>
          {catRows.length === 0 ? (
            <EmptyBox icon={FileTextIcon} title={tl('Belum ada pengeluaran')} description={tl('Tidak ada pengeluaran di bulan ini.')} />
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className={th}>{tl('Kategori')}</TableHead>
                  <TableHead className={`${th} hidden sm:table-cell`}>{tl('Bucket')}</TableHead>
                  <TableHead className={`${th} text-right`}>{tl('Jumlah')}</TableHead>
                  <TableHead className={`${th} min-w-28`}>{tl('% total')}</TableHead>
                  <TableHead className={`${th} hidden text-right md:table-cell`}>{tl('Bulan lalu')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {catRows.map(([id, v]) => {
                  const pct = cur.expense ? (v / cur.expense) * 100 : 0
                  return (
                    <TableRow key={id} className="hover:bg-muted/40">
                      <TableCell className="px-4 py-3">{catOf(S, id)?.name ? tl(catOf(S, id)!.name) : tl('Tanpa kategori')}</TableCell>
                      <TableCell className="hidden px-4 py-3 text-muted-foreground sm:table-cell">{bucketOf(id) ? tl(bucketOf(id)) : '—'}</TableCell>
                      <TableCell className="px-4 py-3 text-right"><Amount value={v} /></TableCell>
                      <TableCell className="px-4 py-3">
                        <div className="flex items-center gap-2">
                          <div className="h-1 w-16 overflow-hidden rounded-full bg-muted"><div className="h-full bg-foreground/60" style={{ width: `${pct}%` }} /></div>
                          <span className="num text-xs text-muted-foreground">{Math.round(pct)}%</span>
                        </div>
                      </TableCell>
                      <TableCell className="hidden px-4 py-3 text-right md:table-cell">
                        <Amount value={prev.byCat[id] || 0} className="text-muted-foreground" />
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          )}
        </div>
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="font-medium">{tl('Pengeluaran terbesar')}</h2>
        <div className={wrap}>
          {top.length === 0 ? (
            <EmptyBox icon={FileTextIcon} title={tl('Belum ada pengeluaran')} description={tl('Tidak ada pengeluaran di bulan ini.')} />
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className={th}>{tl('Tanggal')}</TableHead>
                  <TableHead className={th}>{tl('Keterangan')}</TableHead>
                  <TableHead className={`${th} hidden sm:table-cell`}>{tl('Akun')}</TableHead>
                  <TableHead className={`${th} text-right`}>{tl('Jumlah')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {top.map(t => (
                  <TableRow key={t.id} className="hover:bg-muted/40">
                    <TableCell className="px-4 py-3 text-muted-foreground">{t.date.slice(8)}/{t.date.slice(5, 7)}</TableCell>
                    <TableCell className="max-w-56 truncate px-4 py-3">{t.note || (catOf(S, t.cat)?.name ? tl(catOf(S, t.cat)!.name) : tl('Pengeluaran'))}</TableCell>
                    <TableCell className="hidden px-4 py-3 text-muted-foreground sm:table-cell">{accName(S, t.acc)}</TableCell>
                    <TableCell className="px-4 py-3 text-right"><Amount value={-bamt(S, t)} tone="expense" /></TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      </section>

      <section className="flex flex-col gap-4">
        <h2 className="font-medium">{tl('Pemasukan per jenis')}</h2>
        {typeRows.length === 0 ? (
          <EmptyBox icon={FileTextIcon} title={tl('Belum ada pemasukan')} description={tl('Tidak ada pemasukan di bulan ini.')} />
        ) : typeRows.map(([k, v]) => (
          <div key={k} className="flex flex-col gap-2">
            <div className="flex justify-between text-sm"><span>{tl(k)}</span><Amount value={v} tone="income" /></div>
            <div className="h-1.5 overflow-hidden rounded-full bg-muted"><div className="h-full rounded-full bg-brand" style={{ width: `${cur.income ? (v / cur.income) * 100 : 0}%` }} /></div>
          </div>
        ))}
      </section>
    </div>
  )
}
