import { useEffect, useState } from 'react'
import { ChevronDownIcon, HandCoinsIcon, XIcon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { sheetContentClass } from '@/components/form-bits'
import { DeleteLoanDialog, LoanFormDialog, PayDialog } from '@/components/loan-dialogs'
import { PageHeader } from '@/components/page-header'
import { Segmented } from '@/components/segmented'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { accName, loanOutstanding, loanTotals } from '@/lib/calc'
import { dateLabel, fmt, parseDate } from '@/lib/format'
import { locale, tr, useT } from '@/lib/i18n'
import { daysUntil, dueText, groupByPerson, type PersonGroup } from '@/lib/loans'
import type { Loan } from '@/lib/types'
import { cn } from '@/lib/utils'

type Filter = 'all' | 'lent' | 'borrowed' | 'settled'
type Sub = { kind: 'pay' | 'delete'; loan: Loan } | { kind: 'form'; loan: Loan | null; dir?: 'lent' | 'borrowed' }

const dueShort = (d: string) => {
  const { y, m, d: dd } = parseDate(d)
  return new Date(y, m - 1, dd).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' })
}

function Progress({ paid, total }: { paid: number; total: number }) {
  const pct = total > 0 ? Math.min(100, (paid / total) * 100) : 0
  return (
    <div className="h-1.5 overflow-hidden rounded-full bg-muted">
      <div className="h-full rounded-full bg-brand" style={{ width: `${pct}%` }} />
    </div>
  )
}

function PersonDetail({ group, onClose, onSub }: { group: PersonGroup; onClose: () => void; onSub: (s: Sub) => void }) {
  const { t } = useT()
  const { S, mutate } = useApp()
  const payments = group.loans
    .flatMap(l => l.payments.map(p => ({ p, l })))
    .sort((a, b) => (b.p.date + b.p.id).localeCompare(a.p.date + a.p.id))
  const delPay = (l: Loan, id: string) => mutate(() => api('DELETE', `/api/loans/${l.id}/payments/${id}`), tr('Pembayaran dihapus'))

  return (
    <Dialog open onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader className="gap-1.5">
          <DialogTitle className="pr-8 text-lg font-medium">{group.name}</DialogTitle>
          <DialogDescription>
            {group.settled ? t('Semua pinjaman lunas.')
              : group.net > 0 ? <>{t('Berhutang padamu')} <Amount value={group.net} tone="income" className="font-medium" /></>
              : group.net < 0 ? <>{t('Kamu berhutang')} <Amount value={-group.net} tone="expense" className="font-medium" /></>
              : t('Saling impas.')}
          </DialogDescription>
        </DialogHeader>

        <div className="grid gap-3">
          {group.loans.map(l => {
            const left = loanOutstanding(l), lent = l.dir === 'lent'
            const late = left > 0 && !!l.due && daysUntil(l.due) < 0
            return (
              <div key={l.id} className="grid gap-3 rounded-xl border p-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="text-sm font-medium">{lent ? t('Aku meminjamkan') : t('Aku berhutang')} · <span className="num">{fmt(l.amount)}</span></div>
                    <div className="text-xs text-muted-foreground">{dateLabel(l.date)}{l.acc ? ` · ${accName(S, l.acc)}` : ''}</div>
                  </div>
                  <div className="text-right text-sm">
                    {left > 0 ? <Amount value={left} tone={lent ? 'income' : 'expense'} className="font-medium" /> : <span className="text-muted-foreground">{t('Lunas')}</span>}
                    <div className="text-xs text-muted-foreground">{t('sisa')}</div>
                  </div>
                </div>
                <Progress paid={l.paid} total={l.amount} />
                <div className="flex flex-wrap justify-between gap-x-3 text-xs text-muted-foreground">
                  <span>{t('Dibayar')} <span className="num">{fmt(l.paid)}</span></span>
                  {l.due && left > 0 && <span className={cn(late && 'text-expense')}>{t('Jatuh tempo')} {dueShort(l.due)} · {dueText(l.due).toLowerCase()}</span>}
                </div>
                {l.note && <p className="text-sm text-muted-foreground">{l.note}</p>}
                <div className="flex flex-wrap gap-2">
                  {left > 0 && <Button size="sm" onClick={() => onSub({ kind: 'pay', loan: l })}>{lent ? t('Terima bayar') : t('Bayar')}</Button>}
                  <Button size="sm" variant="outline" onClick={() => onSub({ kind: 'form', loan: l })}>{t('Edit')}</Button>
                  <Button size="sm" variant="ghost" className="text-destructive" onClick={() => onSub({ kind: 'delete', loan: l })}>{t('Hapus')}</Button>
                </div>
              </div>
            )
          })}
        </div>

        <div className="grid gap-1.5">
          <div className="text-sm text-muted-foreground">{t('Riwayat pembayaran')}</div>
          {payments.length === 0 ? <p className="py-1 text-sm text-muted-foreground">{t('Belum ada pembayaran.')}</p> : (
            <ul className="max-h-48 divide-y overflow-y-auto rounded-xl border text-sm">
              {payments.map(({ p, l }) => (
                <li key={p.id} className="flex items-center gap-3 px-3 py-2">
                  <div className="min-w-0 flex-1">
                    <div className="truncate">{dateLabel(p.date)} · {l.dir === 'lent' ? t('Diterima') : t('Dibayar')}</div>
                    {(p.note || p.acc) && <div className="truncate text-xs text-muted-foreground">{[p.acc && accName(S, p.acc), p.note].filter(Boolean).join(' · ')}</div>}
                  </div>
                  <Amount value={p.amount} />
                  <Button variant="ghost" size="icon-xs" className="text-muted-foreground" aria-label={t('Hapus pembayaran')} onClick={() => delPay(l, p.id)}><XIcon /></Button>
                </li>
              ))}
            </ul>
          )}
        </div>
        <Button variant="outline" onClick={() => onSub({ kind: 'form', loan: null, dir: group.loans[0]?.dir })}>{t('Catat pinjaman baru')}</Button>
      </DialogContent>
    </Dialog>
  )
}

export default function LoansPage() {
  const { S } = useApp()
  const { t } = useT()
  const [filter, setFilter] = useState<Filter>('all')
  const [open, setOpen] = useState<string | null>(null)
  const [sub, setSub] = useState<Sub | null>(null)

  useEffect(() => {
    const h = (e: Event) => {
      const dir = (e as CustomEvent<{ dir?: 'lent' | 'borrowed' }>).detail?.dir ?? 'lent'
      setSub({ kind: 'form', loan: null, dir })
    }
    window.addEventListener('open-loan-form', h)
    return () => window.removeEventListener('open-loan-form', h)
  }, [])

  const tot = loanTotals(S)
  const net = tot.lent - tot.borrowed
  const source = filter === 'lent' || filter === 'borrowed' ? S.loans.filter(l => l.dir === filter) : S.loans
  const groups = groupByPerson(source)
    .filter(g => (filter === 'settled' ? g.settled : !g.settled))
    .sort((a, b) => {
      if (a.nextDue !== b.nextDue) return !a.nextDue ? 1 : !b.nextDue ? -1 : a.nextDue < b.nextDue ? -1 : 1
      return a.name.localeCompare(b.name)
    })
  const current = open ? groupByPerson(S.loans).find(g => g.key === open) ?? null : null
  const newForm = (dir: 'lent' | 'borrowed') => setSub({ kind: 'form', loan: null, dir })

  const actions = (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button />}>{t('Catat pinjaman')}<ChevronDownIcon /></DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        <DropdownMenuItem onClick={() => newForm('lent')}>{t('Aku meminjamkan')}</DropdownMenuItem>
        <DropdownMenuItem onClick={() => newForm('borrowed')}>{t('Aku berhutang')}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t('Hutang & piutang')} actions={actions} />

      {S.loans.length === 0 ? (
        <div>
          <EmptyBox icon={HandCoinsIcon} title={t('Belum ada hutang atau piutang')} description={t('Catat uang yang kamu pinjamkan ke orang lain, atau yang kamu pinjam, supaya tidak lupa menagih atau membayar.')}>
            <div className="flex flex-wrap justify-center gap-2">
              <Button onClick={() => newForm('lent')}>{t('Aku meminjamkan')}</Button>
              <Button variant="outline" onClick={() => newForm('borrowed')}>{t('Aku berhutang')}</Button>
            </div>
          </EmptyBox>
        </div>
      ) : (
        <>
          <div className="grid gap-6 sm:grid-cols-2 sm:divide-x">
            <div className="sm:pr-6">
              <div className="text-sm text-muted-foreground">{t('Orang berhutang padamu')}</div>
              <Amount value={tot.lent} tone="income" className="mt-1 block text-2xl font-medium tracking-tight" />
            </div>
            <div className="sm:pl-6">
              <div className="text-sm text-muted-foreground">{t('Kamu berhutang')}</div>
              <Amount value={tot.borrowed} tone="expense" className="mt-1 block text-2xl font-medium tracking-tight" />
            </div>
          </div>
          <p className="-mt-2 text-sm text-muted-foreground">{t('Selisih bersih')} <Amount value={net} sign tone="auto" className="font-medium" /></p>

          <div className="overflow-x-auto">
            <Segmented value={filter} onChange={setFilter} options={[
              { value: 'all', label: t('Semua') }, { value: 'lent', label: t('Piutang') },
              { value: 'borrowed', label: t('Hutang') }, { value: 'settled', label: t('Lunas') },
            ]} />
          </div>

          {groups.length === 0 ? (
            <EmptyBox icon={HandCoinsIcon} title={filter === 'settled' ? t('Belum ada yang lunas') : t('Tidak ada yang belum lunas')}
              description={filter === 'settled' ? t('Pinjaman yang sudah lunas akan muncul di sini.') : t('Tidak ada pinjaman yang cocok dengan filter ini.')}>
              {filter !== 'all' && <Button variant="outline" onClick={() => setFilter('all')}>{t('Reset filter')}</Button>}
            </EmptyBox>
          ) : (
            <div className="flex flex-col divide-y border-y border-border/60">
              {groups.map(g => {
                const shown = filter === 'lent' ? g.lent : filter === 'borrowed' ? g.borrowed : Math.abs(g.net)
                const dir = filter === 'lent' ? 'lent' : filter === 'borrowed' ? 'borrowed' : g.net >= 0 ? 'lent' : 'borrowed'
                const late = !!g.nextDue && daysUntil(g.nextDue) < 0
                return (
                  <button key={g.key} type="button" onClick={() => setOpen(g.key)}
                    className="grid gap-3 px-2 py-4 text-left transition-colors outline-none hover:bg-muted/40 focus-visible:ring-3 focus-visible:ring-ring/50">
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <div className="truncate text-lg font-medium">{g.name}</div>
                        {!g.settled && (
                          <Badge variant="outline" className="mt-1">
                            {filter === 'all' && g.lent > 0 && g.borrowed > 0 && g.net === 0 ? t('Impas')
                              : dir === 'lent' ? t('Berhutang padamu') : t('Kamu berhutang')}
                          </Badge>
                        )}
                      </div>
                      <div className="text-right">
                        {g.settled ? <span className="text-sm text-muted-foreground">{t('Lunas')}</span>
                          : <Amount value={shown} tone={dir === 'lent' ? 'income' : 'expense'} className="text-lg font-medium" />}
                      </div>
                    </div>
                    <Progress paid={g.paid} total={g.total} />
                    <div className={cn('text-xs text-muted-foreground', late && 'text-expense')}>
                      {g.settled ? t('{n} pinjaman', { n: g.loans.length }) : g.nextDue ? `${dueText(g.nextDue)} · ${dueShort(g.nextDue)}` : t('Tanpa jatuh tempo')}
                    </div>
                  </button>
                )
              })}
            </div>
          )}
        </>
      )}

      {current && !sub && <PersonDetail group={current} onClose={() => setOpen(null)} onSub={setSub} />}
      {sub?.kind === 'form' && <LoanFormDialog key={sub.loan?.id ?? 'new' + sub.dir} loan={sub.loan} dir={sub.dir} onClose={() => setSub(null)} />}
      {sub?.kind === 'pay' && <PayDialog key={sub.loan.id} loan={sub.loan} onClose={() => setSub(null)} />}
      {sub?.kind === 'delete' && <DeleteLoanDialog key={sub.loan.id} loan={sub.loan} onClose={() => setSub(null)} />}
    </div>
  )
}
