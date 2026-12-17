import * as React from 'react'
import {
  ReceiptTextIcon, ChartNoAxesColumnIcon, HandshakeIcon, WalletIcon, HouseIcon, ChartPieIcon, CalendarClockIcon,
  Settings2Icon, FlagIcon, TrendingUpIcon,
} from 'lucide-react'
import { LogoMark } from '@/components/logo'
import { NotificationBell } from '@/components/notification-bell'
import { NavUser } from '@/components/nav-user'
import {
  Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarHeader,
  SidebarMenu, SidebarMenuButton, SidebarMenuItem,
} from '@/components/ui/sidebar'
import { useApp } from '@/lib/app-context'
import { useInbox } from '@/lib/inbox'
import { useT } from '@/lib/i18n'
import { CORE_VIEWS, featureOfView, type FeatureMap } from '@/lib/features'
import type { View } from '@/lib/types'

export const NAV: { view: View; title: string; icon: React.ReactNode; group: string }[] = [
  { view: 'dashboard', title: 'Beranda', icon: <HouseIcon />, group: 'Ringkasan' },
  { view: 'transactions', title: 'Transaksi', icon: <ReceiptTextIcon />, group: 'Uang' },
  { view: 'accounts', title: 'Akun', icon: <WalletIcon />, group: 'Uang' },
  { view: 'loans', title: 'Hutang & piutang', icon: <HandshakeIcon />, group: 'Uang' },
  { view: 'investments', title: 'Investasi', icon: <TrendingUpIcon />, group: 'Uang' },
  { view: 'budget', title: 'Budget', icon: <ChartPieIcon />, group: 'Rencana' },
  { view: 'goals', title: 'Tujuan', icon: <FlagIcon />, group: 'Rencana' },
  { view: 'recurring', title: 'Tagihan & berulang', icon: <CalendarClockIcon />, group: 'Rencana' },
  { view: 'reports', title: 'Laporan', icon: <ChartNoAxesColumnIcon />, group: 'Analisis' },
  { view: 'settings', title: 'Pengaturan', icon: <Settings2Icon />, group: 'Analisis' },
]

/** Menu items that may show: core pages + enabled features. */
export const visibleNav = (features: FeatureMap) =>
  NAV.filter(n => CORE_VIEWS.includes(n.view) || features[featureOfView(n.view)!])

export function AppSidebar(props: React.ComponentProps<typeof Sidebar>) {
  const { t } = useT()
  const { view, setView, features } = useApp()
  const items = visibleNav(features)
  const { pending } = useInbox()
  React.useEffect(() => {
    const base = document.title.replace(/^\(\d+\) /, '')
    document.title = pending > 0 ? `(${pending}) ${base}` : base
    return () => { document.title = base }
  }, [pending])
  const renderItem = (n: (typeof NAV)[number]) => (
    <SidebarMenuItem key={n.view}>
      <SidebarMenuButton data-tour={`nav-${n.view}`} className="h-9 font-normal text-sidebar-foreground/70 data-active:font-normal data-active:text-sidebar-foreground" isActive={view === n.view} tooltip={t(n.title)} onClick={() => setView(n.view)}>
        {n.icon}
        <span>{t(n.title)}</span>
        {n.view === 'dashboard' && pending > 0 && view !== 'dashboard' && <span aria-label={t('{n} transaksi menunggu ditinjau', { n: pending })} className="ml-auto size-1.5 shrink-0 rounded-full bg-expense group-data-[collapsible=icon]:absolute group-data-[collapsible=icon]:top-1.5 group-data-[collapsible=icon]:right-1.5 group-data-[collapsible=icon]:ml-0" />}
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
  return (
    <Sidebar variant="inset" collapsible="icon" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem className="flex items-center gap-1 group-data-[collapsible=icon]:flex-col">
            <SidebarMenuButton className="flex-1" onClick={() => setView('dashboard')}>
              <LogoMark />
              <span className="truncate font-medium">Kept</span>
            </SidebarMenuButton>
            <NotificationBell />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent className="gap-2">
        <SidebarGroup>
          <SidebarMenu className="gap-1.5">{items.map(renderItem)}</SidebarMenu>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter>
        <NavUser />
      </SidebarFooter>
    </Sidebar>
  )
}
