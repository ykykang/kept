import { useEffect, useState } from 'react'
import { XIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { api, ApiError } from '@/lib/api'
import { useApp } from '@/lib/app-context'
import { tr, useT } from '@/lib/i18n'

const inflight = new Map<string, Promise<void>>()

/** Verifikasi token email sekali saja (aman terhadap StrictMode). Melempar Error bila gagal. */
export function verifyToken(token: string): Promise<void> {
  let p = inflight.get(token)
  if (!p) { p = api('POST', '/api/auth/verify', { token }).then(() => undefined); inflight.set(token, p) }
  return p
}

export function clearParam(name: string) {
  const u = new URL(window.location.href)
  u.searchParams.delete(name)
  window.history.replaceState(null, '', u.pathname + (u.search || '') + u.hash)
}

export function VerifyBanner() {
  const { t } = useT()
  const { user, refreshUser } = useApp()
  const [hidden, setHidden] = useState(() => sessionStorage.getItem('keuangan_hide_verify') === '1')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const token = new URLSearchParams(window.location.search).get('verify')
    if (!token) return
    verifyToken(token)
      .then(() => { toast.success(tr('Email berhasil diverifikasi')); return refreshUser() })
      .catch(e => toast.error(e instanceof Error ? e.message : tr('Tautan verifikasi tidak valid')))
      .finally(() => clearParam('verify'))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (!user || user.verified !== false || hidden) return null

  const resend = async () => {
    setBusy(true)
    try {
      await api('POST', '/api/auth/resend-verification')
      toast.success(t('Email verifikasi dikirim ulang'))
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) { toast.info(t('Emailmu sudah terverifikasi')); await refreshUser() }
      else if (e instanceof ApiError && e.status === 429) toast.error(t('Terlalu sering. Coba lagi beberapa saat lagi.'))
      else toast.error(e instanceof Error ? e.message : t('Gagal mengirim ulang'))
    } finally { setBusy(false) }
  }
  const hide = () => { sessionStorage.setItem('keuangan_hide_verify', '1'); setHidden(true) }

  return (
    <div className="flex items-center justify-center gap-2 bg-muted px-4 py-1.5 text-sm">
      <span className="text-muted-foreground">{t('Verifikasi emailmu (cek kotak masuk).')}</span>
      <Button variant="ghost" size="xs" onClick={resend} disabled={busy}>{t('Kirim ulang')}</Button>
      <Button variant="ghost" size="icon-xs" aria-label={t('Sembunyikan')} onClick={hide}><XIcon /></Button>
    </div>
  )
}
