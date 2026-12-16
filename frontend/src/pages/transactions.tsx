import { useState } from 'react'
import { toast } from 'sonner'
import { CopyIcon, DownloadIcon, EllipsisIcon, PencilIcon, ReceiptTextIcon, RepeatIcon, SearchIcon, Trash2Icon, UploadIcon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { ImportDialog } from '@/components/import-dialog'
import { KvSelect } from '@/components/kv-select'
import { MonthPicker } from '@/components/month-picker'
import { PageHeader } from '@/components/page-header'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { Segmented } from '@/components/segmented'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { TRADE_TYPES, accCur, accName, bamt, catOf, inMonth, isAdjust } from '@/lib/calc'
import { dateLabel, today } from '@/lib/format'
import { deleteWithUndo } from '@/lib/undo'
import { tr, useT } from '@/lib/i18n'
import type { Tx } from '@/lib/types'

const TYPE_FILTERS = [
  { value: 'all', label: 'Semua' }, { value: 'expense', label: 'Keluar' },
  { value: 'income', label: 'Masuk' }, { value: 'transfer', label: 'Transfer' },
]

export default function TransactionsPage() {
  const { t } = useT()
  const { S, month, openTxForm } = useApp()
  const [acc, setAcc] = useState('all')
  const [type, setType] = useState('all')
  const [q, setQ] = useState('')
  const [imp, setImp] = useState(false)

  const inM = S.tx.filter(t => inMonth(t.date, month) && (acc === 'all' || t.acc === acc || t.to === acc))
  const inc = inM.filter(t => t.type === 'income' && !isAdjust(t)).reduce((s, t) => s + bamt(S, t), 0)
  const exp = inM.filter(t => t.type === 'expense' && !isAdjust(t)).reduce((s, t) => s + bamt(S, t), 0)

  const needle = q.trim().toLowerCase()
  const list = inM
    .filter(t => type === 'all' || t.type === type)
    .filter(t => !needle || [t.note, catOf(S, t.cat)?.name, t.itype, accName(S, t.acc), t.to ? accName(S, t.to) : '']
      .some(x => x && x.toLowerCase().includes(needle)))
    .sort((a, b) => b.date.localeCompare(a.date))

  const filtered = acc !== 'all' || type !== 'all' || needle !== ''
  const none = S.tx.length === 0
  const reset = () => { setAcc('all'); setType('all'); setQ('') }
  const accOptions = [{ value: 'all', label: t('Semua akun') }, ...S.accounts.map(a => ({ value: a.id, label: a.name }))]

  const exportCsv = () => {
    const esc = (v: string | number) => { const x = String(v); return /[",\n;]/.test(x) ? '"' + x.replace(/"/g, '""') + '"' : x }
    const rows = [[t('Tanggal'), t('Jenis'), t('Jumlah'), t('Akun'), t('Ke akun'), t('Kategori'), t('Jenis pemasukan'), t('Catatan')]]
    list.forEach(t => rows.push([t.date, t.type, String(t.amount), accName(S, t.acc), t.to ? accName(S, t.to) : '', catOf(S, t.cat)?.name ?? '', t.itype, t.note]))
    const blob = new Blob(['\ufeff' + rows.map(r => r.map(esc).join(',')).join('\n')], { type: 'text/csv;charset=utf-8' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob); a.download = `transaksi-${month}.csv`; a.click()
    URL.revokeObjectURL(a.href)
  }

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t('Transaksi')} actions={<>
        <Button variant="ghost" size="sm" className="hidden sm:inline-flex" onClick={exportCsv} disabled={!list.length}><DownloadIcon />{t('Ekspor CSV')}</Button>
        <Button variant="outline" onClick={() => setImp(true)}><UploadIcon />{t('Impor CSV')}</Button>
        <Button onClick={() => openTxForm()}>{t('Tambah transaksi')}</Button>
      </>} />
      <ImportDialog open={imp} onOpenChange={setImp} />

      {!none && <div className="flex flex-wrap items-center justify-between gap-3">
        <Segmented value={type} onChange={setType} options={TYPE_FILTERS.map(o => ({ ...o, label: t(o.label) }))} />
        <div className="flex flex-wrap items-center gap-2">
          <MonthPicker />
          <div className="relative w-full sm:w-64">
            <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input value={q} onChange={e => setQ(e.target.value)} placeholder={t('Cari catatan atau kategori')} aria-label={t('Cari transaksi')} className="rounded-lg pl-8" />
          </div>
          <KvSelect className="w-40" value={acc} onChange={setAcc} options={accOptions} />
        </div>
      </div>}

      {!none && <p className="text-xs text-muted-foreground">
        {t('Masuk')} <Amount value={inc} tone="income" /> · {t('Keluar')} <Amount value={exp} tone="expense" /> · {t('Selisih')} <Amount value={inc - exp} sign />
      </p>}

      <div>
        {list.length === 0 ? (
          <EmptyBox icon={ReceiptTextIcon} title={filtered ? t('Tidak ada yang cocok') : t('Belum ada transaksi')}
            description={filtered ? t('Coba ubah kata kunci atau filter.') : t('Catat pengeluaran atau pemasukan pertamamu.')}>
            {filtered
              ? <Button variant="outline" onClick={reset}>{t('Reset filter')}</Button>
              : <Button onClick={() => openTxForm()}>{t('Tambah transaksi')}</Button>}
          </EmptyBox>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="px-4">{t('Tanggal')}</TableHead>
                <TableHead className="px-4">{t('Keterangan')}</TableHead>
                <TableHead className="hidden px-4 sm:table-cell">{t('Akun')}</TableHead>
                <TableHead className="px-4 text-right">{t('Jumlah')}</TableHead>
                <TableHead className="w-12 px-2"><span className="sr-only">{t('Aksi')}</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>{list.map(t => <TxRow key={t.id} t={t} />)}</TableBody>
          </Table>
        )}
      </div>
    </div>
  )
}

function TxRow({ t }: { t: Tx }) {
  const { t: tl } = useT()
  const { S, openTxForm, mutate } = useApp()
  const c = catOf(S, t.cat)
  const accText = t.type === 'transfer' ? `${accName(S, t.acc)} → ${accName(S, t.to)}` : accName(S, t.acc)
  const adj = isAdjust(t)
  const title = TRADE_TYPES.includes(t.itype) ? tl(t.itype) : adj ? tl('Penyesuaian saldo') : t.type === 'income' ? (t.itype ? tl(t.itype) : tl('Pemasukan'))
    : t.type === 'expense' ? (c ? c.name : tl('Pengeluaran'))
    : tl('Transfer') + (c ? ' · ' + c.name : '')
  const edit = () => openTxForm({ id: t.id })
  const del = async () => {
    await deleteWithUndo({
      label: 'Transaksi', mutate,
      remove: () => api('DELETE', '/api/transactions/' + t.id),
      restore: () => api('POST', '/api/transactions', t),
    })
  }
  const repeat = async () => {
    let created: Tx | undefined
    const ok = await mutate(async () => {
      created = await api<Tx>('POST', '/api/transactions', { ...t, id: '', rid: '', date: today() })
    })
    if (!ok) return
    const id = created?.id
    toast.success(tl('Dicatat ulang'), {
      duration: 8000,
      action: id ? { label: tl('Urungkan'), onClick: () => { void mutate(() => api('DELETE', '/api/transactions/' + id), tr('Dibatalkan')) } } : undefined,
    })
  }
  return (
    <TableRow className="cursor-pointer hover:bg-muted/40" onClick={edit}>
      <TableCell className="px-4 py-3 text-muted-foreground">{dateLabel(t.date)}</TableCell>
      <TableCell className="max-w-0 min-w-40 px-4 py-3 whitespace-normal">
        <div className="flex items-center gap-1.5 font-medium">
          <span className={adj ? "truncate font-normal text-muted-foreground" : "truncate"}>{title}</span>
          {t.rid && <RepeatIcon className="size-3 shrink-0 text-muted-foreground" aria-label={tl('berulang')} />}
        </div>
        <div className="truncate text-xs text-muted-foreground">
          {t.note}{t.note && <span className="sm:hidden"> · </span>}<span className="sm:hidden">{accText}</span>
        </div>
      </TableCell>
      <TableCell className="hidden px-4 py-3 text-muted-foreground sm:table-cell">{accText}</TableCell>
      <TableCell className="px-4 py-3 text-right">
        {t.type === 'income' && <Amount value={t.amount} tone="income" sign cur={accCur(S, t.acc)} />}
        {t.type === 'expense' && <Amount value={-t.amount} tone="expense" cur={accCur(S, t.acc)} />}
        {t.type === 'transfer' && <Amount value={t.amount} className="text-muted-foreground" cur={accCur(S, t.acc)} />}
      </TableCell>
      <TableCell className="px-2 py-3 text-right" onClick={e => e.stopPropagation()}>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={tl('Aksi')} className="text-muted-foreground" />}><EllipsisIcon /></DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-auto min-w-36">
            <DropdownMenuItem onClick={edit}><PencilIcon />{tl('Edit')}</DropdownMenuItem>
            {!adj && <DropdownMenuItem onClick={repeat}><CopyIcon />{tl('Ulangi')}</DropdownMenuItem>}
            <DropdownMenuItem variant="destructive" onClick={del}><Trash2Icon />{tl('Hapus')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </TableCell>
    </TableRow>
  )
}
