import { useState, type ReactNode } from 'react'
import { toast } from 'sonner'
import { AlertCircleIcon, ArrowDownIcon, ArrowUpIcon, CheckIcon, FlaskConicalIcon, LayoutTemplateIcon, ListFilterIcon, PencilIcon, PlusIcon, RotateCcwIcon, Trash2Icon, XIcon } from 'lucide-react'
import { FieldLabel, sheetContentClass } from '@/components/form-bits'
import { accountSelectGroups } from '@/lib/calc'
import { KvSelect } from '@/components/kv-select'
import { Segmented } from '@/components/segmented'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useApp } from '@/lib/app-context'
import { fmt } from '@/lib/format'
import { useT } from '@/lib/i18n'
import { blankRule, blankTemplate, reError, RULE_FIELDS, ruleActions, runTemplates, SAMPLE_EMAIL, SAMPLES, templateActions, useRules, useTemplates, type InboxRule, type InboxTemplate } from '@/lib/inbox-templates'
import { cn } from '@/lib/utils'

function Card({ icon: Icon, title, description, actions, children }: { icon: typeof PlusIcon; title: string; description: string; actions?: ReactNode; children: ReactNode }) {
  const { t } = useT()
  return (
    <section className="overflow-hidden rounded-2xl border bg-card p-5 md:p-6">
      <div className="flex flex-wrap items-center justify-between gap-3 pb-5">
        <div className="flex items-center gap-3">
          <div className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground"><Icon className="size-4" /></div>
          <div><h2 className="text-sm font-medium">{t(title)}</h2><p className="text-xs text-muted-foreground">{t(description)}</p></div>
        </div>
        {actions}
      </div>
      {children}
    </section>
  )
}

/** Manage extraction templates: sender, type, category, and value-capture patterns. */
export function TemplatesCms() {
  const { t } = useT()
  const list = useTemplates()
  const [edit, setEdit] = useState<InboxTemplate | null>(null)
  return (
    <Card icon={LayoutTemplateIcon} title="Template ekstraksi" description="Satu template per pengirim dan jenis email. Menambah sumber baru cukup menambah template, tanpa ubah kode."
      actions={<div className="flex gap-1">
        <Button variant="ghost" size="sm" onClick={() => { templateActions.reset(); toast.success(t('Template dikembalikan ke contoh')) }}><RotateCcwIcon />{t('Reset')}</Button>
        <Button size="sm" onClick={() => setEdit(blankTemplate())}><PlusIcon />{t('Tambah template')}</Button>
      </div>}>
      {list.length === 0 ? <p className="py-2 text-sm text-muted-foreground">{t('Belum ada template. Email dari semua pengirim akan masuk sebagai “Belum terbaca”.')}</p> : (
        <ul className="flex flex-col divide-y rounded-xl border">
          {list.map(x => (
            <li key={x.id} className="flex items-center gap-3 px-4 py-3">
              <div className="min-w-0 flex-1">
                <div className={cn('truncate text-sm font-medium', !x.enabled && 'text-muted-foreground')}>{x.name}</div>
                <div className="mt-0.5 truncate text-xs text-muted-foreground">
                  {x.sender}{x.subjectHas && ` · “${x.subjectHas}”`} · {x.type === 'income' ? t('Pemasukan') : x.type === 'transfer' ? t('Transfer') : t('Pengeluaran')}{x.category && ` · ${x.category}`}
                </div>
              </div>
              <Switch checked={x.enabled} onCheckedChange={() => templateActions.toggle(x.id)} aria-label={t('Aktif')} />
              <Button size="icon" variant="ghost" aria-label={t('Ubah')} onClick={() => setEdit(x)}><PencilIcon /></Button>
              <Button size="icon" variant="ghost" aria-label={t('Hapus')} onClick={() => { templateActions.remove(x.id); toast.success(t('Template dihapus')) }}><Trash2Icon /></Button>
            </li>
          ))}
        </ul>
      )}
      {edit && <TemplateDialog key={edit.id || 'new'} init={edit} onClose={() => setEdit(null)} />}
    </Card>
  )
}

function TemplateDialog({ init, onClose }: { init: InboxTemplate; onClose: () => void }) {
  const { t } = useT()
  const { S } = useApp()
  const [f, setF] = useState(init)
  const set = <K extends keyof InboxTemplate>(k: K, v: InboxTemplate[K]) => setF(p => ({ ...p, [k]: v }))
  const re = (['amountRe', 'dateRe', 'merchantRe', 'accountRe'] as const).map(k => [k, reError(f[k])] as const)
  const reErr = re.find(([, e]) => e)
  const valid = f.name.trim() && f.sender.trim() && f.amountRe.trim() && !reErr
  const save = () => { templateActions.save({ ...f, id: f.id || templateActions.newId(), name: f.name.trim(), sender: f.sender.trim() }); toast.success(t('Template disimpan')); onClose() }
  const pat = (k: 'amountRe' | 'dateRe' | 'merchantRe' | 'accountRe', label: string, ph: string, hint?: string) => (
    <div className="grid gap-1.5">
      <FieldLabel hint={hint}>{t(label)}</FieldLabel>
      <Input value={f[k]} onChange={e => set(k, e.target.value)} placeholder={ph} className="font-mono text-xs" aria-invalid={!!re.find(([x]) => x === k)?.[1]} spellCheck={false} />
      {re.find(([x]) => x === k)?.[1] && <p className="text-xs text-destructive">{re.find(([x]) => x === k)![1]}</p>}
    </div>
  )
  return (
    <Dialog open onOpenChange={o => !o && onClose()}>
      <DialogContent className={cn(sheetContentClass, 'sm:max-w-xl')}>
        <DialogHeader>
          <DialogTitle>{init.id ? t('Ubah template') : t('Template baru')}</DialogTitle>
          <DialogDescription>{t('Pola memakai regex. Tanda kurung ( ) menandai nilai yang diambil.')}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-1.5"><FieldLabel>{t('Nama')}</FieldLabel><Input value={f.name} onChange={e => set('name', e.target.value)} placeholder="Grab" /></div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="grid gap-1.5"><FieldLabel hint={t('alamat pengirim mengandung')}>{t('Pengirim')}</FieldLabel><Input value={f.sender} onChange={e => set('sender', e.target.value)} placeholder="grab.com" /></div>
            <div className="grid gap-1.5"><FieldLabel hint={t('opsional')}>{t('Subjek mengandung')}</FieldLabel><Input value={f.subjectHas} onChange={e => set('subjectHas', e.target.value)} placeholder="Struk" /></div>
          </div>
          <div className="grid gap-1.5"><FieldLabel>{t('Jenis')}</FieldLabel>
            <Segmented<'expense' | 'income' | 'transfer'> className="self-start" value={f.type} onChange={v => set('type', v)} options={[{ value: 'expense', label: 'Pengeluaran' }, { value: 'income', label: 'Pemasukan' }, { value: 'transfer', label: 'Transfer' }]} /></div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="grid gap-1.5"><FieldLabel hint={t('kosong = pakai pola')}>{t('Merchant tetap')}</FieldLabel><Input value={f.merchant} onChange={e => set('merchant', e.target.value)} placeholder="Grab" /></div>
            <div className="grid gap-1.5"><FieldLabel>{t('Kategori')}</FieldLabel>
              <KvSelect value={f.category} onChange={v => set('category', v)} placeholder="Tanpa kategori" options={[{ value: '', label: 'Tanpa kategori' }, ...S.categories.map(c => ({ value: c.name, label: c.name }))]} /></div>
          </div>
          <div className="grid gap-1.5"><FieldLabel hint={t('dipakai bila email tidak menyebut rekening')}>{t('Akun bawaan')}</FieldLabel>
            <KvSelect value={f.account} onChange={v => set('account', v)} placeholder="Tebak dari email" options={[{ value: '', label: 'Tebak dari email' }]} groups={accountSelectGroups(S.accounts, a => a.name)} /></div>
          <div className="grid gap-3 border-t pt-4">
            {pat('amountRe', 'Pola jumlah', 'Total\\s*Rp\\s?([\\d.,]+)', t('wajib'))}
            {pat('merchantRe', 'Pola merchant', 'ke\\s+(.+)', t('opsional'))}
            {pat('dateRe', 'Pola tanggal', 'Tanggal\\s+(.+)', t('opsional'))}
            {pat('accountRe', 'Pola rekening', 'Metode bayar\\s+(.+)', t('opsional'))}
          </div>
          {reErr && <p role="alert" className="flex items-center gap-1.5 text-sm text-destructive"><AlertCircleIcon className="size-4" />{t('Ada pola yang tidak valid.')}</p>}
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onClose}>{t('Batal')}</Button>
          <Button disabled={!valid} onClick={save}>{t('Simpan')}</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}

/** Test a template: paste an email, see the extracted values and whether each value appears in the text. */
export function TemplateTester() {
  const { t } = useT()
  const list = useTemplates()
  const [sender, setSender] = useState(SAMPLE_EMAIL.sender)
  const [subject, setSubject] = useState(SAMPLE_EMAIL.subject)
  const [text, setText] = useState(SAMPLE_EMAIL.text)
  const rl = useRules()
  const r = runTemplates(list, sender, subject, text, rl)
  const row = (label: string, value: string, ok: boolean | null) => (
    <div key={label} className="flex items-center justify-between gap-3 border-b py-2 text-sm last:border-0">
      <span className="text-muted-foreground">{t(label)}</span>
      <span className="flex items-center gap-2">
        <span className={cn('num', !value && 'text-muted-foreground')}>{value || '—'}</span>
        {ok === null ? null : ok ? <CheckIcon className="size-4 text-income" aria-label={t('Ditemukan di email')} /> : <XIcon className="size-4 text-expense" aria-label={t('Tidak ditemukan di email')} />}
      </span>
    </div>
  )
  return (
    <Card icon={FlaskConicalIcon} title="Uji template" description="Tempel isi email untuk melihat hasil bacaannya. Tanda ✓ berarti nilainya benar-benar ada di teks email.">
      <div className="grid gap-5 md:grid-cols-2">
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-2 gap-3">
            <div className="grid gap-1.5"><FieldLabel>{t('Pengirim')}</FieldLabel><Input value={sender} onChange={e => setSender(e.target.value)} /></div>
            <div className="grid gap-1.5"><FieldLabel>{t('Subjek')}</FieldLabel><Input value={subject} onChange={e => setSubject(e.target.value)} /></div>
          </div>
          <div className="flex flex-wrap gap-1.5">{SAMPLES.map(x => <Button key={x.label} variant="outline" size="xs" onClick={() => { setSender(x.sender); setSubject(x.subject); setText(x.text) }}>{t(x.label)}</Button>)}</div>
          <div className="grid gap-1.5"><FieldLabel>{t('Isi email')}</FieldLabel><Textarea value={text} onChange={e => setText(e.target.value)} rows={7} className="font-mono text-xs" spellCheck={false} /></div>
        </div>
        <div className="flex flex-col rounded-xl border bg-muted/30 p-4">
          {r.template ? <>
            <div className="mb-2 text-xs text-muted-foreground">{t('Cocok dengan template')} <span className="font-medium text-foreground">{r.template.name}</span></div>
            {row('Jenis', r.type === 'income' ? t('Pemasukan') : r.type === 'transfer' ? t('Transfer') : t('Pengeluaran'), null)}
            {r.type === 'transfer' && row('Ke akun', r.toAccount, null)}
            {r.rule && row('Aturan dipakai', r.rule, null)}
            {row('Jumlah', r.amount ? fmt(r.amount) : '', r.proven.amount && r.amount > 0)}
            {row('Merchant', r.merchant, r.proven.merchant)}
            {row('Tanggal', r.date, r.date ? r.proven.date : null)}
            {row('Rekening', r.account, r.account ? r.proven.account : null)}
            {row('Kategori', r.category, null)}
          </> : (
            <p className="py-6 text-center text-sm text-muted-foreground">{t('Tidak ada template yang cocok. Email seperti ini akan masuk ke Inbox sebagai “Belum terbaca”.')}</p>
          )}
        </div>
      </div>
    </Card>
  )
}

/** Classification rules: specific text in an email decides type and category, e.g. "tarik tunai" = transfer to Cash. */
export function RulesCms() {
  const { t } = useT()
  const list = useRules()
  const [edit, setEdit] = useState<InboxRule | null>(null)
  const fieldLabel = (f: string) => t(RULE_FIELDS.find(x => x.value === f)?.label ?? f)
  const effect = (r: InboxRule) => [
    r.type === 'transfer' ? `${t('Transfer')}${r.toAccount ? ' → ' + r.toAccount : ''}` : r.type === 'income' ? t('Pemasukan') : r.type === 'expense' ? t('Pengeluaran') : '',
    r.category && r.type !== 'transfer' ? r.category : '',
  ].filter(Boolean).join(' · ')
  return (
    <Card icon={ListFilterIcon} title="Aturan klasifikasi" description="Untuk email yang mirip tapi artinya beda, mis. transfer ke warung = makan, atau ke ATM = tarik tunai. Aturan teratas dicek lebih dulu."
      actions={<div className="flex gap-1">
        <Button variant="ghost" size="sm" onClick={() => { ruleActions.reset(); toast.success(t('Aturan dikembalikan ke contoh')) }}><RotateCcwIcon />{t('Reset')}</Button>
        <Button size="sm" onClick={() => setEdit(blankRule())}><PlusIcon />{t('Tambah aturan')}</Button>
      </div>}>
      {list.length === 0 ? <p className="py-2 text-sm text-muted-foreground">{t('Belum ada aturan. Jenis dan kategori mengikuti template.')}</p> : (
        <ul className="flex flex-col divide-y rounded-xl border">
          {list.map((x, i) => (
            <li key={x.id} className="flex items-center gap-2 px-4 py-3">
              <div className="flex flex-col">
                <button type="button" aria-label={t('Naikkan')} disabled={i === 0} onClick={() => ruleActions.move(x.id, -1)} className="text-muted-foreground hover:text-foreground disabled:opacity-30"><ArrowUpIcon className="size-3.5" /></button>
                <button type="button" aria-label={t('Turunkan')} disabled={i === list.length - 1} onClick={() => ruleActions.move(x.id, 1)} className="text-muted-foreground hover:text-foreground disabled:opacity-30"><ArrowDownIcon className="size-3.5" /></button>
              </div>
              <div className="min-w-0 flex-1">
                <div className={cn('truncate text-sm font-medium', !x.enabled && 'text-muted-foreground')}>{x.name}</div>
                <div className="mt-0.5 truncate text-xs text-muted-foreground">{t('Jika')} {fieldLabel(x.field).toLowerCase()} {t('mengandung')} “{x.value}” → {effect(x) || t('tanpa perubahan')}</div>
              </div>
              <Switch checked={x.enabled} onCheckedChange={() => ruleActions.toggle(x.id)} aria-label={t('Aktif')} />
              <Button size="icon" variant="ghost" aria-label={t('Ubah')} onClick={() => setEdit(x)}><PencilIcon /></Button>
              <Button size="icon" variant="ghost" aria-label={t('Hapus')} onClick={() => { ruleActions.remove(x.id); toast.success(t('Aturan dihapus')) }}><Trash2Icon /></Button>
            </li>
          ))}
        </ul>
      )}
      {edit && <RuleDialog key={edit.id || 'new'} init={edit} onClose={() => setEdit(null)} />}
    </Card>
  )
}

function RuleDialog({ init, onClose }: { init: InboxRule; onClose: () => void }) {
  const { t } = useT()
  const { S } = useApp()
  const [f, setF] = useState(init)
  const set = <K extends keyof InboxRule>(k: K, v: InboxRule[K]) => setF(p => ({ ...p, [k]: v }))
  const valid = f.name.trim() && f.value.trim() && (f.type || f.category)
  const save = () => { ruleActions.save({ ...f, id: f.id || ruleActions.newId(), name: f.name.trim(), value: f.value.trim() }); toast.success(t('Aturan disimpan')); onClose() }
  return (
    <Dialog open onOpenChange={o => !o && onClose()}>
      <DialogContent className={cn(sheetContentClass, 'sm:max-w-lg')}>
        <DialogHeader>
          <DialogTitle>{init.id ? t('Ubah aturan') : t('Aturan baru')}</DialogTitle>
          <DialogDescription>{t('Kalau email cocok dengan kondisi, jenis dan kategorinya diganti sesuai aturan ini.')}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-1.5"><FieldLabel>{t('Nama')}</FieldLabel><Input value={f.name} onChange={e => set('name', e.target.value)} placeholder="Tarik tunai" /></div>
          <div className="grid gap-3 border-t pt-4">
            <p className="text-sm font-medium">{t('Jika')}</p>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="grid gap-1.5"><FieldLabel>{t('Bagian email')}</FieldLabel><KvSelect value={f.field} onChange={v => set('field', v as InboxRule['field'])} options={RULE_FIELDS} /></div>
              <div className="grid gap-1.5"><FieldLabel hint={t('pisahkan dengan |')}>{t('Mengandung')}</FieldLabel><Input value={f.value} onChange={e => set('value', e.target.value)} placeholder="tarik tunai|atm" /></div>
            </div>
          </div>
          <div className="grid gap-3 border-t pt-4">
            <p className="text-sm font-medium">{t('Maka')}</p>
            <div className="grid gap-1.5"><FieldLabel>{t('Jenis')}</FieldLabel>
              <KvSelect value={f.type} onChange={v => set('type', v as InboxRule['type'])} options={[{ value: '', label: 'Ikuti template' }, { value: 'expense', label: 'Pengeluaran' }, { value: 'income', label: 'Pemasukan' }, { value: 'transfer', label: 'Transfer' }]} /></div>
            {f.type === 'transfer' ? (
              <div className="grid gap-1.5"><FieldLabel hint={t('mis. Tunai untuk tarik tunai')}>{t('Ke akun')}</FieldLabel>
                <KvSelect value={f.toAccount} onChange={v => set('toAccount', v)} placeholder="Pilih akun" groups={accountSelectGroups(S.accounts, a => a.name)} /></div>
            ) : (
              <div className="grid gap-1.5"><FieldLabel>{t('Kategori')}</FieldLabel>
                <KvSelect value={f.category} onChange={v => set('category', v)} placeholder="Ikuti template" options={[{ value: '', label: 'Ikuti template' }, ...S.categories.map(c => ({ value: c.name, label: c.name }))]} /></div>
            )}
          </div>
        </div>
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onClose}>{t('Batal')}</Button>
          <Button disabled={!valid} onClick={save}>{t('Simpan')}</Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
