import { ArrowDownToLineIcon, ArrowUpFromLineIcon, PencilIcon, RefreshCwIcon, PlusIcon, TrendingUpIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { Amount } from '@/components/amount'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { MoneyInput } from '@/components/form-bits'
import { PageHeader } from '@/components/page-header'
import { TradeDialog } from '@/components/trade-dialog'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { LOT, balances, isAdjust, portfolio, type Position } from '@/lib/calc'
import { dateLabel, fmt as fmtCur, num, today } from '@/lib/format'

/** Saham IDX selalu dalam rupiah. */
const fmt = (n: number) => fmtCur(n, 'IDR')
import { tr, useT } from '@/lib/i18n'
import type { InvEvent } from '@/lib/types'
import { cn } from '@/lib/utils'

const LEGACY_INCOME = ['dividen', 'capital gain', 'trading']
const lots = (qty: number) => num(qty / LOT)

/** Harga terakhir per saham: klik untuk memperbarui. */
function PriceCell({ p }: { p: Position }) {
  const { t } = useT()
  const { mutate } = useApp()
  const [open, setOpen] = useState(false)
  const [v, setV] = useState('')
  const save = async () => {
    const ok = await mutate(() => api('PUT', `/api/invest/prices/${p.ticker}`, { price: +v || 0, date: today() }), tr('Harga diperbarui'))
    if (ok) setOpen(false)
  }
  return (
    <Popover open={open} onOpenChange={o => { setOpen(o); if (o) setV(p.price != null ? String(p.price) : '') }}>
      <PopoverTrigger className="group inline-flex flex-col items-end rounded-md px-1.5 py-0.5 text-right outline-none hover:bg-background/70 focus-visible:ring-2 focus-visible:ring-ring" title={t('Update harga')}>
        {p.price != null
          ? <span className="num inline-flex items-center gap-1">{fmt(p.price)}<PencilIcon className="size-3 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100" /></span>
          : <span className="text-xs text-brand">{t('Isi harga')}</span>}
        {p.priceDate && <span className="text-[11px] text-muted-foreground">{dateLabel(p.priceDate)}</span>}
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 gap-3 p-4">
        <div>
          <p className="text-sm font-medium">{t('Harga terakhir')} {p.ticker}</p>
          <p className="mt-0.5 text-xs text-muted-foreground">{t('Per lembar, sesuai aplikasi sekuritas. Berlaku untuk semua akun yang memegang saham ini.')}</p>
        </div>
        <form className="flex flex-col gap-3" onSubmit={e => { e.preventDefault(); void save() }}>
          <MoneyInput cur="IDR" value={v} onChange={setV} autoFocus />
          <Button type="submit" size="sm">{t('Simpan')}</Button>
        </form>
      </PopoverContent>
    </Popover>
  )
}

const KIND_STYLE = { buy: 'bg-muted text-foreground', sell: 'bg-warn/15 text-warn', dividend: 'bg-income/10 text-income' } as const

export default function InvestmentsPage() {
  const { S, setView, mutate, openTxForm } = useApp()
  const { t } = useT()
  const [dlg, setDlg] = useState<{ acc?: string; ticker?: string; kind?: InvEvent['kind'] } | null>(null)
  const [all, setAll] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const accs = S.accounts.filter(a => a.type === 'investment')
  const cash = balances(S)
  const pf = portfolio(S)
  const year = new Date().getFullYear() + '-'

  // dividen & hasil lama yang dicatat manual sebagai pemasukan (bukan lewat portofolio)
  const linked = new Set(S.invEvents.map(e => e.txId))
  const legacy = S.tx.filter(x => x.type === 'income' && !isAdjust(x) && !linked.has(x.id) && x.date.startsWith(year) && accs.some(a => a.id === x.acc)
    && LEGACY_INCOME.includes((x.itype || '').trim().toLowerCase())).reduce((s, x) => s + x.amount, 0)

  const cashTotal = accs.reduce((s, a) => s + cash[a.id], 0)
  const stockTotal = accs.reduce((s, a) => s + (pf.byAcc[a.id]?.value ?? 0), 0)
  const costTotal = accs.reduce((s, a) => s + (pf.byAcc[a.id]?.cost ?? 0), 0)
  const unreal = stockTotal - costTotal
  const hasPrice = pf.open.some(p => p.price != null)
  const unrealPct = costTotal > 0 ? (unreal / costTotal) * 100 : 0
  const divYear = pf.positions.reduce((s, p) => s + p.divYear, 0) + legacy
  const divAll = pf.positions.reduce((s, p) => s + p.div, 0)
  const realized = pf.positions.reduce((s, p) => s + p.realized, 0)
  const total = cashTotal + stockTotal

  const refresh = async () => {
    setRefreshing(true)
    try {
      const r = await api<{ updated: unknown[]; failed: string[] }>('POST', '/api/invest/prices/refresh')
      await mutate(async () => {}, r.failed.length ? tr('{n} harga diperbarui, gagal: {list}', { n: r.updated.length, list: r.failed.join(', ') }) : tr('{n} harga diperbarui', { n: r.updated.length }))
    } catch (e) {
      await mutate(async () => { throw e })
    } finally { setRefreshing(false) }
  }

  const header = (
    <PageHeader title={t('Investasi')} description={t('Pantau saldo RDN, posisi saham, harga, dan dividen di tiap sekuritas.')}
      actions={accs.length > 0 && (
        <div className="flex items-center gap-2">
          {pf.open.length > 0 && <Button variant="outline" disabled={refreshing} onClick={() => void refresh()} title={t('Harga tertunda, bukan realtime')}><RefreshCwIcon className={cn(refreshing && 'animate-spin')} />{t('Perbarui harga')}</Button>}
          <Button onClick={() => setDlg({})}><PlusIcon />{t('Catat transaksi')}</Button>
        </div>
      )} />
  )

  if (!accs.length) {
    return (
      <div className="flex flex-col gap-6">
        {header}
        <EmptyBox icon={TrendingUpIcon} title={t('Belum ada akun sekuritas')} description={t('Buat akun bertipe Sekuritas (RDN) untuk tiap sekuritasmu, lalu catat saham yang kamu beli di sini.')}>
          <Button onClick={() => setView('accounts')}>{t('Ke halaman Akun')}</Button>
        </EmptyBox>
      </div>
    )
  }

  const accName = (id: string) => S.accounts.find(a => a.id === id)?.name ?? id
  const events = [...S.invEvents].reverse()
  const shown = all ? events : events.slice(0, 8)
  const del = async (e: InvEvent) => {
    if (!confirm(tr('Hapus catatan {kind} {ticker}? Kas RDN dikembalikan.', { kind: e.kind === 'buy' ? tr('beli') : e.kind === 'sell' ? tr('jual') : tr('dividen'), ticker: e.ticker }))) return
    await mutate(() => api('DELETE', '/api/invest/events/' + e.id), tr('Catatan dihapus'))
  }

  const stats: [string, React.ReactNode][] = [
    [t('Kas RDN'), <Amount cur="IDR" key="c" value={cashTotal} />],
    [t('Nilai saham'), <Amount cur="IDR" key="s" value={stockTotal} />],
    [t('Belum terealisasi'), hasPrice ? <span key="u" className={cn('num', unreal > 0 && 'text-emerald-200', unreal < 0 && 'text-rose-200')}>{unreal > 0 ? '+' : ''}{fmt(unreal)}{costTotal > 0 && <span className="ml-1 text-xs opacity-80">({unrealPct > 0 ? '+' : ''}{unrealPct.toFixed(1)}%)</span>}</span> : <span key="u" className="text-white/50">—</span>],
    [t('Dividen tahun ini'), <Amount cur="IDR" key="d" value={divYear} />],
  ]

  return (
    <div className="flex flex-col gap-6">
      {header}

      <section data-tour="invest-hero" className="relative flex flex-col gap-6 overflow-hidden rounded-3xl bg-[oklch(0.3_0.06_165)] p-6 text-white">
        <TrendingUpIcon aria-hidden strokeWidth={1.25} className="pointer-events-none absolute -right-8 -bottom-10 size-60 -rotate-6 text-white/[0.07]" />
        <div className="relative flex flex-col gap-1.5">
          <span className="text-sm text-white/65">{t('Total investasi (RDN + saham)')}</span>
          <Amount cur="IDR" value={total} className="text-4xl font-semibold tracking-tight" />
          {(realized !== 0 || divAll > 0) && (
            <span className="text-xs text-white/60">
              {realized !== 0 && <>{t('Untung terealisasi')} <span className="num">{realized > 0 ? '+' : ''}{fmt(realized)}</span></>}
              {realized !== 0 && divAll > 0 && ' · '}
              {divAll > 0 && <>{t('Total dividen')} <span className="num">{fmt(divAll)}</span></>}
            </span>
          )}
        </div>
        <div className="relative grid grid-cols-2 gap-4 border-t border-white/15 pt-4 sm:grid-cols-4">
          {stats.map(([l, v]) => (
            <div key={l} className="flex flex-col gap-0.5">
              <span className="text-xs text-white/60">{l}</span>
              <span className="text-sm font-medium">{v}</span>
            </div>
          ))}
        </div>
      </section>

      <div data-tour="invest-brokers" className="flex flex-col gap-4">
        {accs.map(a => {
          const rows = pf.open.filter(p => p.acc === a.id)
          const hold = pf.byAcc[a.id]
          const sub = (hold?.value ?? 0) + cash[a.id]
          return (
            <section key={a.id} className="flex flex-col gap-4 rounded-3xl bg-muted/50 p-5 md:p-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="flex flex-col gap-0.5">
                  <h2 className="font-medium">{a.name}</h2>
                  <Amount cur="IDR" value={sub} className="text-2xl font-semibold tracking-tight" />
                </div>
                <div className="flex items-center gap-5">
                  <div className="text-right text-xs text-muted-foreground">{t('Kas RDN')}<Amount cur="IDR" value={cash[a.id]} className={cn('block text-sm font-medium text-foreground', cash[a.id] < 0 && 'text-expense')} /></div>
                  <div className="text-right text-xs text-muted-foreground">{t('Saham')}<Amount cur="IDR" value={hold?.value ?? 0} className="block text-sm font-medium text-foreground" /></div>
                  <div className="flex items-center gap-1.5">
                    <Button size="sm" variant="outline" onClick={() => openTxForm({ preset: { type: 'transfer', to: a.id } })}><ArrowDownToLineIcon />{t('Top up')}</Button>
                    <Button size="sm" variant="outline" onClick={() => openTxForm({ preset: { type: 'transfer', acc: a.id } })}><ArrowUpFromLineIcon />{t('Tarik')}</Button>
                    <Button size="sm" onClick={() => setDlg({ acc: a.id })}><PlusIcon />{t('Catat saham')}</Button>
                  </div>
                </div>
              </div>

              {rows.length === 0 ? (
                <div className="flex flex-col items-start gap-2 rounded-2xl border border-dashed p-5">
                  <p className="text-sm text-muted-foreground">{t('Belum ada posisi saham di sekuritas ini.')}</p>
                  <Button size="sm" onClick={() => setDlg({ acc: a.id, kind: 'buy' })}>{t('Catat pembelian pertama')}</Button>
                </div>
              ) : (
                <div className="-mx-2 overflow-x-auto">
                  <table className="w-full min-w-[34rem] text-sm">
                    <thead>
                      <tr className="text-xs text-muted-foreground">
                        <th className="px-2 py-1.5 text-left font-normal">{t('Saham')}</th>
                        <th className="px-2 py-1.5 text-right font-normal">{t('Lot')}</th>
                        <th className="px-2 py-1.5 text-right font-normal">{t('Rata-rata')}</th>
                        <th className="px-2 py-1.5 text-right font-normal">{t('Harga')}</th>
                        <th className="px-2 py-1.5 text-right font-normal">{t('Nilai')}</th>
                        <th className="px-2 py-1.5 text-right font-normal">{t('Untung/rugi')}</th>
                        <th className="px-2 py-1.5 text-right font-normal">{t('Dividen')}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border/60">
                      {rows.map(p => (
                        <tr key={p.ticker} className="group">
                          <td className="px-2 py-2.5">
                            <button type="button" className="font-medium hover:underline" title={t('Catat transaksi')} onClick={() => setDlg({ acc: a.id, ticker: p.ticker })}>{p.ticker}</button>
                          </td>
                          <td className="num px-2 py-2.5 text-right">{lots(p.qty)}</td>
                          <td className="num px-2 py-2.5 text-right text-muted-foreground">{fmt(Math.round(p.avg))}</td>
                          <td className="px-2 py-2.5 text-right"><PriceCell p={p} /></td>
                          <td className="px-2 py-2.5 text-right"><Amount cur="IDR" value={p.value} /></td>
                          <td className="px-2 py-2.5 text-right">
                            {p.price == null ? <span className="text-muted-foreground">—</span> : (
                              <span className={cn('num', p.pl > 0 && 'text-income', p.pl < 0 && 'text-expense')}>
                                {p.pl > 0 ? '+' : ''}{fmt(Math.round(p.pl))}
                                <span className="block text-[11px] opacity-80">{p.plPct > 0 ? '+' : ''}{p.plPct.toFixed(1)}%</span>
                              </span>
                            )}
                          </td>
                          <td className="px-2 py-2.5 text-right">
                            {p.div > 0 ? <Amount cur="IDR" value={p.div} className="text-income" /> : <span className="text-muted-foreground">—</span>}
                            {p.divYear > 0 && p.divYear !== p.div && <span className="block text-[11px] text-muted-foreground">{t('{amount} tahun ini', { amount: fmt(p.divYear) })}</span>}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          )
        })}
      </div>

      {events.length > 0 && (
        <section data-tour="invest-history" className="flex flex-col rounded-3xl border px-5 py-4 md:px-6">
          <h2 className="text-sm font-medium text-muted-foreground">{t('Riwayat')}</h2>
          <ul className="divide-y divide-border/60">
            {shown.map(e => (
              <li key={e.id} className="group flex items-center gap-3 py-3 text-sm">
                <span className={cn('w-16 shrink-0 rounded-full px-2 py-0.5 text-center text-xs font-medium', KIND_STYLE[e.kind])}>
                  {e.kind === 'buy' ? t('Beli') : e.kind === 'sell' ? t('Jual') : t('Dividen')}
                </span>
                <div className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate font-medium">{e.ticker}{e.kind !== 'dividend' && <span className="font-normal text-muted-foreground"> · {lots(e.qty)} lot @ {fmt(e.price)}</span>}</span>
                  <span className="truncate text-xs text-muted-foreground">{dateLabel(e.date)} · {accName(e.acc)}{e.fee > 0 && ` · ${t('biaya')} ${fmt(e.fee)}`}{e.note && ` · ${e.note}`}</span>
                </div>
                <Amount cur="IDR" value={e.amount} className={cn('shrink-0', e.kind === 'buy' ? 'text-foreground' : 'text-income')} />
                <Button variant="ghost" size="icon-sm" aria-label={t('Hapus')} className="text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:text-destructive focus-visible:opacity-100" onClick={() => void del(e)}><Trash2Icon /></Button>
              </li>
            ))}
          </ul>
          {events.length > 8 && <button type="button" className="self-start pt-2 text-xs text-muted-foreground underline underline-offset-2 hover:text-foreground" onClick={() => setAll(v => !v)}>{all ? t('Tampilkan lebih sedikit') : t('Lihat semua ({n})', { n: events.length })}</button>}
        </section>
      )}

      {dlg && <TradeDialog key={`${dlg.acc}${dlg.ticker}${dlg.kind}`} acc={dlg.acc} ticker={dlg.ticker} kind={dlg.kind} open onClose={() => setDlg(null)} />}
    </div>
  )
}
