import { useState } from 'react'
import { AlertCircleIcon, Trash2Icon } from 'lucide-react'
import { CardPreview, ThemeGrid } from '@/components/card-theme-picker'
import { Chip, FieldLabel, MoneyInput, MoreOptions, sheetContentClass } from '@/components/form-bits'
import { Amount } from '@/components/amount'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { ACC_TYPES, balances } from '@/lib/calc'
import { CURRENCIES, fmt, numStr, today } from '@/lib/format'
import { tr, useT } from '@/lib/i18n'
import { defaultTheme, themeById, useCardThemes } from '@/lib/card-themes'
import { ACC_STYLE } from '@/lib/theme'
import type { Account, AccType } from '@/lib/types'

const typeEntries = Object.entries(ACC_TYPES) as [AccType, (typeof ACC_TYPES)[AccType]][]

function FormError({ children }: { children: string }) {
  return (
    <p role="alert" className="flex items-center gap-1.5 text-sm text-destructive">
      <AlertCircleIcon className="size-4 shrink-0" />{children}
    </p>
  )
}

/** Add/edit account dialog. Mount with a key so state resets. */
export function AccountFormDialog({ account, open, onClose }: { account: Account | null; open: boolean; onClose: () => void }) {
  const { t } = useT()
  const { S, mutate, user } = useApp()
  const [themes, setTheme] = useCardThemes(user?.id)
  const [pick, setPick] = useState<string | null>(null)
  const [name, setName] = useState(account?.name ?? '')
  const [type, setType] = useState<AccType>(account?.type ?? 'bank')
  const [currency, setCurrency] = useState(account?.currency || S.currency)
  // currency is locked once the account is in use (old amounts are not converted); IDX brokers are always IDR
  const used = !!account && (S.tx.some(x => x.acc === account.id || x.to === account.id) || S.recurring.some(r => r.acc === account.id || r.to === account.id) || S.invEvents.some(e => e.acc === account.id))
  const cur = type === 'investment' ? 'IDR' : currency
  const [opening, setOpening] = useState(account && account.opening ? numStr(account.opening, account.currency) : '')
  const [note, setNote] = useState(account?.note ?? '')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  const curTheme = themeById(pick ?? (account ? themes[account.id] : undefined)) ?? defaultTheme(account?.id ?? 'new', type)

  const save = async () => {
    if (!name.trim()) return setErr(tr('Nama wajib diisi'))
    setErr(''); setBusy(true)
    const o = { name: name.trim(), type, opening: +opening || 0, due: '', note: note.trim(), currency: cur }
    let newId = ''
    const ok = await mutate(
      async () => {
        if (account) return api('PUT', '/api/accounts/' + account.id, { ...account, ...o })
        const r = await api<{ id?: string }>('POST', '/api/accounts', o)
        newId = r?.id ?? ''
      },
      account ? tr('Akun diperbarui') : tr('Akun ditambahkan'))
    if (ok && (pick || !account) && (account?.id ?? newId)) setTheme(account?.id ?? newId, pick ?? curTheme.id)
    setBusy(false)
    if (ok) onClose()
  }
  const del = async () => {
    if (!account || !confirm(tr('Hapus akun "{name}"?', { name: account.name }))) return
    setBusy(true)
    const ok = await mutate(() => api('DELETE', '/api/accounts/' + account.id), tr('Akun dihapus'))
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Dialog open={open} onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader><DialogTitle className="pr-8 text-base font-medium">{account ? t('Edit akun') : t('Akun baru')}</DialogTitle></DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save() }}>
          <div className="grid gap-2">
            <FieldLabel>{t('Jenis')}</FieldLabel>
            <div className="flex flex-wrap gap-1.5">
              {typeEntries.map(([v, ty]) => {
                const Icon = ACC_STYLE[v].icon
                return <Chip key={v} active={type === v} onClick={() => setType(v)}><Icon />{t(ty.label)}</Chip>
              })}
            </div>
          </div>
          <div className="grid gap-2">
            <FieldLabel htmlFor="acc-name">{t('Nama akun')}</FieldLabel>
            <Input id="acc-name" value={name} onChange={e => setName(e.target.value)} autoFocus
              placeholder={t('BCA, Dompet, Stockbit...')}
              className="h-9" />
          </div>
          <div className="grid gap-2">
            <FieldLabel>{t('Desain kartu')}</FieldLabel>
            <CardPreview theme={curTheme} name={name.trim()} label={t(ACC_TYPES[type].label)} />
            <ThemeGrid value={curTheme.id} onChange={setPick} />
          </div>
          <div className="grid gap-2">
            <FieldLabel htmlFor="acc-open" hint={t('boleh negatif')}>{t('Saldo awal')}</FieldLabel>
            <MoneyInput id="acc-open" allowNegative value={opening} onChange={setOpening} cur={cur} />
          </div>
          <div className="grid gap-2">
            <FieldLabel htmlFor="acc-cur" hint={type === 'investment' ? t('saham IDX memakai IDR') : used ? t('terkunci, sudah ada transaksi') : undefined}>{t('Mata uang')}</FieldLabel>
            <Select value={cur} onValueChange={v => { if (v) setCurrency(v) }} disabled={used || type === 'investment'}>
              <SelectTrigger id="acc-cur" className="h-9 w-full"><SelectValue>{(v: string) => `${v} · ${CURRENCIES.find(c => c.code === v)?.name ?? ''}`}</SelectValue></SelectTrigger>
              <SelectContent>{CURRENCIES.map(c => <SelectItem key={c.code} value={c.code}>{c.code} · {c.name}</SelectItem>)}</SelectContent>
            </Select>
          </div>
          <MoreOptions defaultOpen={!!account?.note}>
            <div className="grid gap-2">
              <FieldLabel htmlFor="acc-note">{t('Catatan')}</FieldLabel>
              <Input id="acc-note" value={note} onChange={e => setNote(e.target.value)} className="h-9" />
            </div>
          </MoreOptions>
          {err && <FormError>{err}</FormError>}
          <div className="flex items-center gap-2">
            {account && (
              <Button type="button" variant="outline" size="icon-lg" className="size-10 text-destructive" aria-label={t('Hapus akun')} onClick={del} disabled={busy}>
                <Trash2Icon />
              </Button>
            )}
            <Button type="submit" className="h-10 flex-1" disabled={busy}>{busy ? t('Menyimpan...') : t('Simpan')}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** Adjust balance dialog: enter the real balance, the difference is recorded as an adjustment transaction. */
export function AdjustDialog({ account, open, onClose }: { account: Account; open: boolean; onClose: () => void }) {
  const { t } = useT()
  const { S, mutate } = useApp()
  const cur = balances(S)[account.id] ?? 0
  const [v, setV] = useState('')
  const [date, setDate] = useState(today())
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const diff = v !== '' && v !== '-' ? +v - cur : null

  const save = async () => {
    if (v === '' || v === '-' || isNaN(+v)) return setErr(tr('Isi saldo sebenarnya'))
    setErr(''); setBusy(true)
    const ok = await mutate(
      () => api('POST', `/api/accounts/${account.id}/adjust`, { balance: +v, date }),
      diff === 0 ? tr('Saldo sudah sesuai') : tr('Saldo disesuaikan'))
    setBusy(false)
    if (ok) onClose()
  }
  return (
    <Dialog open={open} onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader className="gap-1.5">
          <DialogTitle className="pr-8 text-base font-medium">{t('Sesuaikan saldo')} · {account.name}</DialogTitle>
          <DialogDescription>
            {t('Saldo di aplikasi')} <span className="num font-medium text-foreground">{fmt(cur, account.currency)}</span>. {t('Selisihnya dicatat sebagai penyesuaian, bukan pemasukan atau pengeluaran.')}
          </DialogDescription>
        </DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save() }}>
          <div className="grid gap-2">
            <FieldLabel htmlFor="adj-val">{t('Saldo sebenarnya sekarang')}</FieldLabel>
            <MoneyInput id="adj-val" big allowNegative value={v} onChange={setV} autoFocus cur={account.currency} />
            {diff != null && (
              <p className="text-sm text-muted-foreground">
                {diff === 0 ? t('Sudah sesuai, tidak ada selisih.') : <>{t('Selisih')} <Amount value={diff} tone="auto" sign cur={account.currency} /></>}
              </p>
            )}
          </div>
          <MoreOptions>
            <div className="grid gap-2">
              <FieldLabel htmlFor="adj-date">{t('Tanggal')}</FieldLabel>
              <Input id="adj-date" type="date" value={date} onChange={e => setDate(e.target.value)} className="h-9" />
            </div>
          </MoreOptions>
          {err && <FormError>{err}</FormError>}
          <Button type="submit" className="h-10 w-full" disabled={busy}>{busy ? t('Menyimpan...') : t('Simpan')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
