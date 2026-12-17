import { PageHeader } from '@/components/page-header'
import { useT } from '@/lib/i18n'
import { AccountTab } from '@/pages/settings'

/** Account settings (profile, password, delete account): opened from the account menu in the sidebar. */
export default function AccountPage() {
  const { t } = useT()
  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-6">
      <PageHeader title={t('Pengaturan akun')} description={t('Profil, password, dan penghapusan akun.')} />
      <AccountTab />
    </div>
  )
}
