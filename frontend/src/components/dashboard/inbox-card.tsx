import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { AlertTriangleIcon, CheckIcon, ChevronRightIcon, InboxIcon, InfoIcon, MailIcon, XIcon } from 'lucide-react'
import { Amount } from '@/components/amount'
import { FieldLabel, MoneyInput, sheetContentClass } from '@/components/form-bits'
import { accountSelectGroups } from '@/lib/calc'
import { KvSelect } from '@/components/kv-select'
import { Segmented } from '@/components/segmented'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { useApp } from '@/lib/app-context'
import { dateLabel } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { inboxActions, takeInboxPanelRequest, useInbox, type Confidence, type InboxItem } from '@/lib/inbox'
import { cn } from '@/lib/utils'

const CONF: Record<Confidence, { label: string; dot: string; text: string }> = {
  high: { label: 'Yakin', dot: 'bg-income', text: 'text-muted-foreground' },
  medium: { label: 'Periksa', dot: 'bg-warn', text: 'text-muted-foreground' },
  low: { label: 'Belum terbaca', dot: 'bg-expense', text: 'text-muted-foreground' },
}

export function openEmailSettings(setView: (v: 'settings') => void) {
  setView('settings')
  setTimeout(() => window.dispatchEvent(new CustomEvent('open-settings-tab', { detail: 'email' })), 0)
}

function ConfBadge({ c }: { c: Confidence }) {
  const { t } = useT()
  return <span className={cn('inline-flex items-center gap-1.5 text-xs', CONF[c].text)}><span className={cn('size-1.5 rounded-full', CONF[c].dot)} />{t(CONF[c].label)}</span>
}

/** One row on Home; the full list and its actions are in the panel. Hidden while Getting Started is active. */
export function InboxCard({ suppressed }: { suppressed?: boolean }) {
  const { t } = useT()
  const { setView } = useApp()
  const { items } = useInbox()
  const [panel, setPanel] = useState(() => takeInboxPanelRequest())
  useEffect(() => {
    const h = () => { if (takeInboxPanelRequest()) setPanel(true) }
    window.addEventListener('open-inbox-panel', h)
    return () => window.removeEventListener('open-inbox-panel', h)
  }, [])
  const [open, setOpen] = useState<string | null>(null)
  const pending = items.filter(i => i.status === 'new')
  const sure = pending.filter(i => i.confidence === 'high' && !i.duplicate && i.amount > 0)
  const approve = (ids: string[]) => { inboxActions.setStatus(ids, 'approved'); toast.success(ids.length > 1 ? t('{n} transaksi disetujui', { n: ids.length }) : t('Transaksi disetujui')) }
  const reject = (ids: string[]) => { inboxActions.setStatus(ids, 'rejected'); toast.success(t('Ditolak')) }
  const cur = open ? items.find(i => i.id === open) : undefined
  if (pending.length === 0 && !panel && !cur) return null

  return (
    <>
      {!suppressed && pending.length > 0 && (
        <button type="button" onClick={() => setPanel(true)} className="group inline-flex w-fit max-w-full items-center gap-2.5 rounded-full border bg-card py-1.5 pr-3.5 pl-1.5 text-sm transition-colors hover:bg-muted/60">
          <span className="grid size-7 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground"><InboxIcon className="size-3.5" /></span>
          <span className="truncate"><span className="num font-medium">{pending.length}</span> {t('transaksi dari email menunggu ditinjau')}</span>
          <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
        </button>
      )}

      <Dialog open={panel && !cur} onOpenChange={o => !o && setPanel(false)}>
        <DialogContent className={cn(sheetContentClass, 'sm:max-w-xl')}>
          <DialogHeader>
            <DialogTitle>{t('Inbox email')}</DialogTitle>
            <DialogDescription>{t('Periksa hasil bacaan sebelum masuk ke catatan.')}</DialogDescription>
          </DialogHeader>
          {pending.length === 0 ? <p className="py-6 text-center text-sm text-muted-foreground">{t('Semua sudah ditinjau.')}</p> : (
            <ul className="-mx-2 flex max-h-[55svh] flex-col divide-y overflow-y-auto rounded-xl border">
              {pending.map(i => <Row key={i.id} i={i} onOpen={() => setOpen(i.id)} onApprove={() => approve([i.id])} onReject={() => reject([i.id])} />)}
            </ul>
          )}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="flex items-center gap-1.5 text-xs text-muted-foreground"><InfoIcon className="size-3.5" />{t('Pratinjau: data contoh.')}</span>
            <div className="flex gap-2">
              <Button variant="outline" size="sm" onClick={() => { setPanel(false); openEmailSettings(setView) }}><MailIcon />{t('Atur email')}</Button>
              <Button size="sm" disabled={sure.length === 0} onClick={() => approve(sure.map(i => i.id))}><CheckIcon />{t('Setujui yang yakin')}{sure.length > 0 && ` (${sure.length})`}</Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      {cur && <Detail key={cur.id} item={cur} onClose={() => setOpen(null)} onApprove={approve} onReject={reject} />}
    </>
  )
}

function Row({ i, onOpen, onApprove, onReject }: { i: InboxItem; onOpen: () => void; onApprove: () => void; onReject: () => void }) {
  const { t } = useT()
  const unread = i.amount <= 0
  return (
    <li className="flex items-center gap-3 px-4 py-3.5 hover:bg-muted/40">
      <button type="button" onClick={onOpen} className="flex min-w-0 flex-1 items-center gap-3 text-left">
        <span className="grid size-10 shrink-0 place-items-center rounded-full bg-muted text-sm font-medium">{(i.merchant || i.sender)[0]?.toUpperCase()}</span>
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium">{i.merchant || t('Belum terbaca')}</span>
          <span className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
            <span className="truncate">{i.sender}</span>
            {i.status === 'new' && <ConfBadge c={i.confidence} />}
            {i.type === 'transfer' && <span>{t('Transfer')}{i.toAccHint && ` → ${i.toAccHint}`}</span>}
            {i.duplicate && <span className="inline-flex items-center gap-1 text-warn"><AlertTriangleIcon className="size-3" />{t('Mirip transaksi yang ada')}</span>}
          </span>
        </span>
        <span className="shrink-0 text-right">
          {unread ? <span className="text-sm text-muted-foreground">—</span> : <Amount value={i.type === 'expense' ? -i.amount : i.amount} tone={i.type === 'transfer' ? 'none' : 'auto'} sign={i.type !== 'transfer'} className="text-sm font-medium" />}
          <span className="mt-0.5 block text-xs text-muted-foreground">{dateLabel(i.date)}</span>
        </span>
      </button>
      {i.status === 'new' && (
        <div className="flex shrink-0 gap-1">
          <Button size="icon" variant="ghost" aria-label={t('Tolak')} onClick={onReject}><XIcon /></Button>
          <Button size="icon" variant="outline" aria-label={t('Setujui')} disabled={unread} onClick={onApprove}><CheckIcon /></Button>
        </div>
      )}
    </li>
  )
}

const HIT: Record<string, string> = { amount: 'Jumlah', merchant: 'Merchant', date: 'Tanggal', acc: 'Rekening' }

function Detail({ item, onClose, onApprove, onReject }: { item: InboxItem; onClose: () => void; onApprove: (ids: string[]) => void; onReject: (ids: string[]) => void }) {
  const { t } = useT()
  const { S } = useApp()
  const accId = S.accounts.find(a => a.name.toLowerCase() === item.accHint.toLowerCase())?.id ?? S.accounts[0]?.id ?? ''
  const catId = S.categories.find(c => c.name.toLowerCase() === item.catHint.toLowerCase())?.id ?? ''
  const [type, setType] = useState(item.type)
  const [amount, setAmount] = useState(item.amount ? String(item.amount) : '')
  const [date, setDate] = useState(item.date)
  const [note, setNote] = useState(item.merchant)
  const [acc, setAcc] = useState(accId)
  const [cat, setCat] = useState(catId)
  const toId = S.accounts.find(a => a.name.toLowerCase() === (item.toAccHint ?? '').toLowerCase())?.id ?? S.accounts.find(a => a.id !== accId)?.id ?? ''
  const [to, setTo] = useState(toId)
  const isNew = item.status === 'new'
  const save = () => inboxActions.update(item.id, { type, amount: Number(amount) || 0, date, merchant: note })
  const hits = [...new Set(item.lines.flat().map(l => l.hit).filter(Boolean))] as string[]

  return (
    <Dialog open onOpenChange={o => !o && onClose()}>
      <DialogContent className={cn(sheetContentClass, 'sm:max-w-3xl')}>
        <DialogHeader>
          <DialogTitle>{t('Tinjau transaksi')}</DialogTitle>
          <DialogDescription>{t('Dari')} {item.sender}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-6 md:grid-cols-2">
          <div className="flex flex-col gap-4">
            <Segmented<'expense' | 'income' | 'transfer'> value={type} onChange={setType} className="self-start" options={[{ value: 'expense', label: 'Pengeluaran' }, { value: 'income', label: 'Pemasukan' }, { value: 'transfer', label: 'Transfer' }]} />
            {item.rule && <p className="-mt-2 text-xs text-muted-foreground">{t('Dikenali oleh aturan')} “{item.rule}”</p>}
            <div className="grid gap-1.5"><FieldLabel>{t('Jumlah')}</FieldLabel><MoneyInput value={amount} onChange={setAmount} big /></div>
            <div className="grid gap-1.5"><FieldLabel>{t('Catatan')}</FieldLabel><Input value={note} onChange={e => setNote(e.target.value)} placeholder={t('Merchant atau keterangan')} /></div>
            <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-1.5"><FieldLabel>{t('Tanggal')}</FieldLabel><Input type="date" value={date} onChange={e => setDate(e.target.value)} /></div>
              <div className="grid gap-1.5"><FieldLabel>{type === 'transfer' ? t('Dari') : t('Akun')}</FieldLabel><KvSelect value={acc} onChange={setAcc} groups={accountSelectGroups(S.accounts)} /></div>
            </div>
            {type === 'transfer' && (
              <div className="grid gap-1.5"><FieldLabel>{t('Ke akun')}</FieldLabel><KvSelect value={to} onChange={setTo} groups={accountSelectGroups(S.accounts.filter(a => a.id !== acc))} /></div>
            )}
            {type === 'expense' && (
              <div className="grid gap-1.5"><FieldLabel>{t('Kategori')}</FieldLabel><KvSelect value={cat} onChange={setCat} placeholder="Pilih kategori" options={S.categories.map(c => ({ value: c.id, label: c.name }))} /></div>
            )}
            {item.duplicate && <p className="flex items-start gap-2 rounded-lg bg-warn/10 px-3 py-2 text-xs text-warn"><AlertTriangleIcon className="mt-0.5 size-3.5 shrink-0" />{t('Mirip dengan')} {item.duplicate}</p>}
          </div>

          <div className="flex flex-col gap-3">
            <div className="flex items-center justify-between text-sm"><span className="text-muted-foreground">{t('Email asli')}</span><ConfBadge c={item.confidence} /></div>
            <div className="rounded-xl border bg-muted/40 p-4 text-sm">
              <div className="mb-3 border-b pb-3"><div className="font-medium">{item.subject}</div><div className="text-xs text-muted-foreground">{item.sender}</div></div>
              <div className="flex flex-col gap-1.5 leading-relaxed">
                {item.lines.map((ln, k) => (
                  <p key={k}>{ln.map((p, j) => p.hit ? <mark key={j} className="rounded bg-foreground/10 px-1 py-0.5 text-foreground">{p.text}</mark> : <span key={j}>{p.text}</span>)}</p>
                ))}
              </div>
            </div>
            <p className="text-xs text-muted-foreground">
              {hits.length ? `${t('Bagian yang dibaca ditandai')}: ${hits.map(h => t(HIT[h])).join(', ')}.` : t('Tidak ada bagian yang bisa dibaca. Isi sendiri dari email di atas.')}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          {isNew ? <>
            <Button variant="outline" onClick={() => { onReject([item.id]); onClose() }}>{t('Tolak')}</Button>
            <Button disabled={!(Number(amount) > 0)} onClick={() => { save(); onApprove([item.id]); onClose() }}><CheckIcon />{t('Setujui')}</Button>
          </> : <Button variant="outline" onClick={() => { inboxActions.setStatus([item.id], 'new'); onClose() }}>{t('Kembalikan ke menunggu')}</Button>}
        </div>
      </DialogContent>
    </Dialog>
  )
}
