import { useState } from 'react'
import { AlertCircleIcon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { Chip, FieldLabel, MoneyInput, MoreOptions, sheetContentClass } from '@/components/form-bits'
import { KvSelect } from '@/components/kv-select'
import { Segmented } from '@/components/segmented'
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription,
  AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { accountSelectGroups, loanOutstanding } from '@/lib/calc'
import { addDays, fmt, parseDate, today, ymd } from '@/lib/format'
import { tr, useT } from '@/lib/i18n'
import type { Loan } from '@/lib/types'

const NONE = 'none'

function FormError({ children }: { children: string }) {
  return (
    <p role="alert" className="flex items-center gap-1.5 text-sm text-destructive">
      <AlertCircleIcon className="size-4 shrink-0" />{children}
    </p>
  )
}

function useAccOptions() {
  const { S } = useApp()
  const { t } = useT()
  return { options: [{ value: NONE, label: t('Tidak mengubah saldo akun') }], groups: accountSelectGroups(S.accounts) }
}

/** Record/edit loan dialog. Mount with a key so state resets. */
export function LoanFormDialog({ loan, dir: initDir = 'lent', onClose }: { loan: Loan | null; dir?: 'lent' | 'borrowed'; onClose: () => void }) {
  const { S, mutate } = useApp()
  const { t } = useT()
  const [dir, setDir] = useState<'lent' | 'borrowed'>(loan?.dir ?? initDir)
  const [person, setPerson] = useState(loan?.person ?? '')
  const [amount, setAmount] = useState(loan ? String(Math.round(loan.amount)) : '')
  const [date, setDate] = useState(loan?.date || today())
  const [due, setDue] = useState(loan?.due ?? '')
  const [acc, setAcc] = useState(loan?.acc || NONE)
  const [note, setNote] = useState(loan?.note ?? '')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const accOptions = useAccOptions()

  const names = [...new Map(S.loans.map(l => [l.person.trim().toLowerCase(), l.person.trim()])).values()]
  const q = person.trim().toLowerCase()
  const suggestions = names.filter(n => n.toLowerCase() !== q && n.toLowerCase().includes(q)).slice(0, 6)

  const base = date || today()
  const endOfMonth = () => { const { y, m } = parseDate(base); return ymd(new Date(y, m, 0)) }

  const save = async () => {
    const amt = +amount
    if (!person.trim()) return setErr(tr('Nama orang wajib diisi'))
    if (!(amt > 0)) return setErr(tr('Jumlah harus lebih dari 0'))
    if (loan && amt < loan.paid) return setErr(tr('Jumlah tidak boleh di bawah yang sudah dibayar ({amount})', { amount: fmt(loan.paid) }))
    setErr(''); setBusy(true)
    const body = { person: person.trim(), amount: amt, date, due, note: note.trim(), acc: acc === NONE ? '' : acc }
    const ok = await mutate(
      () => loan ? api('PUT', '/api/loans/' + loan.id, body) : api('POST', '/api/loans', { ...body, dir }),
      loan ? tr('Pinjaman diperbarui') : dir === 'lent' ? tr('Piutang ke {name} dicatat', { name: body.person }) : tr('Hutang ke {name} dicatat', { name: body.person }))
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Dialog open onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader><DialogTitle className="pr-8 text-base font-medium">{loan ? t('Edit pinjaman') : t('Catat pinjaman')}</DialogTitle></DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save() }}>
          {!loan && (
            <Segmented className="flex w-full [&>button]:flex-1" value={dir} onChange={setDir}
              options={[{ value: 'lent', label: t('Aku meminjamkan') }, { value: 'borrowed', label: t('Aku berhutang') }]} />
          )}
          <div className="grid gap-2">
            <FieldLabel htmlFor="loan-person">{dir === 'lent' ? t('Dipinjamkan ke') : t('Berhutang ke')}</FieldLabel>
            <Input id="loan-person" value={person} onChange={e => setPerson(e.target.value)} autoFocus placeholder={t('Budi, Ibu...')} className="h-9" />
            {suggestions.length > 0 && !loan && (
              <div className="flex flex-wrap gap-1.5">
                {suggestions.map(n => <Chip key={n} onClick={() => setPerson(n)}>{n}</Chip>)}
              </div>
            )}
          </div>
          <div className="grid gap-2">
            <FieldLabel htmlFor="loan-amt">{t('Jumlah')}</FieldLabel>
            <MoneyInput id="loan-amt" value={amount} onChange={setAmount} />
          </div>
          <div className="grid gap-2">
            <FieldLabel htmlFor="loan-due" hint={t('opsional')}>{t('Jatuh tempo')}</FieldLabel>
            <Input id="loan-due" type="date" value={due} onChange={e => setDue(e.target.value)} className="h-9" />
            <div className="flex flex-wrap gap-1.5">
              <Chip onClick={() => setDue(addDays(base, 7))}>{t('+7 hari')}</Chip>
              <Chip onClick={() => setDue(addDays(base, 30))}>{t('+30 hari')}</Chip>
              <Chip onClick={() => setDue(endOfMonth())}>{t('Akhir bulan')}</Chip>
              {due && <Chip onClick={() => setDue('')}>{t('Hapus')}</Chip>}
            </div>
          </div>
          <MoreOptions defaultOpen={!!loan && (!!loan.acc || !!loan.note)}>
            <div className="grid gap-2">
              <FieldLabel htmlFor="loan-date">{t('Tanggal')}</FieldLabel>
              <Input id="loan-date" type="date" value={date} onChange={e => setDate(e.target.value)} className="h-9" />
            </div>
            <div className="grid gap-2">
              <FieldLabel hint={t('opsional')}>{dir === 'lent' ? t('Uang keluar dari akun') : t('Uang masuk ke akun')}</FieldLabel>
              <KvSelect value={acc} onChange={setAcc} {...accOptions} />
            </div>
            <div className="grid gap-2">
              <FieldLabel htmlFor="loan-note" hint={t('opsional')}>{t('Catatan')}</FieldLabel>
              <Input id="loan-note" value={note} onChange={e => setNote(e.target.value)} className="h-9" />
            </div>
          </MoreOptions>
          {err && <FormError>{err}</FormError>}
          <Button type="submit" className="h-10 w-full" disabled={busy}>{busy ? t('Menyimpan...') : t('Simpan')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** Receive payment (lent) / pay (borrowed) dialog; partial amounts allowed. */
export function PayDialog({ loan, onClose }: { loan: Loan; onClose: () => void }) {
  const { t } = useT()
  const { mutate } = useApp()
  const left = loanOutstanding(loan)
  const lent = loan.dir === 'lent'
  const [amount, setAmount] = useState(String(Math.round(left)))
  const [date, setDate] = useState(today())
  const [acc, setAcc] = useState(NONE)
  const [note, setNote] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const accOptions = useAccOptions()

  const save = async () => {
    const amt = +amount
    if (!(amt > 0)) return setErr(tr('Jumlah harus lebih dari 0'))
    if (amt > left + 0.5) return setErr(tr('Jumlah melebihi sisa ({amount})', { amount: fmt(left) }))
    setErr(''); setBusy(true)
    const ok = await mutate(
      () => api('POST', `/api/loans/${loan.id}/payments`, { date, amount: amt, acc: acc === NONE ? '' : acc, note: note.trim() }),
      lent ? tr('Pembayaran diterima') : tr('Pembayaran dicatat'))
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Dialog open onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader className="gap-1.5">
          <DialogTitle className="pr-8 text-base font-medium">{lent ? t('Terima bayar dari {name}', { name: loan.person }) : t('Bayar hutang ke {name}', { name: loan.person })}</DialogTitle>
          <DialogDescription>{t('Sisa')} <Amount value={left} className="font-medium text-foreground" />. {t('Boleh dibayar sebagian.')}</DialogDescription>
        </DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save() }}>
          <div className="grid gap-2">
            <FieldLabel htmlFor="pay-amt">{t('Jumlah')}</FieldLabel>
            <MoneyInput id="pay-amt" big value={amount} onChange={setAmount} autoFocus />
          </div>
          <MoreOptions>
            <div className="grid gap-2">
              <FieldLabel htmlFor="pay-date">{t('Tanggal')}</FieldLabel>
              <Input id="pay-date" type="date" value={date} onChange={e => setDate(e.target.value)} className="h-9" />
            </div>
            <div className="grid gap-2">
              <FieldLabel hint={t('opsional')}>{lent ? t('Uang masuk ke akun') : t('Uang keluar dari akun')}</FieldLabel>
              <KvSelect value={acc} onChange={setAcc} {...accOptions} />
            </div>
            <div className="grid gap-2">
              <FieldLabel htmlFor="pay-note" hint={t('opsional')}>{t('Catatan')}</FieldLabel>
              <Input id="pay-note" value={note} onChange={e => setNote(e.target.value)} className="h-9" />
            </div>
          </MoreOptions>
          {err && <FormError>{err}</FormError>}
          <Button type="submit" className="h-10 w-full" disabled={busy}>{busy ? t('Menyimpan...') : lent ? t('Terima bayar') : t('Bayar')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** Confirm loan deletion. */
export function DeleteLoanDialog({ loan, onClose }: { loan: Loan; onClose: () => void }) {
  const { t } = useT()
  const { mutate } = useApp()
  const [busy, setBusy] = useState(false)
  const del = async () => {
    setBusy(true)
    const ok = await mutate(() => api('DELETE', '/api/loans/' + loan.id), tr('Pinjaman dihapus'))
    setBusy(false)
    if (ok) onClose()
  }
  return (
    <AlertDialog open onOpenChange={o => { if (!o) onClose() }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t('Hapus pinjaman {amount} · {name}?', { amount: fmt(loan.amount), name: loan.person })}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('Pinjaman beserta seluruh riwayat pembayarannya dihapus. Transaksi terkait di akun juga ikut terhapus, sehingga saldo akun kembali seperti sebelum pinjaman dicatat.')}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('Batal')}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" disabled={busy} onClick={del}>{busy ? t('Menghapus...') : t('Hapus')}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
