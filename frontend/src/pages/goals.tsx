import { useState } from 'react'
import { EllipsisIcon, PencilIcon, PiggyBankIcon, TargetIcon, Trash2Icon } from 'lucide-react'
import { EmptyBox } from '@/components/dashboard/empty-box'
import { FieldLabel, MoneyInput, MoreOptions, sheetContentClass } from '@/components/form-bits'
import { KvSelect } from '@/components/kv-select'
import { PageHeader } from '@/components/page-header'
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription,
  AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { balances, val } from '@/lib/calc'
import { convert, fmt, parseDate, today } from '@/lib/format'
import { useT } from '@/lib/i18n'
import type { Goal } from '@/lib/types'

const dayNum = (s: string) => { const { y, m, d } = parseDate(s); return Math.round(new Date(y, m - 1, d).getTime() / 864e5) }
const EXAMPLES = ['Dana darurat', 'DP rumah', 'Liburan']
const NONE = '__none'

function GoalDialog({ goal, preset, onClose }: { goal: Goal | null; preset?: string; onClose: () => void }) {
  const { S, mutate } = useApp()
  const { t } = useT()
  const [name, setName] = useState(goal?.name ?? preset ?? '')
  const [target, setTarget] = useState(goal?.target ? String(Math.round(goal.target)) : '')
  const [deadline, setDeadline] = useState(goal?.deadline ?? '')
  const [acc, setAcc] = useState(goal?.acc || NONE)
  const [note, setNote] = useState(goal?.note ?? '')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  const save = async () => {
    if (!name.trim()) return setErr(t('Nama wajib diisi'))
    if (!(+target > 0)) return setErr(t('Target harus lebih dari 0'))
    setErr(''); setBusy(true)
    const body = { ...(goal ?? { saved: 0 }), name: name.trim(), target: +target, deadline, acc: acc === NONE ? '' : acc, note: note.trim() }
    const ok = await mutate(
      () => goal ? api('PUT', '/api/goals/' + goal.id, body) : api('POST', '/api/goals', body),
      goal ? t('Tujuan diperbarui') : t('Tujuan ditambahkan'))
    setBusy(false)
    if (ok) onClose()
  }
  return (
    <Dialog open onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader><DialogTitle className="pr-8 text-base font-medium">{goal ? t('Edit tujuan') : t('Tujuan baru')}</DialogTitle></DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save() }}>
          <div className="grid gap-2">
            <FieldLabel htmlFor="g-name">{t('Nama')}</FieldLabel>
            <Input id="g-name" value={name} onChange={e => setName(e.target.value)} autoFocus className="h-9" placeholder={t('Dana darurat, DP rumah...')} />
          </div>
          <div className="grid gap-2">
            <FieldLabel htmlFor="g-target">{t('Target')}</FieldLabel>
            <MoneyInput id="g-target" value={target} onChange={setTarget} />
          </div>
          <MoreOptions defaultOpen={!!goal && (!!goal.deadline || !!goal.acc || !!goal.note)}>
            <div className="grid gap-2">
              <FieldLabel htmlFor="g-due" hint={t('opsional')}>{t('Tenggat')}</FieldLabel>
              <Input id="g-due" type="date" value={deadline} onChange={e => setDeadline(e.target.value)} className="h-9" />
            </div>
            <div className="grid gap-2">
              <FieldLabel hint={t('opsional')}>{t('Tautkan ke akun')}</FieldLabel>
              <KvSelect value={acc} onChange={setAcc}
                options={[{ value: NONE, label: t('Tidak ditautkan (catat manual)') }, ...S.accounts.map(a => ({ value: a.id, label: a.name }))]} />
            </div>
            <div className="grid gap-2">
              <FieldLabel htmlFor="g-note" hint={t('opsional')}>{t('Catatan')}</FieldLabel>
              <Input id="g-note" value={note} onChange={e => setNote(e.target.value)} className="h-9" />
            </div>
          </MoreOptions>
          {err && <p role="alert" className="text-sm text-destructive">{err}</p>}
          <Button type="submit" className="h-10 w-full" disabled={busy}>{busy ? t('Menyimpan...') : t('Simpan')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function AddFundsDialog({ goal, onClose }: { goal: Goal; onClose: () => void }) {
  const { mutate } = useApp()
  const { t } = useT()
  const [v, setV] = useState('')
  const [busy, setBusy] = useState(false)
  const save = async () => {
    if (!(+v > 0)) return
    setBusy(true)
    const ok = await mutate(() => api('PUT', '/api/goals/' + goal.id, { ...goal, saved: goal.saved + +v }), t('Dana ditambahkan'))
    setBusy(false)
    if (ok) onClose()
  }
  return (
    <Dialog open onOpenChange={o => { if (!o) onClose() }}>
      <DialogContent className={sheetContentClass}>
        <DialogHeader className="gap-1.5">
          <DialogTitle className="pr-8 text-base font-medium">{t('Tambah dana · {name}', { name: goal.name })}</DialogTitle>
          <DialogDescription>{t('Terkumpul {saved} dari {target}.', { saved: fmt(goal.saved), target: fmt(goal.target) })}</DialogDescription>
        </DialogHeader>
        <form className="grid grid-cols-[minmax(0,1fr)] gap-5" onSubmit={e => { e.preventDefault(); save() }}>
          <div className="grid gap-2">
            <FieldLabel htmlFor="gf-v">{t('Jumlah')}</FieldLabel>
            <MoneyInput id="gf-v" big value={v} onChange={setV} autoFocus />
          </div>
          <Button type="submit" className="h-10 w-full" disabled={busy || !(+v > 0)}>{busy ? t('Menyimpan...') : t('Tambah')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export default function GoalsPage() {
  const { S, mutate, openTxForm } = useApp()
  const { t } = useT()
  const [form, setForm] = useState<{ goal: Goal | null; preset?: string } | null>(null)
  const [funds, setFunds] = useState<Goal | null>(null)
  const [del, setDel] = useState<Goal | null>(null)
  const b = balances(S)
  const add = (preset?: string) => setForm({ goal: null, preset })

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title={t('Tujuan')} actions={<Button onClick={() => add()}>{t('Tambah tujuan')}</Button>} />

      {S.goals.length === 0 ? (
        <div>
          <EmptyBox icon={TargetIcon} title={t('Belum ada tujuan')} description={t('Tetapkan target menabung, lalu pantau progresnya di sini.')}>
            <div className="flex flex-wrap justify-center gap-2">
              {EXAMPLES.map(x => <Button key={x} variant="outline" onClick={() => add(x)}>{t(x)}</Button>)}
            </div>
          </EmptyBox>
        </div>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {S.goals.map(g => {
            const linked = g.acc ? S.accounts.find(a => a.id === g.acc) : undefined
            const cur = linked ? convert(val(linked, b), linked.currency || 'IDR') : g.saved
            const pct = g.target > 0 ? Math.max(0, Math.min(100, (cur / g.target) * 100)) : 0
            const done = cur >= g.target && g.target > 0
            const left = Math.max(g.target - cur, 0)
            let dueText = ''
            let need: number | null = null
            if (g.deadline) {
              const days = dayNum(g.deadline) - dayNum(today())
              dueText = days < 0 ? t('terlewat') : days === 0 ? t('hari ini') : t('{days} hari lagi', { days })
              if (!done && days >= 0) need = Math.ceil(left / Math.max(1, Math.ceil(days / 30.44)))
            }
            return (
              <div key={g.id} className="flex flex-col gap-4 rounded-3xl bg-muted/50 p-5">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="truncate font-medium">{g.name}</div>
                    <div className="text-sm text-muted-foreground">
                      {t('Target')} <span className="num">{fmt(g.target)}</span>{dueText && <> · {dueText}</>}
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    {done && <span className="rounded-md border px-1.5 py-0.5 text-xs text-muted-foreground">{t('Tercapai')}</span>}
                    <DropdownMenu>
                      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={t('Aksi {name}', { name: g.name })} className="text-muted-foreground" />}><EllipsisIcon /></DropdownMenuTrigger>
                      <DropdownMenuContent align="end" className="w-auto min-w-36">
                        <DropdownMenuItem onClick={() => setForm({ goal: g })}><PencilIcon />{t('Edit')}</DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setDel(g)}><Trash2Icon />{t('Hapus')}</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>
                </div>
                <div className="grid gap-1.5">
                  <div className="h-2.5 overflow-hidden rounded-full bg-background/80">
                    <div className="h-full rounded-full bg-brand" style={{ width: `${pct}%` }} />
                  </div>
                  <p className="text-sm"><span className="num">{fmt(cur)}</span> <span className="text-muted-foreground">{t('dari')} <span className="num">{fmt(g.target)}</span> · {Math.floor(pct)}%</span></p>
                  {need != null && need > 0 && <p className="text-xs text-muted-foreground">{t('Perlu ±{amount}/bulan untuk capai tepat waktu', { amount: fmt(need) })}</p>}
                  {linked && <p className="text-xs text-muted-foreground">{t('Tertaut ke {name}', { name: linked.name })}</p>}
                  {g.note && <p className="text-xs text-muted-foreground">{g.note}</p>}
                </div>
                <Button variant="outline" className="mt-auto w-full" onClick={() => linked ? openTxForm({ preset: { type: 'transfer', to: linked.id } }) : setFunds(g)}>
                  <PiggyBankIcon />{t('Tambah dana')}
                </Button>
              </div>
            )
          })}
        </div>
      )}

      {form && <GoalDialog key={form.goal?.id ?? 'new'} goal={form.goal} preset={form.preset} onClose={() => setForm(null)} />}
      {funds && <AddFundsDialog key={funds.id} goal={funds} onClose={() => setFunds(null)} />}
      <AlertDialog open={!!del} onOpenChange={o => { if (!o) setDel(null) }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('Hapus tujuan "{name}"?', { name: del?.name ?? '' })}</AlertDialogTitle>
            <AlertDialogDescription>{t('Tujuan dihapus permanen. Transaksi dan akun tidak ikut terhapus.')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('Batal')}</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={() => { const g = del; setDel(null); if (g) mutate(() => api('DELETE', '/api/goals/' + g.id), t('Tujuan dihapus')) }}>{t('Hapus')}</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
