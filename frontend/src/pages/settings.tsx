import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { toast } from 'sonner'
import {
  BanknoteIcon, PaletteIcon, BoxIcon, CalendarDaysIcon, ChevronLeftIcon, ChevronRightIcon, CopyIcon, InfoIcon, LayoutTemplateIcon, SlidersHorizontalIcon, ToggleRightIcon, ListChecksIcon, MailIcon, CoinsIcon, RefreshCwIcon, RotateCcwIcon, GlobeIcon, FileSpreadsheetIcon, SendIcon, DatabaseIcon, DownloadIcon, KeyRoundIcon, PercentIcon, TagsIcon, UserIcon, Loader2Icon, PlusIcon, Trash2Icon, UploadIcon, XIcon,
} from 'lucide-react'
import { PageHeader } from '@/components/page-header'
import { RulesCms, TemplatesCms, TemplateTester } from '@/components/inbox-cms'
import { inboxActions, inboxAddress } from '@/lib/inbox'
import { Button } from '@/components/ui/button'
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { ImportDialog } from '@/components/import-dialog'
import { Segmented } from '@/components/segmented'
import { api, ApiError } from '@/lib/api'
import { locale, useT, type Lang } from '@/lib/i18n'
import { setLangSynced } from '@/lib/prefs'
import { useTheme, type ThemeMode } from '@/lib/dark'
import { useApp } from '@/lib/app-context'
import { FEATURES } from '@/lib/features'
import { convert, CURRENCIES, currentPeriod, monthLabel, today } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { AppState, Bucket, Category } from '@/lib/types'

/* ---------- util ---------- */

function ConfirmDialog({ open, onOpenChange, title, description, confirmLabel, onConfirm, busy, children, variant = 'destructive' }: {
  open: boolean; onOpenChange: (o: boolean) => void; title: string; description: string
  confirmLabel: string; onConfirm: () => void; busy?: boolean; children?: ReactNode; variant?: 'destructive' | 'default'
}) {
  const { t } = useT()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t(title)}</DialogTitle>
          <DialogDescription>{t(description)}</DialogDescription>
        </DialogHeader>
        {children}
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>{t('Batal')}</Button>
          <Button variant={variant} onClick={onConfirm} disabled={busy}>
            {busy && <Loader2Icon className="animate-spin" />}{t(confirmLabel)}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

const rid = () => Math.random().toString(36).slice(2, 10)

function defaultState(): AppState {
  const c = (name: string, bucket: string): Category => ({ id: rid() + rid(), name, bucket, limit: 0 })
  return {
    buckets: [
      { id: 'need', name: 'Need', pct: 50 }, { id: 'want', name: 'Want', pct: 20 },
      { id: 'sosial', name: 'Sosial', pct: 10 }, { id: 'goal', name: 'Goal', pct: 20 },
    ],
    categories: [
      c('Makan', 'need'), c('Transport', 'need'), c('Tagihan', 'need'), c('Tempat tinggal', 'need'),
      c('Hiburan', 'want'), c('Belanja', 'want'),
      c('Donasi', 'sosial'), c('Hadiah', 'sosial'),
      c('Investasi / Tabungan', 'goal'), c('Dana darurat', 'goal'),
    ],
    incomeTypes: ['Gaji', 'Dividen', 'Capital Gain', 'Trading', 'Lainnya'],
    accounts: [], tx: [], recurring: [], budgetBase: {}, goals: [], snapshots: [], loans: [], invEvents: [], invPrices: [], currency: 'IDR', fx: {}, fxManual: [], fxUpdated: '',
  }
}

const blurOnEnter = (e: React.KeyboardEvent<HTMLInputElement>) => { if (e.key === 'Enter') e.currentTarget.blur() }



/** Input that looks like plain text until touched/focused. */
const INLINE = 'rounded-lg'

function Section({ icon: Icon, title, description, children, danger }: {
  icon: typeof UserIcon; title: string; description?: string; children: ReactNode; danger?: boolean
}) {
  const { t } = useT()
  return (
    <section className={cn('overflow-hidden rounded-2xl border bg-card p-5 md:p-6', danger && 'border-destructive/30')}>
      <div className="flex items-center gap-3 pb-5">
        <div className={cn('flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground',
          danger && 'bg-destructive/10 text-destructive')}>
          <Icon className="size-4" />
        </div>
        <div>
          <h2 className={cn('text-sm font-medium', danger && 'text-destructive')}>{t(title)}</h2>
          {description && <p className="text-xs text-muted-foreground">{t(description)}</p>}
        </div>
      </div>
      <div className="flex flex-col gap-5">{children}</div>
    </section>
  )
}

function Empty({ children }: { children: ReactNode }) {
  return <p className="py-2 text-sm text-muted-foreground">{children}</p>
}

/* ---------- bucket ---------- */

function BucketRow({ b, onSave, onDelete }: {
  b: Bucket; onSave: (b: Bucket) => void; onDelete: (b: Bucket) => void
}) {
  const { t } = useT()
  const [name, setName] = useState(b.name)
  const [pct, setPct] = useState(String(b.pct))
  const commit = () => {
    const n = name.trim(), p = Number(pct)
    if (!n || pct === '' || !Number.isFinite(p) || p < 0) { setName(b.name); setPct(String(b.pct)); return }
    if (n !== b.name || p !== b.pct) onSave({ id: b.id, name: n, pct: p })
  }
  return (
    <div className="flex items-center gap-2">
      <Input value={name} onChange={e => setName(e.target.value)} onBlur={commit} onKeyDown={blurOnEnter}
        aria-label={t('Nama bucket')} className={cn(INLINE, 'flex-1 font-medium')} />
      <Input type="number" min={0} max={100} value={pct} onChange={e => setPct(e.target.value)}
        onBlur={commit} onKeyDown={blurOnEnter} aria-label={t('Persen')} className={cn(INLINE, 'num w-16 text-right')} />
      <span className="text-sm text-muted-foreground">%</span>
      <Button variant="ghost" size="icon-sm" aria-label={t('Hapus bucket')} className="text-muted-foreground hover:text-destructive"
        onClick={() => onDelete(b)}>
        <Trash2Icon />
      </Button>
    </div>
  )
}

function BucketsTab() {
  const { t } = useT()
  const { S, mutate } = useApp()
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  const [pct, setPct] = useState('')
  const sum = S.buckets.reduce((s, b) => s + b.pct, 0)

  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (!n) return
    if (await mutate(() => api('POST', '/api/buckets', { id: '', name: n, pct: Number(pct) || 0 }), t('Bucket ditambahkan'))) {
      setName(''); setPct(''); setAdding(false)
    }
  }

  return (
    <Section icon={PercentIcon} title="Pembagian budget" description="Bagi pemasukanmu ke beberapa pos. Total persen harus 100%.">
      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between text-sm">
          <span className="text-muted-foreground">{t('Total')} <span className="num">{sum}%</span></span>
          {S.buckets.length > 0 && sum !== 100 && (
            <span className="text-xs text-destructive">
              {sum < 100 ? t('Kurang {n}%, total harus 100%', { n: 100 - sum }) : t('Lebih {n}%, total harus 100%', { n: sum - 100 })}
            </span>
          )}
        </div>
        <div className="h-1.5 overflow-hidden rounded-full bg-muted" role="img" aria-label={t('Total alokasi {n} persen', { n: sum })}>
          <div className={cn('h-full rounded-full transition-[width]', sum > 100 ? 'bg-destructive' : 'bg-foreground/70')}
            style={{ width: `${Math.min(sum, 100)}%` }} />
        </div>
      </div>

      <div className="flex flex-col">
        {S.buckets.map(b => (
          <BucketRow key={`${b.id}:${b.name}:${b.pct}`} b={b} 
            onSave={nb => mutate(() => api('PUT', '/api/buckets/' + nb.id, nb), t('Tersimpan'))}
            onDelete={x => mutate(() => api('DELETE', '/api/buckets/' + x.id), t('Bucket dihapus'))} />
        ))}
        {S.buckets.length === 0 && <Empty>{t('Belum ada bucket. Tambahkan yang pertama di bawah.')}</Empty>}
      </div>

      {adding ? (
        <form onSubmit={add} className="flex items-center gap-2">
          <Input autoFocus className="flex-1 rounded-lg" placeholder={t('Nama bucket baru')} value={name} onChange={e => setName(e.target.value)} />
          <Input type="number" min={0} max={100} className="num num w-20 rounded-lg" placeholder="%" value={pct} onChange={e => setPct(e.target.value)} />
          <Button type="submit" className="rounded-lg" disabled={!name.trim()}>{t('Tambah')}</Button>
          <Button type="button" variant="ghost" size="icon" aria-label={t('Batal')} onClick={() => { setAdding(false); setName(''); setPct('') }}>
            <XIcon />
          </Button>
        </form>
      ) : (
        <Button variant="outline" className="self-start" onClick={() => setAdding(true)}>
          <PlusIcon />{t('Tambah bucket')}
        </Button>
      )}
    </Section>
  )
}

/* ---------- kategori ---------- */

function BucketSelect({ value, onChange, buckets, className }: {
  value: string; onChange: (v: string) => void; buckets: Bucket[]; className?: string
}) {
  const { t } = useT()
  return (
    <Select value={value} onValueChange={v => v && onChange(v as string)} items={buckets.map(b => ({ value: b.id, label: b.name }))}>
      <SelectTrigger className={className} aria-label={t('Pindah ke bucket')}><SelectValue placeholder={t('Bucket')} /></SelectTrigger>
      <SelectContent alignItemWithTrigger={false}>
        {buckets.map(b => <SelectItem key={b.id} value={b.id}>{b.name}</SelectItem>)}
      </SelectContent>
    </Select>
  )
}

function CategoryRow({ c, buckets, onSave, onDelete }: {
  c: Category; buckets: Bucket[]; onSave: (c: Category) => void; onDelete: (c: Category) => void
}) {
  const { t } = useT()
  const [name, setName] = useState(c.name)
  const commit = () => {
    const n = name.trim()
    if (!n) { setName(c.name); return }
    if (n !== c.name) onSave({ ...c, name: n })
  }
  return (
    <div className="flex items-center gap-2">
      <Input value={name} onChange={e => setName(e.target.value)} onBlur={commit} onKeyDown={blurOnEnter}
        aria-label={t('Nama kategori')} className={cn(INLINE, 'flex-1')} />
      <BucketSelect value={c.bucket} buckets={buckets} className="w-28"
        onChange={v => v !== c.bucket && onSave({ ...c, bucket: v })} />
      <Button variant="ghost" size="icon-sm" aria-label={t('Hapus kategori')} className="text-muted-foreground hover:text-destructive"
        onClick={() => onDelete(c)}>
        <Trash2Icon />
      </Button>
    </div>
  )
}

function AddCategory({ bucket, bucketName }: { bucket: string; bucketName: string }) {
  const { t } = useT()
  const { mutate } = useApp()
  const [name, setName] = useState('')
  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (!n) return
    if (await mutate(() => api('POST', '/api/categories', { id: '', name: n, bucket }), t('Kategori ditambahkan'))) setName('')
  }
  return (
    <form onSubmit={add} className="flex items-center gap-2">
      <Input value={name} onChange={e => setName(e.target.value)} placeholder={t('Tambah kategori {bucket}…', { bucket: bucketName })}
        aria-label={t('Kategori baru di {bucket}', { bucket: bucketName })} className={cn(INLINE, 'flex-1')} />
      {name.trim() && <Button type="submit" size="sm" variant="secondary">{t('Tambah')}</Button>}
    </form>
  )
}

function CategoriesTab() {
  const { t } = useT()
  const { S, mutate } = useApp()
  const known = new Set(S.buckets.map(b => b.id))
  const orphans = S.categories.filter(c => !known.has(c.bucket))
  const rows = (list: Category[]) => list.map(c => (
    <CategoryRow key={`${c.id}:${c.name}:${c.bucket}`} c={c} buckets={S.buckets}
      onSave={nc => mutate(() => api('PUT', '/api/categories/' + nc.id, nc), t('Tersimpan'))}
      onDelete={x => mutate(() => api('DELETE', '/api/categories/' + x.id), t('Kategori dihapus'))} />
  ))
  return (
    <Section icon={TagsIcon} title="Kategori pengeluaran" description="Dikelompokkan per bucket. Ubah nama langsung, atau pindahkan ke bucket lain.">
      {S.buckets.length === 0 && <Empty>{t('Buat bucket dulu di tab Budget, lalu tambahkan kategorinya di sini.')}</Empty>}
      <div className="flex flex-col gap-6">
        {S.buckets.map(b => {
          const list = S.categories.filter(c => c.bucket === b.id)
          return (
            <div key={b.id} className="flex flex-col gap-1">
              <div className="flex items-center gap-2 pb-1">
                <h3 className="text-sm font-medium">{b.name}</h3>
                <span className="num text-xs text-muted-foreground">{list.length}</span>
              </div>
              {rows(list)}
              <AddCategory bucket={b.id} bucketName={b.name} />
            </div>
          )
        })}
        {orphans.length > 0 && (
          <div className="flex flex-col gap-1">
            <h3 className="pb-1 text-sm font-medium text-muted-foreground">{t('Tanpa bucket')}</h3>
            {rows(orphans)}
          </div>
        )}
      </div>
    </Section>
  )
}

/* ---------- jenis pemasukan ---------- */

function IncomeTypesTab() {
  const { t } = useT()
  const { S, mutate } = useApp()
  const [name, setName] = useState('')
  const save = (list: string[], msg: string) => mutate(() => api('PUT', '/api/income-types', list), msg)

  const add = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (!n) return
    if (S.incomeTypes.some(i => i.toLowerCase() === n.toLowerCase())) { toast.error(t('Jenis pemasukan sudah ada')); return }
    if (await save([...S.incomeTypes, n], t('Jenis ditambahkan'))) setName('')
  }
  return (
    <Section icon={BanknoteIcon} title="Jenis pemasukan" description="Pilihan yang muncul saat kamu mencatat pemasukan.">
      <div className="flex flex-wrap gap-2">
        {S.incomeTypes.map((it, i) => (
          <span key={it} className="inline-flex h-8 items-center gap-1 rounded-full border bg-muted/50 pr-1.5 pl-3 text-sm">
            {it}
            <button type="button" aria-label={t('Hapus {name}', { name: it })}
              className="rounded-full p-1 text-muted-foreground transition-colors hover:bg-foreground/10 hover:text-foreground"
              onClick={() => save(S.incomeTypes.filter((_, ix) => ix !== i), t('Jenis dihapus'))}>
              <XIcon className="size-3" />
            </button>
          </span>
        ))}
        {S.incomeTypes.length === 0 && <Empty>{t('Belum ada jenis pemasukan.')}</Empty>}
      </div>
      <form onSubmit={add} className="flex max-w-sm items-center gap-2">
        <Input className="flex-1 rounded-lg" placeholder={t('Jenis baru, mis. Bonus')} value={name} onChange={e => setName(e.target.value)} />
        <Button type="submit" className="rounded-lg" variant="secondary" disabled={!name.trim()}><PlusIcon />{t('Tambah')}</Button>
      </form>
    </Section>
  )
}

/* ---------- account ---------- */

function PasswordForm() {
  const { t } = useT()
  const [cur, setCur] = useState('')
  const [nw, setNw] = useState('')
  const [nw2, setNw2] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!cur) return setErr(t('Password lama wajib diisi'))
    if (nw.length < 8) return setErr(t('Password baru minimal 8 karakter'))
    if (nw !== nw2) return setErr(t('Konfirmasi password tidak cocok'))
    setErr(''); setBusy(true)
    try {
      await api('POST', '/api/auth/password', { current: cur, new: nw })
      setCur(''); setNw(''); setNw2('')
      toast.success(t('Password berhasil diganti'))
    } catch (x) {
      setErr(x instanceof Error ? x.message : t('Gagal mengganti password'))
    } finally { setBusy(false) }
  }
  return (
    <Section icon={KeyRoundIcon} title="Ganti password" description="Gunakan password yang kuat dan belum dipakai di tempat lain.">
      <form onSubmit={submit} noValidate className="flex max-w-sm flex-col gap-3">
        <div className="grid gap-1.5">
          <Label htmlFor="pw-cur">{t('Password lama')}</Label>
          <Input id="pw-cur" type="password" autoComplete="current-password" className="rounded-lg" value={cur} onChange={e => setCur(e.target.value)} />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="pw-new">{t('Password baru')}</Label>
          <Input id="pw-new" type="password" autoComplete="new-password" className="rounded-lg" value={nw} onChange={e => setNw(e.target.value)} />
          <p className="text-xs text-muted-foreground">{t('Minimal 8 karakter.')}</p>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="pw-new2">{t('Konfirmasi password baru')}</Label>
          <Input id="pw-new2" type="password" autoComplete="new-password" className="rounded-lg" value={nw2} onChange={e => setNw2(e.target.value)} />
        </div>
        {err && <p className="text-sm text-destructive">{err}</p>}
        <Button type="submit" disabled={busy} className="mt-1 self-start">
          {busy && <Loader2Icon className="animate-spin" />}{t('Ganti password')}
        </Button>
      </form>
    </Section>
  )
}

function DeleteAccount() {
  const { t } = useT()
  const { logout } = useApp()
  const [open, setOpen] = useState(false)
  const [pw, setPw] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  const doDelete = async () => {
    if (!pw) return setErr(t('Ketik password untuk konfirmasi'))
    setErr(''); setBusy(true)
    try {
      await api('DELETE', '/api/auth/account', { password: pw })
      toast.success(t('Akun dan semua data telah dihapus'))
      await logout()
    } catch (x) {
      setErr(x instanceof Error ? x.message : t('Gagal menghapus akun'))
      setBusy(false)
    }
  }
  const change = (o: boolean) => { if (busy) return; setOpen(o); if (!o) { setPw(''); setErr('') } }
  return (
    <Section danger icon={Trash2Icon} title="Zona bahaya" description="Akun dan seluruh datamu dihapus permanen dan tidak bisa dikembalikan.">
      <Button variant="destructive" className="self-start" onClick={() => setOpen(true)}>
        <Trash2Icon />{t('Hapus akun & semua data')}
      </Button>
      <ConfirmDialog open={open} onOpenChange={change} title="Hapus akun & semua data?"
        description="Tindakan ini permanen. Ketik password untuk konfirmasi." confirmLabel="Hapus permanen"
        onConfirm={doDelete} busy={busy}>
        <div className="grid gap-1.5">
          <Input type="password" autoComplete="current-password" placeholder={t('Password')} value={pw}
            onChange={e => setPw(e.target.value)} onKeyDown={e => { if (e.key === 'Enter') doDelete() }} />
          {err && <p className="text-sm text-destructive">{err}</p>}
        </div>
      </ConfirmDialog>
    </Section>
  )
}

function ProfileForm() {
  const { t } = useT()
  const { user, refreshUser } = useApp()
  const [name, setName] = useState(user?.name ?? '')
  const [busy, setBusy] = useState(false)
  const clean = name.trim()
  const changed = clean !== (user?.name ?? '')
  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!clean) { toast.error(t('Nama wajib diisi')); return }
    setBusy(true)
    try {
      await api('PUT', '/api/auth/profile', { name: clean })
      await refreshUser()
      toast.success(t('Nama diperbarui'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('Gagal menyimpan'))
    } finally { setBusy(false) }
  }
  return (
    <form onSubmit={save} noValidate className="flex flex-col gap-3 border-t pt-4">
      <div className="grid max-w-sm gap-2">
        <Label htmlFor="profile-name">{t('Nama')}</Label>
        <Input id="profile-name" value={name} onChange={e => setName(e.target.value)} maxLength={100} autoComplete="name" />
      </div>
      <div className="grid max-w-sm gap-2">
        <Label htmlFor="profile-email">{t('Email')}</Label>
        <Input id="profile-email" value={user?.email ?? ''} readOnly disabled />
      </div>
      <div><Button type="submit" disabled={busy || !changed || !clean}>{t('Simpan perubahan')}</Button></div>
    </form>
  )
}

function VerifyStatus() {
  const { t } = useT()
  const { user, refreshUser } = useApp()
  const [busy, setBusy] = useState(false)
  if (!user) return null
  const resend = async () => {
    setBusy(true)
    try { await api('POST', '/api/auth/resend-verification'); toast.success(t('Email verifikasi dikirim ulang')) }
    catch (e) {
      if (e instanceof ApiError && e.status === 409) { toast.info(t('Emailmu sudah terverifikasi')); await refreshUser() }
      else if (e instanceof ApiError && e.status === 429) toast.error(t('Terlalu sering. Coba lagi beberapa saat lagi.'))
      else toast.error(e instanceof Error ? e.message : t('Gagal mengirim ulang'))
    } finally { setBusy(false) }
  }
  return (
    <div className="flex items-center justify-between gap-3 border-t pt-4 text-sm">
      <div>
        <div className="font-medium">{t('Verifikasi email')}</div>
        <div className="text-xs text-muted-foreground">{user.verified ? t('Emailmu sudah terverifikasi.') : t('Belum terverifikasi. Cek kotak masuk emailmu.')}</div>
      </div>
      {!user.verified && <Button variant="outline" size="sm" onClick={resend} disabled={busy}>{t('Kirim ulang')}</Button>}
    </div>
  )
}

export function AccountTab() {
  const { t } = useT()
  const { user } = useApp()
  const initials = (user?.name || user?.email || '?').trim().split(/\s+/).slice(0, 2).map(w => w[0]).join('').toUpperCase()
  return (
    <div className="flex flex-col gap-6">
      <Section icon={UserIcon} title="Profil" description="Informasi akunmu.">
        <div className="flex items-center gap-4">
          <div className="flex size-12 shrink-0 items-center justify-center rounded-full bg-muted text-sm font-medium">
            {initials}
          </div>
          <div className="min-w-0">
            <div className="truncate text-sm font-medium">{user?.name || t('Tanpa nama')}</div>
            <div className="truncate text-sm text-muted-foreground">{user?.email}</div>
          </div>
        </div>
        <ProfileForm />
        <VerifyStatus />
      </Section>
      <PasswordForm />
      <DeleteAccount />
    </div>
  )
}

/* ---------- data ---------- */

function ActionRow({ title, description, children, danger }: {
  title: string; description: string; children: ReactNode; danger?: boolean
}) {
  const { t } = useT()
  return (
    <div className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:gap-6">
      <div className="min-w-0 flex-1">
        <h3 className={cn('text-sm font-medium', danger && 'text-destructive')}>{t(title)}</h3>
        <p className="mt-0.5 text-xs text-muted-foreground">{t(description)}</p>
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  )
}

function DataTab() {
  const { t } = useT()
  const { mutate } = useApp()
  const [pending, setPending] = useState<unknown>(null)
  const [importOpen, setImportOpen] = useState(false)
  const [resetStep, setResetStep] = useState(0)
  const [csvOpen, setCsvOpen] = useState(false)
  const [busy, setBusy] = useState(false)

  const exportData = async () => {
    try {
      const data = await api('GET', '/api/state')
      const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url; a.download = `keuangan-${today()}.json`
      document.body.appendChild(a); a.click(); a.remove()
      URL.revokeObjectURL(url)
      toast.success(t('Cadangan diunduh'))
    } catch (e) { toast.error(e instanceof Error ? e.message : t('Gagal export')) }
  }

  const pickFile = async (f: File | undefined) => {
    if (!f) return
    try {
      const d = JSON.parse(await f.text())
      if (!d || typeof d !== 'object' || !Array.isArray(d.accounts) || !Array.isArray(d.tx)) {
        toast.error(t('File tidak valid: harus berisi accounts dan tx')); return
      }
      setPending(d); setImportOpen(true)
    } catch { toast.error(t('File bukan JSON yang valid')) }
  }

  const doImport = async () => {
    setBusy(true)
    const ok = await mutate(() => api('PUT', '/api/state', pending), t('Data berhasil diimpor'))
    setBusy(false)
    if (ok) { setImportOpen(false); setPending(null) }
  }
  const doReset = async () => {
    setBusy(true)
    const ok = await mutate(() => api('PUT', '/api/state', defaultState()), t('Semua data direset'))
    setBusy(false)
    if (ok) setResetStep(0)
  }

  return (
    <Section icon={DatabaseIcon} title="Data" description="Datamu tersimpan aman di server. Unduh cadangan secara berkala.">
      <div className="flex flex-col divide-y">
        <ActionRow title="Impor CSV"
          description="Masukkan transaksi dari file CSV, misalnya mutasi rekening atau spreadsheet.">
          <Button variant="outline" onClick={() => setCsvOpen(true)}><FileSpreadsheetIcon />{t('Impor CSV')}</Button>
        </ActionRow>
        <ActionRow title="Ekspor semua (JSON)"
          description="Unduh semua akun, transaksi, dan pengaturan sebagai file JSON untuk cadangan.">
          <Button variant="outline" onClick={exportData}><DownloadIcon />{t('Ekspor JSON')}</Button>
        </ActionRow>
        <ActionRow title="Import data"
          description="Pulihkan dari file cadangan. Semua data saat ini akan diganti isi file.">
          <Button variant="outline" render={<label />} nativeButton={false} className="cursor-pointer">
            <UploadIcon />{t('Import JSON')}
            <input type="file" accept=".json,application/json" className="hidden"
              onChange={e => { pickFile(e.target.files?.[0]); e.target.value = '' }} />
          </Button>
        </ActionRow>
        <ActionRow danger title="Reset semua data"
          description="Hapus semua akun dan transaksi, kembali ke pengaturan bawaan. Tidak bisa dibatalkan.">
          <Button variant="destructive" onClick={() => setResetStep(1)}>{t('Reset')}</Button>
        </ActionRow>
      </div>

      <ImportDialog open={csvOpen} onOpenChange={setCsvOpen} />
      <ConfirmDialog open={importOpen} onOpenChange={o => { if (!busy) { setImportOpen(o); if (!o) setPending(null) } }}
        title="Import data?" description="Import akan MENGGANTI semua data saat ini (akun, transaksi, budget, dan lainnya) dengan isi file."
        confirmLabel="Ganti semua data" onConfirm={doImport} busy={busy} />
      <ConfirmDialog open={resetStep === 1} onOpenChange={o => !o && setResetStep(0)}
        title="Reset semua data?" description="Semua akun, transaksi, dan pengaturan akan dihapus dan dikembalikan ke bawaan."
        confirmLabel="Lanjut" onConfirm={() => setResetStep(2)} />
      <ConfirmDialog open={resetStep === 2} onOpenChange={o => { if (!busy && !o) setResetStep(0) }}
        title="Yakin? Tidak bisa dibatalkan" description="Ini langkah terakhir. Semua data akan hilang permanen. Pertimbangkan export dulu."
        confirmLabel="Ya, reset semua" onConfirm={doReset} busy={busy} />
    </Section>
  )
}

/* ---------- integrasi ---------- */

interface TgStatus { configured: boolean; linked: boolean; botUsername: string }

function IntegrationsTab() {
  const { t } = useT()
  const [st, setSt] = useState<TgStatus | null>(null)
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    api<TgStatus>('GET', '/api/telegram/status').then(setSt).catch(() => setSt({ configured: false, linked: false, botUsername: '' }))
  }, [])

  const link = async () => {
    setBusy(true)
    try {
      const r = await api<{ code: string; botUsername: string; configured: boolean }>('POST', '/api/telegram/link')
      setCode(r.code); setSt(s => ({ linked: false, ...s, configured: r.configured, botUsername: r.botUsername }))
    } catch (e) { toast.error(e instanceof Error ? e.message : t('Gagal membuat kode')) }
    finally { setBusy(false) }
  }
  const unlink = async () => {
    setBusy(true)
    try { await api('DELETE', '/api/telegram/link'); setCode(''); setSt(s => s && { ...s, linked: false }); toast.success(t('Telegram diputuskan')) }
    catch (e) { toast.error(e instanceof Error ? e.message : t('Gagal memutuskan')) }
    finally { setBusy(false) }
  }
  const bot = st?.botUsername ? '@' + st.botUsername.replace(/^@/, '') : 'bot'

  return (
    <Section icon={SendIcon} title="Telegram" description="Catat transaksi cukup dengan mengirim pesan ke bot.">
      {!st ? <Empty>{t('Memuat…')}</Empty> : !st.configured ? (
        <Empty>{t('Bot belum dikonfigurasi di server.')}</Empty>
      ) : st.linked ? (
        <div className="flex flex-col gap-4">
          <p className="text-sm">{t('Terhubung. Kirim pesan seperti {example} ke {bot} untuk mencatat.', { example: t('makan 25rb bca'), bot })}</p>
          <Button variant="outline" className="self-start" onClick={unlink} disabled={busy}>{t('Putuskan')}</Button>
        </div>
      ) : code ? (
        <div className="flex flex-col gap-3">
          <p className="text-sm text-muted-foreground">{t('Buka {bot} di Telegram, lalu kirim:', { bot })}</p>
          <code className="num self-start rounded-lg bg-muted px-3 py-2 text-sm font-medium">/start {code}</code>
          <p className="text-xs text-muted-foreground">{t('Setelah itu, kirim pesan seperti “{example}” untuk mencatat.', { example: t('makan 25rb bca') })}</p>
        </div>
      ) : (
        <Button className="self-start" onClick={link} disabled={busy}>{t('Hubungkan')}</Button>
      )}
    </Section>
  )
}

/* ---------- email masuk (pratinjau) ---------- */

function EmailInboxTab() {
  const { t } = useT()
  const { setView } = useApp()
  const [addr, setAddr] = useState(() => inboxAddress())
  const copy = async () => {
    try { await navigator.clipboard.writeText(addr); toast.success(t('Alamat disalin')) } catch { toast.error(t('Gagal menyalin')) }
  }
  const steps = [
    ['Tambahkan alamat penerusan', 'Di Gmail buka Setelan → Penerusan dan POP/IMAP → Tambahkan alamat penerusan, lalu tempel alamat di atas.'],
    ['Masukkan kode konfirmasi', 'Gmail mengirim kode ke alamat itu. Kodenya akan tampil di sini, tinggal salin ke Gmail.'],
    ['Buat filter pengirim', 'Di Gmail buat filter untuk pengirim yang kamu mau (bank, e-wallet, toko), lalu pilih “Teruskan ke” alamat itu.'],
  ]
  return (
    <div className="flex flex-col gap-6">
      <p className="flex items-start gap-2 rounded-xl border border-dashed px-4 py-3 text-sm text-muted-foreground">
        <InfoIcon className="mt-0.5 size-4 shrink-0" />{t('Pratinjau tampilan. Alamat di bawah hanya contoh dan belum menerima email sungguhan.')}
      </p>
      <Section icon={MailIcon} title="Alamat penerusan" description="Teruskan email struk dan notifikasi ke alamat ini. Hasilnya muncul di Beranda untuk kamu tinjau.">
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <code className="num rounded-lg bg-muted px-3 py-2 text-sm font-medium">{addr}</code>
            <Button variant="outline" size="sm" onClick={copy}><CopyIcon />{t('Salin')}</Button>
            <Button variant="ghost" size="sm" onClick={() => { setAddr(inboxAddress(true)); toast.success(t('Alamat baru dibuat. Alamat lama berhenti menerima.')) }}><RefreshCwIcon />{t('Buat ulang')}</Button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="outline" size="sm" onClick={() => { inboxActions.addTest(); toast.success(t('Email uji masuk, cek Beranda'), { action: { label: t('Buka Beranda'), onClick: () => setView('dashboard') } }) }}><SendIcon />{t('Kirim email uji')}</Button>
            <Button variant="ghost" size="sm" onClick={() => { inboxActions.reset(); toast.success(t('Contoh Inbox dikembalikan')) }}><RotateCcwIcon />{t('Reset contoh')}</Button>
            <span className="text-xs text-muted-foreground">{t('Contoh tampil di Beranda.')}</span>
          </div>
        </div>
      </Section>
      <Section icon={ListChecksIcon} title="Cara memasang" description="Cukup sekali. Setelah itu email yang cocok masuk sendiri.">
        <ol className="flex flex-col gap-4">
          {steps.map(([title, body], i) => (
            <li key={title} className="flex gap-3">
              <span className="grid size-6 shrink-0 place-items-center rounded-full bg-muted text-xs font-medium">{i + 1}</span>
              <div className="text-sm"><div className="font-medium">{t(title)}</div><p className="mt-0.5 text-muted-foreground">{t(body)}</p>
                {i === 1 && <div className="mt-2 rounded-lg border border-dashed px-3 py-2 text-xs text-muted-foreground">{t('Menunggu email konfirmasi dari Gmail…')}</div>}
              </div>
            </li>
          ))}
        </ol>
      </Section>
    </div>
  )
}

/* ---------- paket ---------- */

interface PlanInfo {
  plan: string
  limits: { accounts: number; transactionsPerMonth: number }
  usage: { accounts: number; transactionsThisMonth: number }
}

function UsageBar({ label, used, limit }: { label: string; used: number; limit: number }) {
  const { t } = useT()
  const pct = limit > 0 ? Math.min(100, (used / limit) * 100) : 0
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between text-sm">
        <span className="text-muted-foreground">{t(label)}</span>
        <span className="num">{used}{limit > 0 ? ` / ${limit}` : ` · ${t('tak terbatas')}`}</span>
      </div>
      {limit > 0 && (
        <div className="h-1.5 overflow-hidden rounded-full bg-muted">
          <div className={cn('h-full rounded-full', pct >= 100 ? 'bg-destructive' : 'bg-foreground/70')} style={{ width: `${pct}%` }} />
        </div>
      )}
    </div>
  )
}

function PlanTab() {
  const { t } = useT()
  const [p, setP] = useState<PlanInfo | null>(null)
  const [err, setErr] = useState(false)
  useEffect(() => { api<PlanInfo>('GET', '/api/plan').then(setP).catch(() => setErr(true)) }, [])
  return (
    <Section icon={BoxIcon} title="Paket" description="Paket yang kamu pakai dan batas penggunaannya.">
      {err ? <Empty>{t('Gagal memuat informasi paket.')}</Empty> : !p ? <Empty>{t('Memuat…')}</Empty> : (
        <>
          <div className="text-sm">{t('Paket saat ini')} <span className="font-medium capitalize">{p.plan}</span></div>
          <UsageBar label="Akun" used={p.usage.accounts} limit={p.limits.accounts} />
          <UsageBar label="Transaksi bulan ini" used={p.usage.transactionsThisMonth} limit={p.limits.transactionsPerMonth} />
          <p className="text-xs text-muted-foreground">{t('Upgrade segera hadir.')}</p>
        </>
      )}
    </Section>
  )
}

/* ---------- pages ---------- */

function FeaturesTab() {
  const { t } = useT()
  const { features, setFeature } = useApp()
  return (
    <section className="flex flex-col divide-y border-y border-border/60">
      {FEATURES.map(f => (
        <div key={f.key} className="flex items-center justify-between gap-4 py-4">
          <div className="min-w-0">
            <p className="text-sm font-medium">{t(f.title)}</p>
            <p className="text-xs text-muted-foreground">{t(f.desc)}</p>
          </div>
          <Switch checked={features[f.key]} onCheckedChange={v => setFeature(f.key, v)} aria-label={t(f.title)} />
        </div>
      ))}
    </section>
  )
}

function CurrencySection() {
  const { t } = useT()
  const { S, mutate } = useApp()
  const [pending, setPending] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const base = S.currency
  const used = [...new Set(S.accounts.map(a => a.currency || 'IDR'))].filter(c => c !== base)
  const name = (c: string) => CURRENCIES.find(x => x.code === c)?.name ?? c
  const setRate = (code: string, raw: string) => {
    const v = Number(raw.replace(',', '.'))
    const cur = Number(convert(1, code, base).toPrecision(6))
    if (!(v > 0) || Math.abs(v - cur) < cur * 1e-6) return
    mutate(() => api('PUT', `/api/fx/${code}`, { rate: v }), t('Kurs disimpan'))
  }
  return (
    <Section icon={CoinsIcon} title="Mata uang" description="Mata uang dasar dipakai untuk total, budget, dan laporan. Tiap akun bisa punya mata uangnya sendiri.">
      <div className="flex flex-col gap-2">
        <Label htmlFor="base-cur" className="text-sm font-normal text-muted-foreground">{t('Mata uang dasar')}</Label>
        <Select value={base} onValueChange={v => { if (v && v !== base) setPending(v) }}>
          <SelectTrigger id="base-cur" className="w-64"><SelectValue>{(v: string) => `${v} · ${name(v)}`}</SelectValue></SelectTrigger>
          <SelectContent>{CURRENCIES.map(c => <SelectItem key={c.code} value={c.code}>{c.code} · {c.name}</SelectItem>)}</SelectContent>
        </Select>
      </div>
      <div className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-3">
          <div className="text-sm font-medium">{t('Kurs')}</div>
          <Button variant="outline" size="sm" onClick={() => mutate(() => api('POST', '/api/fx/refresh'), t('Kurs diperbarui'))}>
            <RefreshCwIcon />{t('Perbarui kurs')}
          </Button>
        </div>
        {used.length === 0 ? (
          <p className="text-xs text-muted-foreground">{t('Kurs muncul di sini setelah kamu punya akun dengan mata uang selain {cur}.', { cur: base })}</p>
        ) : (
          <ul className="flex flex-col divide-y rounded-xl border">
            {used.map(code => {
              const manual = S.fxManual.includes(code)
              const rate = Number(convert(1, code, base).toPrecision(6))
              return (
                <li key={code} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3">
                  <span className="num w-28 text-sm">1 {code} =</span>
                  <Input key={code + rate} type="text" inputMode="decimal" defaultValue={String(rate)} className="num h-8 w-36"
                    onBlur={e => setRate(code, e.target.value)} onKeyDown={e => { if (e.key === 'Enter') e.currentTarget.blur() }} aria-label={`1 ${code} = ${base}`} />
                  <span className="text-sm text-muted-foreground">{base}</span>
                  <span className={cn('ml-auto rounded-full px-2 py-0.5 text-xs', manual ? 'bg-brand/10 text-brand' : 'bg-muted text-muted-foreground')}>{manual ? t('Manual') : t('Otomatis')}</span>
                  {manual && (
                    <Button variant="ghost" size="icon-sm" aria-label={t('Kembali ke otomatis')} title={t('Kembali ke otomatis')}
                      onClick={() => mutate(() => api('PUT', `/api/fx/${code}`, { rate: 0 }))}><RotateCcwIcon /></Button>
                  )}
                </li>
              )
            })}
          </ul>
        )}
        <p className="text-xs text-muted-foreground">
          {S.fxUpdated ? t('Kurs otomatis diperbarui {date}. Sumber: open.er-api.com, bukan kurs transaksi bank.', { date: S.fxUpdated }) : t('Kurs otomatis belum pernah diperbarui; memakai perkiraan bawaan.')}
        </p>
      </div>
      <ConfirmDialog open={pending !== null} onOpenChange={o => { if (!o) setPending(null) }} variant="default" busy={busy}
        title={t('Ganti mata uang dasar ke {cur}?', { cur: pending ?? '' })}
        description={t('Budget, batas kategori, tujuan, dan pinjaman dikonversi dengan kurs saat ini. Saldo akun tetap dalam mata uang akunnya, dan riwayat kekayaan dihitung ulang.')}
        confirmLabel="Ganti"
        onConfirm={async () => { if (!pending) return; setBusy(true); const ok = await mutate(() => api('PUT', '/api/currency', { currency: pending }), t('Mata uang dasar diganti')); setBusy(false); if (ok) setPending(null) }} />
    </Section>
  )
}

function GeneralTab() {
  const { lang, t } = useT()
  const { cycle, setCycle } = useApp()
  const theme = useTheme()
  const nextStart = (d: number) => {
    const n = new Date(); const y = n.getMonth() === 11 ? n.getFullYear() + 1 : n.getFullYear()
    return new Date(y, (n.getMonth() + 1) % 12, d).toLocaleDateString(locale(), { day: 'numeric', month: 'long' })
  }
  return (
    <>
      <Section icon={GlobeIcon} title="Bahasa" description="Pilih bahasa tampilan aplikasi.">
        <Segmented<Lang> value={lang} onChange={setLangSynced} className="self-start"
          options={[{ value: 'id', label: 'Bahasa Indonesia' }, { value: 'en', label: 'English' }]} />
      </Section>
      <Section icon={PaletteIcon} title="Tema" description="Terang, gelap, atau ikuti pengaturan perangkatmu.">
        <Segmented<ThemeMode> value={theme.mode} onChange={theme.setMode} className="self-start"
          options={[{ value: 'system', label: t('Sistem') }, { value: 'light', label: t('Terang') }, { value: 'dark', label: t('Gelap') }]} />
      </Section>
      <Section icon={CalendarDaysIcon} title="Awal bulan" description="Tanggal berapa bulan keuanganmu dimulai. Dipakai di dashboard, transaksi, budget, dan laporan.">
        <Segmented<'cal' | 'payday'> value={cycle === 1 ? 'cal' : 'payday'} onChange={v => setCycle(v === 'cal' ? 1 : 25)} className="self-start"
          options={[{ value: 'cal', label: t('Tanggal 1 (kalender)') }, { value: 'payday', label: t('Sesuai gajian') }]} />
        {cycle > 1 && (
          <div className="flex flex-col gap-2">
            <div className="flex items-center gap-2">
              <Label htmlFor="cycle-day" className="text-sm font-normal text-muted-foreground">{t('Gajian tiap tanggal')}</Label>
              <Select value={String(cycle)} onValueChange={v => setCycle(+(v ?? 25))}>
                <SelectTrigger id="cycle-day" className="w-24"><SelectValue /></SelectTrigger>
                <SelectContent>{Array.from({ length: 27 }, (_, i) => i + 2).map(d => <SelectItem key={d} value={String(d)}>{d}</SelectItem>)}</SelectContent>
              </Select>
            </div>
            <p className="text-xs text-muted-foreground">
              {t('Periode berjalan: {range}. Periode berikutnya mulai {next}. Nama periode mengikuti bulan awalnya.', { range: monthLabel(currentPeriod()), next: nextStart(cycle) })}
            </p>
          </div>
        )}
      </Section>
      <CurrencySection />
    </>
  )
}

function TemplatesPanel() {
  return (
    <>
      <TemplatesCms />
      <RulesCms />
      <TemplateTester />
    </>
  )
}

interface SettingsSection {
  id: string; label: string; desc: string; icon: typeof UserIcon; Panel: () => ReactNode; hidden?: (f: ReturnType<typeof useApp>['features']) => boolean
}

/** Grouped by user intent: preferences, money rules, automation, account, data. */
const SETTINGS_GROUPS: { label: string; items: SettingsSection[] }[] = [
  { label: 'Umum', items: [
    { id: 'umum', label: 'Umum', desc: 'Bahasa, awal bulan, dan mata uang.', icon: SlidersHorizontalIcon, Panel: GeneralTab },
    { id: 'fitur', label: 'Fitur', desc: 'Pilih fitur yang tampil di menu.', icon: ToggleRightIcon, Panel: FeaturesTab },
  ] },
  { label: 'Keuangan', items: [
    { id: 'kategori', label: 'Kategori', desc: 'Kategori pengeluaran dan batas bulanannya.', icon: TagsIcon, Panel: CategoriesTab },
    { id: 'pemasukan', label: 'Sumber pemasukan', desc: 'Jenis pemasukan seperti gaji dan bonus.', icon: CoinsIcon, Panel: IncomeTypesTab },
    { id: 'budget', label: 'Budget', desc: 'Bagi pemasukan ke pos persentase.', icon: PercentIcon, Panel: BucketsTab, hidden: f => !f.budget },
  ] },
  { label: 'Otomatisasi', items: [
    { id: 'integrasi', label: 'Telegram', desc: 'Catat transaksi lewat bot.', icon: SendIcon, Panel: IntegrationsTab },
    { id: 'email', label: 'Email masuk', desc: 'Alamat penerusan dan cara memasangnya.', icon: MailIcon, Panel: EmailInboxTab },
    { id: 'template', label: 'Template email', desc: 'Aturan membaca struk dari email, dan uji coba.', icon: LayoutTemplateIcon, Panel: TemplatesPanel },
  ] },
  { label: 'Akun', items: [
    { id: 'akun', label: 'Profil & keamanan', desc: 'Nama, password, dan hapus akun.', icon: UserIcon, Panel: AccountTab },
    { id: 'paket', label: 'Paket', desc: 'Paket dan batas penggunaan.', icon: BoxIcon, Panel: PlanTab },
  ] },
  { label: 'Data', items: [
    { id: 'data', label: 'Impor & ekspor', desc: 'Cadangan, impor CSV, dan reset data.', icon: DatabaseIcon, Panel: DataTab },
  ] },
]

export default function SettingsPage() {
  const { t } = useT()
  const { features } = useApp()
  const groups = SETTINGS_GROUPS.map(g => ({ ...g, items: g.items.filter(i => !i.hidden?.(features)) })).filter(g => g.items.length > 0)
  const all = groups.flatMap(g => g.items)
  const [sel, setSel] = useState(all[0].id)
  // on small screens: the list first, then the content of the chosen section
  const [detail, setDetail] = useState(false)
  useEffect(() => {
    const h = (e: Event) => { const v = (e as CustomEvent<string>).detail; if (SETTINGS_GROUPS.some(g => g.items.some(i => i.id === v))) { setSel(v); setDetail(true) } }
    window.addEventListener('open-settings-tab', h)
    return () => window.removeEventListener('open-settings-tab', h)
  }, [])
  const cur = all.find(i => i.id === sel) ?? all[0]
  const Panel = cur.Panel
  const pick = (id: string) => { setSel(id); setDetail(true); window.scrollTo(0, 0) }

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-6">
      <div className={cn(detail && 'hidden lg:block')}>
        <PageHeader title={t('Pengaturan')} description={t('Atur tampilan, aturan uang, otomatisasi, akun, dan datamu.')} />
      </div>
      <div className="grid items-start gap-8 lg:grid-cols-[12rem_minmax(0,1fr)]">
        <nav aria-label={t('Pengaturan')} className={cn('flex flex-col gap-6 lg:sticky lg:top-6', detail ? 'hidden lg:flex' : 'flex')}>
          {groups.map(g => (
            <div key={g.label} className="flex flex-col gap-1.5">
              <h2 className="px-1 text-xs font-medium text-muted-foreground lg:px-3">{t(g.label)}</h2>
              <ul className="overflow-hidden rounded-2xl border bg-card max-lg:divide-y lg:rounded-none lg:border-0 lg:bg-transparent">
                {g.items.map(i => (
                  <li key={i.id}>
                    <button type="button" onClick={() => pick(i.id)} aria-current={i.id === cur.id ? 'page' : undefined}
                      className={cn('flex w-full items-center gap-3 px-3 py-3 text-left transition-colors hover:bg-muted/60 lg:rounded-lg lg:py-2',
                        i.id === cur.id && 'lg:bg-muted')}>
                      <span className="grid size-9 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground lg:size-auto lg:bg-transparent"><i.icon className="size-4" /></span>
                      <span className="min-w-0 flex-1">
                        <span className={cn('block text-sm', i.id === cur.id && 'lg:font-medium')}>{t(i.label)}</span>
                        <span className="block truncate text-xs text-muted-foreground lg:hidden">{t(i.desc)}</span>
                      </span>
                      <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground lg:hidden" />
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>

        <div className={cn('flex min-w-0 flex-col gap-6', !detail && 'hidden lg:flex')}>
          <div className="flex flex-col gap-1">
            <button type="button" onClick={() => setDetail(false)} className="-ml-1 mb-1 flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground lg:hidden">
              <ChevronLeftIcon className="size-4" />{t('Pengaturan')}
            </button>
            <h2 className="text-xl font-medium tracking-tight">{t(cur.label)}</h2>
            <p className="text-sm text-muted-foreground">{t(cur.desc)}</p>
          </div>
          <div className="flex flex-col gap-6"><Panel /></div>
        </div>
      </div>
    </div>
  )
}
