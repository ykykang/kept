import { Loader2Icon } from 'lucide-react'
import { useEffect, useRef } from 'react'
import { usePref } from '@/lib/prefs'
import { AppSidebar } from '@/components/app-sidebar'
import { CommandPalette } from '@/components/command-palette'
import { MobileNav } from '@/components/mobile-nav'
import { ProductTour } from '@/components/product-tour'
import { QuickAdd } from '@/components/quick-add'
import { VerifyBanner } from '@/components/verify-banner'
import { TxFormPage } from '@/components/tx-form-dialog'
import { Button } from '@/components/ui/button'
import { SidebarInset, SidebarProvider, SidebarTrigger } from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { AppProvider, useApp } from '@/lib/app-context'
import { useT } from '@/lib/i18n'
import AccountsPage from '@/pages/accounts'
import AuthScreen from '@/pages/auth'
import Landing, { usePublicRoute } from '@/pages/landing'
import BudgetPage from '@/pages/budget'
import DashboardPage from '@/pages/dashboard'
import GoalsPage from '@/pages/goals'
import InvestmentsPage from '@/pages/investments'
import LoansPage from '@/pages/loans'
import OnboardingPage from '@/pages/onboarding'
import ReportsPage from '@/pages/reports'
import RecurringPage from '@/pages/recurring'
import SettingsPage from '@/pages/settings'
import AccountPage from '@/pages/account'
import TransactionsPage from '@/pages/transactions'

const PAGES = {
  dashboard: DashboardPage, transactions: TransactionsPage, accounts: AccountsPage,
  budget: BudgetPage, recurring: RecurringPage, settings: SettingsPage, profile: AccountPage,
  investments: InvestmentsPage, loans: LoansPage, goals: GoalsPage, reports: ReportsPage,
}

function Shell() {
  const { t } = useT()
  const { status, errorMessage, retry, authMessage, view, txForm, openTxForm, setPaletteOpen, S } = useApp()
  const route = usePublicRoute()
  const [skipOnboard, setSkipOnboard] = usePref<boolean>('general', 'onboarded', false)
  const finishOnboard = () => setSkipOnboard(true)

  // shortcuts: N = new transaction, ⌘K / Ctrl+K = command palette
  useEffect(() => {
    const h = (e: KeyboardEvent) => {
      if (status !== 'authed') return
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); setPaletteOpen(true); return }
      const el = e.target as HTMLElement
      if (e.key.toLowerCase() !== 'n' || e.metaKey || e.ctrlKey || e.altKey) return
      if (el.closest('input,textarea,select,[contenteditable],[role=dialog]')) return
      e.preventDefault(); openTxForm()
    }
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [status, openTxForm, setPaletteOpen])

  // The form opens over the current page, which stays mounted (hidden): its filters, loaded rows and scroll
  // position are all still there when the form closes, instead of the page rebuilding from a blank state.
  const formOpen = !!txForm
  const savedScroll = useRef<{ view: string; y: number } | null>(null)
  useEffect(() => {
    if (formOpen) {
      savedScroll.current = { view, y: window.scrollY }
      window.scrollTo(0, 0)
      return
    }
    const s = savedScroll.current
    savedScroll.current = null
    if (s && s.view === view) window.scrollTo(0, s.y)
  }, [formOpen, view])

  useEffect(() => { window.scrollTo(0, 0) }, [view])

  if (status === 'loading') {
    return <div className="flex min-h-svh items-center justify-center text-muted-foreground"><Loader2Icon className="mr-2 size-4 animate-spin" />{t('Memuat…')}</div>
  }
  if (status === 'error') {
    return (
      <div className="flex min-h-svh flex-col items-center justify-center gap-3">
        <p className="text-sm text-destructive">{errorMessage}</p>
        <Button variant="outline" onClick={retry}>{t('Coba lagi')}</Button>
      </div>
    )
  }
  if (status === 'anon') {
    const q = new URLSearchParams(location.search)
    const direct = route !== 'landing' || q.has('reset') || q.has('verify') || !!authMessage
    return direct ? <AuthScreen initialMode={route === 'daftar' ? 'register' : undefined} /> : <Landing />
  }

  if (S.accounts.length === 0 && !skipOnboard) {
    return <><OnboardingPage onDone={finishOnboard} /><Toaster position="bottom-center" offset={24} mobileOffset={{ bottom: 92 }} /></>
  }

  const Page = PAGES[view]
  return (
    <SidebarProvider>
      <AppSidebar className="print:hidden" />
      <SidebarInset className="overflow-clip">
        <VerifyBanner />
        <header className="sticky top-0 z-20 flex h-16 shrink-0 items-center gap-2 bg-background/85 px-4 backdrop-blur print:hidden md:px-8">
          <SidebarTrigger className="-ml-1 shrink-0 text-muted-foreground" />
          <div data-tour="quick-add" className="flex min-w-0 flex-1 justify-center"><QuickAdd /></div>
        </header>
        <div className="flex w-full flex-1 flex-col gap-6 px-4 pb-28 pt-2 md:px-8 md:pb-10 md:pt-4">
          {txForm && <TxFormPage />}
          <div key={view} data-tour="page" style={txForm ? { display: 'none' } : undefined} className="flex flex-1 flex-col gap-6 animate-in fade-in slide-in-from-bottom-1 duration-300"><Page /></div>
        </div>
      </SidebarInset>
      <div className="print:hidden"><MobileNav /></div>
      <CommandPalette />
      <ProductTour />
    </SidebarProvider>
  )
}

export default function App() {
  return (
    <TooltipProvider>
      <AppProvider>
        <Shell />
        <Toaster position="bottom-center" offset={24} mobileOffset={{ bottom: 92 }} />
      </AppProvider>
    </TooltipProvider>
  )
}
