import { ArrowRightLeftIcon, LandmarkIcon, LayoutDashboardIcon, PlusIcon, Settings2Icon } from 'lucide-react'
import { useApp } from '@/lib/app-context'
import { useInbox } from '@/lib/inbox'
import { useT } from '@/lib/i18n'
import type { View } from '@/lib/types'
import { cn } from '@/lib/utils'

const items: { view: View; label: string; icon: typeof PlusIcon }[] = [
  { view: 'dashboard', label: 'Beranda', icon: LayoutDashboardIcon },
  { view: 'transactions', label: 'Transaksi', icon: ArrowRightLeftIcon },
  { view: 'accounts', label: 'Akun', icon: LandmarkIcon },
  { view: 'settings', label: 'Pengaturan', icon: Settings2Icon },
]

export function MobileNav() {
  const { t } = useT()
  const { view, setView, openTxForm } = useApp()
  const { pending } = useInbox()
  const Item = ({ i }: { i: (typeof items)[number] }) => (
    <button onClick={() => setView(i.view)} className={cn('flex flex-1 flex-col items-center gap-0.5 py-2 text-[11px] font-medium', view === i.view ? 'text-primary' : 'text-muted-foreground')}>
      <span className="relative"><i.icon className="size-5" />{i.view === 'dashboard' && pending > 0 && view !== 'dashboard' && <span className="absolute -top-0.5 -right-1 size-2 rounded-full bg-expense ring-2 ring-background" />}</span>{t(i.label)}
    </button>
  )
  return (
    <nav className="fixed inset-x-0 bottom-0 z-30 border-t bg-background/90 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden">
      <div className="mx-auto flex max-w-md items-center">
        <Item i={items[0]} /><Item i={items[1]} />
        <div className="flex flex-1 justify-center">
          <button onClick={() => openTxForm()} aria-label={t('Tambah transaksi')} className="-mt-6 flex size-14 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-lg ring-4 ring-background">
            <PlusIcon className="size-6" />
          </button>
        </div>
        <Item i={items[2]} /><Item i={items[3]} />
      </div>
    </nav>
  )
}
