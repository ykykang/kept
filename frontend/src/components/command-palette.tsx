import { useEffect, useState } from 'react'
import { ArrowDownLeftIcon, ArrowRightLeftIcon, ArrowUpRightIcon, FileUpIcon, HandCoinsIcon, LandmarkIcon, MoonIcon } from 'lucide-react'
import { visibleNav } from '@/components/app-sidebar'
import { ImportDialog } from '@/components/import-dialog'
import {
  Command, CommandDialog, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList, CommandSeparator,
} from '@/components/ui/command'
import { useApp } from '@/lib/app-context'
import { useT } from '@/lib/i18n'
import { accCur, accName, catOf } from '@/lib/calc'
import { toggleTheme } from '@/lib/dark'
import { dateLabel, fmt } from '@/lib/format'
import { fetchTxPage, txQuery } from '@/lib/ledger'
import type { Tx, TxType } from '@/lib/types'

export function CommandPalette() {
  const { t } = useT()
  const { S, paletteOpen, setPaletteOpen, setView, openTxForm, features } = useApp()
  const [q, setQ] = useState('')
  const [importing, setImporting] = useState(false)

  const run = (fn: () => void) => { setPaletteOpen(false); fn() }
  const txAction = (type: TxType) => run(() => openTxForm({ preset: { type } }))

  const loanAction = (dir: 'lent' | 'borrowed') => run(() => {
    setView('loans')
    setTimeout(() => window.dispatchEvent(new CustomEvent('open-loan-form', { detail: { dir } })), 50)
  })

  const needle = q.trim().toLowerCase()
  // the server searches notes, income types, category and account names; typing waits a moment before asking
  const [found, setFound] = useState<{ needle: string; items: Tx[] }>({ needle: '', items: [] })
  useEffect(() => {
    if (!needle) return
    let live = true
    const timer = setTimeout(() => {
      fetchTxPage(txQuery({ q: needle }), '', 8)
        .then(p => { if (live) setFound({ needle, items: p.items }) })
        .catch(() => { if (live) setFound({ needle, items: [] }) })
    }, 200)
    return () => { live = false; clearTimeout(timer) }
  }, [needle])
  const txs = needle && found.needle === needle ? found.items : []

  return (
    <>
      <CommandDialog open={paletteOpen} onOpenChange={o => { setPaletteOpen(o); if (!o) setQ('') }} title={t('Palet perintah')} description={t('Cari transaksi, akun, atau perintah')}>
        <Command>
        <CommandInput value={q} onValueChange={setQ} placeholder={t('Cari transaksi, akun, atau perintah…')} />
        <CommandList>
          <CommandEmpty>{t('Tidak ada hasil.')}</CommandEmpty>
          <CommandGroup heading={t('Aksi')}>
            <CommandItem value="aksi tambah pengeluaran" onSelect={() => txAction('expense')}><ArrowUpRightIcon />{t('Tambah pengeluaran')}</CommandItem>
            <CommandItem value="aksi tambah pemasukan" onSelect={() => txAction('income')}><ArrowDownLeftIcon />{t('Tambah pemasukan')}</CommandItem>
            <CommandItem value="aksi transfer" onSelect={() => txAction('transfer')}><ArrowRightLeftIcon />{t('Transfer')}</CommandItem>
            {features.loans && <>
              <CommandItem value="aksi catat pinjaman piutang aku meminjamkan" onSelect={() => loanAction('lent')}><HandCoinsIcon />{t('Catat pinjaman')}</CommandItem>
              <CommandItem value="aksi catat hutang aku berhutang" onSelect={() => loanAction('borrowed')}><HandCoinsIcon />{t('Catat hutang')}</CommandItem>
            </>}
            <CommandItem value="aksi impor csv" onSelect={() => run(() => setImporting(true))}><FileUpIcon />{t('Impor CSV')}</CommandItem>
            <CommandItem value="aksi tema gelap terang dark light" onSelect={() => run(toggleTheme)}><MoonIcon />{t('Ganti tema gelap/terang')}</CommandItem>
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup heading={t('Pindah ke')}>
            {visibleNav(features).map(n => (
              <CommandItem key={n.view} value={`pindah ${n.title} ${n.view}`} onSelect={() => run(() => setView(n.view))}>{n.icon}{t(n.title)}</CommandItem>
            ))}
          </CommandGroup>
          {S.accounts.length > 0 && (
            <CommandGroup heading={t('Akun')}>
              {S.accounts.map(a => (
                <CommandItem key={a.id} value={`akun ${a.name} ${a.id}`} onSelect={() => run(() => setView('accounts'))}><LandmarkIcon />{a.name}</CommandItem>
              ))}
            </CommandGroup>
          )}
          {txs.length > 0 && (
            <CommandGroup heading={t('Transaksi')}>
              {txs.map(t => (
                <CommandItem key={t.id} value={`transaksi ${t.id} ${needle}`} onSelect={() => run(() => openTxForm({ id: t.id, tx: t }))}>
                  <span className="min-w-0 flex-1 truncate">{t.note || catOf(S, t.cat)?.name || accName(S, t.acc)}</span>
                  <span className="text-xs text-muted-foreground">{dateLabel(t.date)}</span>
                  <span className="num text-xs">{fmt(t.amount, accCur(S, t.acc))}</span>
                </CommandItem>
              ))}
            </CommandGroup>
          )}
        </CommandList>
        <div className="flex items-center gap-3 border-t px-3 py-2 text-xs text-muted-foreground">
          <span><kbd className="rounded border bg-muted px-1">↑↓</kbd> {t('pilih')}</span>
          <span><kbd className="rounded border bg-muted px-1">↵</kbd> {t('buka')}</span>
          <span><kbd className="rounded border bg-muted px-1">esc</kbd> {t('tutup')}</span>
        </div>
      </Command>
      </CommandDialog>
      <ImportDialog open={importing} onOpenChange={setImporting} />
    </>
  )
}
