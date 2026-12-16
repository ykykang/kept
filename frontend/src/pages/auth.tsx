import { LogoMark } from '@/components/logo'
import { useEffect, useState, type FormEvent } from 'react'
import {
  AlertCircleIcon, EyeIcon, EyeOffIcon, InfoIcon, CheckCircle2Icon, Loader2Icon,
} from 'lucide-react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { clearParam, verifyToken } from '@/components/verify-banner'
import { api, ApiError } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { setLang, tr, useT } from '@/lib/i18n'
import type { User } from '@/lib/types'

type Mode = 'login' | 'register' | 'forgot' | 'reset' | 'verify'
type Errors = Partial<Record<'name' | 'email' | 'password' | 'confirm', string>>

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

const TITLES: Record<Mode, [string, string]> = {
  login: ['Selamat datang kembali', 'Masuk untuk melanjutkan ke akun Kept-mu.'],
  register: ['Buat akun baru', 'Mulai kelola keuanganmu dalam hitungan menit.'],
  forgot: ['Lupa password?', 'Masukkan emailmu, kami kirim tautan untuk mengatur ulang.'],
  reset: ['Atur password baru', 'Pilih password baru untuk akunmu.'],
  verify: ['Verifikasi email', 'Memeriksa tautan verifikasimu.'],
}

const FIELD = 'h-9 rounded-lg px-3'

function PasswordField({ id, value, onChange, autoComplete, error, disabled }: {
  id: string; value: string; onChange: (v: string) => void; autoComplete: string; error?: string; disabled?: boolean
}) {
  const { t } = useT()
  const [show, setShow] = useState(false)
  return (
    <div className="relative">
      <Input
        id={id} type={show ? 'text' : 'password'} value={value} autoComplete={autoComplete} disabled={disabled}
        onChange={e => onChange(e.target.value)} aria-invalid={!!error} className={FIELD + ' pr-9'}
      />
      <Button
        type="button" variant="ghost" size="icon-xs" tabIndex={-1}
        className="absolute top-1/2 right-1.5 -translate-y-1/2 text-muted-foreground"
        aria-label={show ? t('Sembunyikan password') : t('Tampilkan password')}
        onClick={() => setShow(s => !s)}
      >
        {show ? <EyeOffIcon /> : <EyeIcon />}
      </Button>
    </div>
  )
}

function FieldError({ msg }: { msg?: string }) {
  return msg ? <p className="text-xs text-destructive">{msg}</p> : null
}

export default function AuthScreen({ initialMode }: { initialMode?: Mode }) {
  const { t, lang } = useT()
  const { authMessage, onAuthed } = useApp()
  const params = new URLSearchParams(window.location.search)
  const resetToken = params.get('reset') ?? ''
  const verifyTok = params.get('verify') ?? ''
  const [mode, setMode] = useState<Mode>(resetToken ? 'reset' : verifyTok ? 'verify' : initialMode ?? 'login')
  const [notice, setNotice] = useState('')
  const [sent, setSent] = useState(false)
  const [vstate, setVstate] = useState<'loading' | 'ok' | 'error'>('loading')
  const [vmsg, setVmsg] = useState('')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [errors, setErrors] = useState<Errors>({})
  const [serverError, setServerError] = useState('')
  const [loading, setLoading] = useState(false)
  const reg = mode === 'register'
  const pwMode = mode === 'register' || mode === 'reset'

  useEffect(() => {
    if (mode !== 'verify' || !verifyTok) return
    verifyToken(verifyTok)
      .then(() => setVstate('ok'))
      .catch(e => { setVmsg(e instanceof Error ? e.message : tr('Tautan verifikasi tidak valid.')); setVstate('error') })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const switchMode = (m: Mode) => {
    setMode(m); setErrors({}); setServerError(''); setPassword(''); setConfirm(''); setSent(false); setNotice('')
  }

  const validate = (): Errors => {
    const e: Errors = {}
    if (reg && !name.trim()) e.name = tr('Nama wajib diisi')
    if (mode !== 'reset' && !EMAIL_RE.test(email.trim())) e.email = tr('Format email tidak valid')
    if (mode === 'forgot') return e
    if (pwMode) {
      if (password.length < 8) e.password = tr('Password minimal 8 karakter')
      if (confirm !== password) e.confirm = tr('Konfirmasi password tidak cocok')
    } else if (!password) e.password = tr('Password wajib diisi')
    return e
  }

  const submit = async (ev: FormEvent) => {
    ev.preventDefault()
    if (loading) return
    const e = validate()
    setErrors(e); setServerError('')
    if (Object.keys(e).length) return
    setLoading(true)
    try {
      if (mode === 'forgot') {
        await api('POST', '/api/auth/forgot', { email: email.trim() })
        setSent(true); setLoading(false); return
      }
      if (mode === 'reset') {
        await api('POST', '/api/auth/reset', { token: resetToken, password })
        clearParam('reset')
        setLoading(false); switchMode('login'); setNotice(tr('Password diubah, silakan masuk.'))
        return
      }
      const body = reg
        ? { name: name.trim(), email: email.trim(), password }
        : { email: email.trim(), password }
      const res = await api<{ user: User }>('POST', reg ? '/api/auth/register' : '/api/auth/login', body)
      if (!res?.user) throw new ApiError(tr('Terjadi kesalahan, coba lagi.'), 0)
      await onAuthed(res.user)
    } catch (err) {
      let msg = err instanceof Error ? err.message : tr('Terjadi kesalahan, coba lagi.')
      if (err instanceof ApiError) {
        if (err.status === 409) msg = tr('Email sudah terdaftar. Silakan masuk.')
        else if (err.status === 429) msg = tr('Terlalu banyak percobaan. Coba lagi beberapa saat lagi.')
        else if (err.status === 400 && mode === 'reset') msg = err.message || tr('Tautan reset tidak valid atau kedaluwarsa.')
      }
      setServerError(msg)
      setLoading(false)
    }
  }

  return (
    <div className="relative flex min-h-svh flex-col items-center bg-background px-5 py-8 animate-in fade-in slide-in-from-bottom-2 duration-500">
      <div className="absolute top-4 right-4 flex items-center gap-1 text-xs text-muted-foreground">
        <button type="button" onClick={() => setLang('id')} className={lang === 'id' ? 'font-bold text-foreground' : 'hover:text-foreground'}>ID</button>
        <span aria-hidden>|</span>
        <button type="button" onClick={() => setLang('en')} className={lang === 'en' ? 'font-bold text-foreground' : 'hover:text-foreground'}>EN</button>
      </div>
      <main className="flex w-full max-w-sm flex-1 flex-col justify-center gap-6 py-8">
        <div className="flex flex-col items-center gap-6 text-center">
          <div className="flex items-center gap-2 text-sm font-medium">
            <LogoMark />
            Kept
          </div>
          <div className="flex flex-col gap-1">
            <h1 className="text-xl font-medium">{t(TITLES[mode][0])}</h1>
            <p className="text-sm text-muted-foreground">{t(TITLES[mode][1])}</p>
          </div>
        </div>

        {mode === 'verify' ? (
          <div className="flex flex-col items-center gap-4 text-center">
            {vstate === 'loading' && <Loader2Icon className="size-5 animate-spin text-muted-foreground" />}
            {vstate === 'ok' && <p className="flex items-center gap-2 text-sm"><CheckCircle2Icon className="size-4" />{t('Email berhasil diverifikasi.')}</p>}
            {vstate === 'error' && <p className="text-sm text-destructive">{vmsg}</p>}
            {vstate !== 'loading' && (
              <Button className="h-9 w-full rounded-lg" onClick={() => { clearParam('verify'); switchMode('login') }}>{t('Lanjut')}</Button>
            )}
          </div>
        ) : mode === 'forgot' && sent ? (
          <div className="flex flex-col gap-4">
            <Alert><InfoIcon /><AlertDescription>{t('Jika email terdaftar, tautan reset sudah dikirim. Cek kotak masuk dan folder spam.')}</AlertDescription></Alert>
            <Button variant="outline" className="h-9 w-full rounded-lg" onClick={() => switchMode('login')}>{t('Kembali ke masuk')}</Button>
          </div>
        ) : (
        <form onSubmit={submit} noValidate className="flex flex-col gap-4">
          {notice && !serverError && (
            <Alert><CheckCircle2Icon /><AlertDescription>{notice}</AlertDescription></Alert>
          )}
          {authMessage && !serverError && !notice && (
            <Alert><InfoIcon /><AlertDescription>{authMessage}</AlertDescription></Alert>
          )}
          {serverError && (
            <Alert variant="destructive"><AlertCircleIcon /><AlertDescription>{serverError}</AlertDescription></Alert>
          )}

          {reg && (
            <div className="grid gap-1.5">
              <Label htmlFor="auth-name">{t('Nama')}</Label>
              <Input id="auth-name" autoComplete="name" className={FIELD} value={name} disabled={loading}
                onChange={e => setName(e.target.value)} aria-invalid={!!errors.name} />
              <FieldError msg={errors.name} />
            </div>
          )}
          {mode !== 'reset' && <div className="grid gap-1.5">
            <Label htmlFor="auth-email">{t('Email')}</Label>
            <Input id="auth-email" type="email" autoComplete="email" placeholder="nama@email.com" className={FIELD}
              value={email} disabled={loading} onChange={e => setEmail(e.target.value)} aria-invalid={!!errors.email} />
            <FieldError msg={errors.email} />
          </div>}
          {mode !== 'forgot' && <div className="grid gap-1.5">
            <Label htmlFor="auth-password">{mode === 'reset' ? t('Password baru') : t('Password')}</Label>
            <PasswordField id="auth-password" value={password} onChange={setPassword} disabled={loading}
              autoComplete={pwMode ? 'new-password' : 'current-password'} error={errors.password} />
            {pwMode && !errors.password && <p className="text-xs text-muted-foreground">{t('Minimal 8 karakter.')}</p>}
            <FieldError msg={errors.password} />
            {mode === 'login' && (
              <button type="button" className="self-start text-xs text-muted-foreground underline-offset-4 hover:underline"
                onClick={() => switchMode('forgot')}>{t('Lupa password?')}</button>
            )}
          </div>}
          {pwMode && (
            <div className="grid gap-1.5">
              <Label htmlFor="auth-confirm">{t('Konfirmasi password')}</Label>
              <PasswordField id="auth-confirm" value={confirm} onChange={setConfirm} disabled={loading}
                autoComplete="new-password" error={errors.confirm} />
              <FieldError msg={errors.confirm} />
            </div>
          )}

          <Button type="submit" disabled={loading} className="mt-2 h-9 w-full rounded-lg">
            {loading && <Loader2Icon className="animate-spin" />}
            {mode === 'forgot' ? t('Kirim tautan reset') : mode === 'reset' ? t('Simpan password') : reg ? t('Buat akun') : t('Masuk‖login')}
          </Button>
        </form>
        )}

        {(mode === 'forgot' || mode === 'reset') && !sent ? (
          <p className="text-center text-sm">
            <button type="button" className="text-muted-foreground underline underline-offset-4"
              onClick={() => { if (mode === 'reset') clearParam('reset'); switchMode('login') }}>{t('Kembali ke masuk')}</button>
          </p>
        ) : (mode === 'login' || mode === 'register') && (
        <p className="text-center text-sm text-muted-foreground">
          {reg ? t('Sudah punya akun?') : t('Belum punya akun?')}{' '}
          <button type="button" className="font-medium text-foreground underline underline-offset-4"
            onClick={() => switchMode(reg ? 'login' : 'register')}>
            {reg ? t('Masuk‖login') : t('Buat akun')}
          </button>
        </p>
        )}
      </main>

      <footer className="text-xs text-muted-foreground">{t('Syarat & Privasi')}</footer>
    </div>
  )
}
